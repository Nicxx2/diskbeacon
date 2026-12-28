package beacon

import (
	"context"
	"encoding/hex"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// A selector is an opaque root ID followed by up to four parent-bound
// 128-bit choices. No browser string is ever a path component. Preserve the
// existing one-level IDs and the 4 KiB private request limit.
const maxFolderDepth = 5

func validSelector(id string) bool {
	parts := strings.Split(id, ".")
	if len(parts) > maxFolderDepth || !validDigest(parts[0]) || strings.ToLower(id) != id {
		return false
	}
	for _, part := range parts[1:] {
		if len(part) != 32 {
			return false
		}
		if _, err := hex.DecodeString(part); err != nil {
			return false
		}
	}
	return true
}

func validParent(id string) bool {
	return validSelector(id) && strings.Count(id, ".") < maxFolderDepth-1
}

func validPicks(ids []string) bool {
	if len(ids) == 0 || len(ids) > 32 {
		return false
	}
	size := 0
	for i, id := range ids {
		size += len(id) + 3
		if size > 3200 || !validSelector(id) {
			return false
		}
		for _, other := range ids[:i] {
			if id == other || strings.HasPrefix(id, other+".") || strings.HasPrefix(other, id+".") {
				return false
			}
		}
	}
	return true
}

// Re-resolve every selected ancestor, including after a walk. A pinned
// descriptor alone cannot prove a folder still occupies its old location.
func openChain(root int, q folderRequest, path []candidate, e hostEntry, fs unix.Statfs_t) (int, bool) {
	fd := root
	q.Parent = ""
	for i, v := range path {
		child, ok := openChoice(fd, q, v, e, fs)
		if i > 0 {
			unix.Close(fd)
		}
		if !ok {
			return -1, false
		}
		fd = child
		q.Parent = v.ID
	}
	return fd, len(path) > 0
}

type folderSelection struct {
	roots   []folderRoot
	paths   [][]candidate
	options []candidate
	limited bool
}

func (s *folderSelection) close() {
	for _, d := range s.roots {
		unix.Close(d.fd)
	}
}

func (s *folderSelection) recheck(root int, q folderRequest, e hostEntry, fs unix.Statfs_t) bool {
	for _, path := range s.paths {
		fd, ok := openChain(root, q, path, e, fs)
		if !ok {
			return false
		}
		unix.Close(fd)
	}
	return true
}

// Display a breadcrumb without manufacturing a filesystem path. A long
// label keeps a unique suffix. Reject any ambiguous display groups.
func selectionLabel(path []candidate) string {
	labels := make([]string, len(path))
	for i, v := range path {
		labels[i] = v.Name
	}
	label := strings.Join(labels, " › ")
	if len(label) > 256 {
		label = label[:230]
		for !utf8.ValidString(label) {
			label = label[:len(label)-1]
		}
		label += "… · " + digest(path[len(path)-1].ID)[:8]
	}
	return label
}

// Read only the levels expressly requested. Siblings share the same list
// and selections share a single lookup budget, even across system shares.
func (s *folderSelection) resolve(ctx context.Context, root int, q folderRequest, e hostEntry, fs unix.Statfs_t, top []candidate, limited bool) bool {
	if q.List && q.Pick != nil || q.Parent != "" && (!q.List || !validParent(q.Parent)) || q.Pick != nil && !validPicks(q.Pick) {
		return false
	}
	s.options, s.limited = top, limited
	if q.List && q.Parent == "" {
		return true
	}
	ids := q.Pick
	if q.List {
		ids = []string{q.Parent}
	}
	if !q.List && len(ids) == 0 {
		if q.System == "" {
			return true
		}
		for _, v := range top {
			ids = append(ids, v.ID)
		}
	}
	if !validPicks(ids) {
		return false
	}
	sorted := slices.Sorted(slices.Values(ids))
	var previous []candidate
	// Only cache lists on the active path. The order groups common prefixes.
	levels := make([][]candidate, maxFolderDepth)
	levels[0] = top
	budget := 4096
	for _, id := range sorted {
		if ctx.Err() != nil {
			return false
		}
		var chain []candidate
		for depth := 0; ; depth++ {
			prefix := id[:64+33*depth]
			i := slices.IndexFunc(levels[depth], func(v candidate) bool { return v.ID == prefix })
			if i < 0 {
				return false
			}
			chain = append(chain, levels[depth][i])
			if prefix != id && depth < len(previous) && previous[depth].ID == prefix {
				continue
			}
			fd, ok := openChain(root, q, chain, e, fs)
			if !ok {
				return false
			}
			if prefix == id && !q.List {
				label := selectionLabel(chain)
				if !inspectableLeaf(label) || slices.ContainsFunc(s.roots, func(d folderRoot) bool { return d.name == label }) {
					unix.Close(fd)
					return false
				}
				s.paths = append(s.paths, chain)
				s.roots = append(s.roots, folderRoot{fd, label})
				break
			}
			sub := q
			sub.Parent = prefix
			children, cut, err := listChildren(ctx, fd, sub, chain[depth].mount, &budget)
			unix.Close(fd)
			if err != nil {
				return false
			}
			if prefix == id {
				s.paths = append(s.paths, chain)
				s.options, s.limited = children, cut
				return true
			}
			levels[depth+1] = children
		}
		previous = chain
	}
	return len(s.roots) == len(ids)
}

// Remember only opaque selectors after a verified walk. The scan lock and
// drive book lock are held. No directory labels or files go into SQLite.
func (m *driveManager) rememberPick(row driveRow, ids []string) bool {
	next := m.book
	picked := strings.Join(ids, ",")
	for i, c := range next.Choices {
		if c.ID != row.ID {
			continue
		}
		if !c.Insights || c.System != row.scope || c.Tree != "" && c.Tree != row.boundary {
			return false
		}
		if c.Picked == picked {
			// No write is needed, but the state volume may have gone away during the walk.
			return m.app.state.scanReady()
		}
		next.Choices = slices.Clone(next.Choices)
		c.Picked, c.Tree = picked, row.boundary
		next.Choices[i] = c
		next.Revision = randomID()
		if m.app.state.save(m.key, next) != nil {
			return false
		}
		m.book = next
		return true
	}
	return false
}
