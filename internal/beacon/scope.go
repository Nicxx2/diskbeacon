package beacon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Extra locations are explicit mirrored binds in the isolated reader.
// The app never accepts a path over HTTP or resolves a mount by its label.
func safeShare(p string) bool {
	if !strings.HasPrefix(p, "/") || p == "/" || filepath.Clean(p) != p || len(p) > 180 || !safeMountName(p) {
		return false
	}
	parts := strings.Split(p[1:], "/")
	switch strings.ToLower(parts[0]) {
	case "bin", "boot", "dev", "etc", "home", "lib", "lib32", "lib64", "libx32", "lost+found", "opt", "proc", "root", "run", "sbin", "sys", "system", "tmp", "usr", "var", "snap", "config", "reader", "inventory", "sources", "docker", "containerd", "portainer", "secrets", "state", "private":
		return false
	}
	for _, part := range parts {
		if strings.TrimSpace(part) != part || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "-") {
			return false
		}
		for _, ch := range part {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune(" _.-", ch)) {
				return false
			}
		}
		switch strings.ToLower(part) {
		case "docker.sock", "docker", "containerd", "portainer", "diskbeacon_state", "reader_link", "secrets", "credentials", "private", "appdata", "state", "homes", "home", "config", "secret", "docker-compose.yml", "compose.yaml", "compose.yml", "docker-compose.yaml":
			return false
		}
	}
	return true
}

func extraShare(own mountTable, p string) bool {
	// A new child may not yet be present in Docker's private mount table.
	parent := own.cover("/sources" + p)
	if !own.visible(parent) || !strings.HasPrefix(parent.point, "/sources/") {
		return false
	}
	return safeShare(strings.TrimPrefix(parent.point, "/sources"))
}

type systemArea struct{ Path, Label, Mount string }

// Sent only in response to an explicit, authenticated review on a granted
// system drive. Never use a display label to reconstruct a source path.
type shareReview struct {
	Paths    []string
	Standard bool
}

func validExtras(paths []string) bool {
	if paths == nil || len(paths) > 8 || !slices.IsSorted(paths) {
		return false
	}
	roots := []string{"/media", "/mnt", "/srv"}
	for _, path := range paths {
		if !safeShare(path) || strings.Contains(strings.ToLower(path), "dev-disk-by-") {
			return false
		}
		for _, part := range strings.Split(strings.ToLower(path), "/") {
			if part == "configs" || part == "credential" {
				return false
			}
		}
		for _, root := range roots {
			if below(root, path) || below(path, root) {
				return false
			}
		}
		roots = append(roots, path)
	}
	return true
}

func validShareReview(data []byte) (Scan, bool) {
	var out shareReview
	if len(data) > 2048 || decode(data, &out) != nil || !validExtras(out.Paths) {
		return Scan{}, false
	}
	wire, err := json.Marshal(out)
	if err != nil || !bytes.Equal(data, wire) {
		return Scan{}, false
	}
	return Scan{review: &out}, true
}

// Reject the whole review if a direct bind would be hidden or lost.
// Recursive mounts are verified by treeProof and are never suggested as
// extra shares. Only system filesystem grants can disclose their roots.
func (r *hostReader) reviewRoots(q folderRequest) ([]systemArea, *shareReview) {
	host, own, err := r.tables()
	if err != nil || !r.system || !r.insights || q.System == "" {
		return nil, nil
	}
	areas, key, _ := sharedAreas(host, own)
	if key != q.System || own["/sources/system"].id == "" {
		return nil, nil
	}
	seen := make(map[string]bool)
	out := &shareReview{Paths: []string{}}
	for _, a := range areas {
		p := strings.TrimPrefix(a.Path, "/sources")
		if treeProof(host, own, p) == "" {
			return nil, nil
		}
		seen[a.Path] = true
		if p != "/mnt" && p != "/media" && p != "/srv" {
			out.Paths = append(out.Paths, p)
		}
	}
	for p, m := range own {
		if p == "/sources" || strings.HasPrefix(p, "/sources/") &&
			(m.id == "" || !own.visible(m) || m.parent == own["/"].id && p != "/sources/system" && !seen[p]) {
			return nil, nil
		}
	}
	if !validExtras(out.Paths) {
		return nil, nil
	}
	out.Standard = r.refresh != nil && seen["/sources/mnt"] && seen["/sources/media"] && seen["/sources/srv"]
	return areas, out
}

func verifiedShareBinds(areas []systemArea, q folderRequest, root int, e hostEntry, fs unix.Statfs_t) bool {
	for _, a := range areas {
		fd, ok := openChoice(root, q, candidate{path: a.Path, mount: a.Mount}, e, fs)
		if !ok {
			return false
		}
		unix.Close(fd)
	}
	return len(areas) != 0
}

func (r *hostReader) reviewShares(ctx context.Context, q folderRequest, root int, e hostEntry, fs unix.Statfs_t, current func() bool) (Scan, bool) {
	areas, review := r.reviewRoots(q)
	if review == nil || !verifiedShareBinds(areas, q, root, e, fs) {
		return Scan{}, false
	}
	// Include unrecognised binds in the final check even though they are
	// deliberately absent from the authorised scan boundary.
	if ctx.Err() != nil || !current() {
		return Scan{}, false
	}
	_, fresh := r.reviewRoots(q)
	if fresh == nil || ctx.Err() != nil || !slices.Equal(fresh.Paths, review.Paths) || fresh.Standard != review.Standard {
		return Scan{}, false
	}
	return Scan{review: review}, true
}

// Docker's private view can lag a mount or detach on the host. A scan of
// the parent must not expose a directory hidden by a newer child mount.
// Check both directions because the reader can also pin a detached child.
func childrenMatch(host, own mountTable, p string) bool {
	for point, m := range host {
		if strings.HasPrefix(point, p+"/") {
			b := own["/sources"+point]
			if m.id == "" || b.id == "" || m.device != b.device || m.root != b.root || m.kind != b.kind || !host.visible(m) || !own.visible(b) {
				return false
			}
		}
	}
	for point := range own {
		if strings.HasPrefix(point, "/sources"+p+"/") && host[strings.TrimPrefix(point, "/sources")].id == "" {
			return false
		}
	}
	return true
}

// Only bind roots on the system filesystem can supplement the capacity-only
// OS file. A data volume mounted inside a share is never part of that scan.
func (r *hostReader) systemAreas() ([]systemArea, string) {
	if !r.system || !r.insights {
		return nil, ""
	}
	host, own, err := r.tables()
	if err != nil {
		return nil, ""
	}
	areas, key, _ := sharedAreas(host, own)
	return areas, key
}
func sharedAreas(host, own mountTable) ([]systemArea, string, string) {
	root := host["/"]
	if root.id == "" || own["/"].id == "" || !canInspect("mnt", root.kind) {
		return nil, "", "conflict"
	}
	var areas []systemArea
	for path, row := range own {
		if !strings.HasPrefix(path, "/sources/") {
			continue
		}
		if row.id == "" || !own.visible(row) {
			// Invalid descendants are checked under their own shared root below.
			if own.cover(filepath.Dir(path)) == own["/"] && safeShare(strings.TrimPrefix(path, "/sources")) {
				return nil, "", "conflict"
			}
			continue
		}
		if row.parent != own["/"].id {
			continue
		}
		p := strings.TrimPrefix(path, "/sources")
		if !safeShare(p) || row.device != root.device {
			continue
		}
		if row.kind != root.kind || row.root != filepath.Join(root.root, p) || host.cover(p) != root {
			return nil, "", "conflict"
		}
		// A parent bind may still expose the directory underneath a new host mount.
		// Do not walk even that old directory until the two lists agree.
		if len(areas) >= 11 || !childrenMatch(host, own, p) {
			return nil, "", "conflict"
		}
		label := strings.TrimPrefix(p, "/")
		if strings.Contains(label, "dev-disk-by-") || strings.Contains(label, "/") {
			label = filepath.Base(p) + " · " + digest(p)[:8]
		}
		if strings.Contains(label, "dev-disk-by-") {
			label = "Storage " + digest(p)[:8]
		}
		areas = append(areas, systemArea{path, label, row.id})
	}
	if len(areas) == 0 {
		return nil, "", "missing"
	}
	slices.SortFunc(areas, func(a, b systemArea) int { return strings.Compare(a.Path, b.Path) })
	return areas, digest("shared-system-v1", areas), ""
}

type folderOption struct{ ID, Name string }
type folderRoot struct {
	fd   int
	name string
}
type candidate struct {
	folderOption
	path, mount string
}

func inspectableLeaf(n string) bool {
	if !validLeaf(n) || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "@") || strings.HasPrefix(n, "#") {
		return false
	}
	switch strings.ToLower(n) {
	case "docker", "containerd", "portainer", "diskbeacon_state", "reader_link", "appdata", "secrets", "credentials", "private", "state", "homes", "home", "config", "secret", "docker-compose.yml", "compose.yaml", "compose.yml", "docker-compose.yaml", "lost+found", "$recycle.bin", "system volume information":
		return false
	}
	return true
}

func folderID(q folderRequest, name string, st unix.Statx_t) string {
	// Some local filesystems lack birth times. Prefer asking again after
	// a directory change to accepting a recycled inode as a saved choice.
	stamp := st.Btime
	if st.Mask&unix.STATX_BTIME == 0 {
		if st.Mask&unix.STATX_CTIME == 0 {
			return ""
		}
		stamp = st.Ctime
	}
	if q.Parent != "" {
		return q.Parent + "." + digest("nested-v1", q.Parent, name, st.Mnt_id, st.Ino, stamp)[:32]
	}
	return digest("folder-v1", q.Token, q.Instance, q.System, q.Boundary, name, st.Mnt_id, st.Ino, stamp)
}

// A bounded one-level read happens only on an explicit picker request or
// validation of an opaque selection. It never follows a link or lists files.
func folderOptions(ctx context.Context, fd int, q folderRequest, mount string) ([]candidate, bool, error) {
	budget := 4096
	return listChildren(ctx, fd, q, mount, &budget)
}

func listChildren(ctx context.Context, fd int, q folderRequest, mount string, budget *int) ([]candidate, bool, error) {
	child, e := unix.Openat2(fd, ".", &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_XDEV | unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS})
	if e != nil {
		return nil, false, e
	}
	dir := os.NewFile(uintptr(child), "options")
	defer dir.Close()
	var out []candidate
	limited, skipped := false, false
	for {
		entries, err := dir.ReadDir(128)
		for _, entry := range entries {
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			*budget--
			if *budget < 0 || len(out) >= 128 {
				limited = true
				break
			}
			name := entry.Name()
			if !inspectableLeaf(name) || entry.Type() != 0 && !entry.IsDir() {
				continue
			}
			var st unix.Statx_t
			if unix.Statx(fd, name, unix.AT_SYMLINK_NOFOLLOW|unix.AT_NO_AUTOMOUNT, unix.STATX_MNT_ID|unix.STATX_BASIC_STATS|unix.STATX_BTIME, &st) != nil {
				skipped = true
				continue
			}
			if st.Mode&unix.S_IFMT != unix.S_IFDIR || fmt.Sprint(st.Mnt_id) != mount {
				continue
			}
			id := folderID(q, name, st)
			if id == "" {
				skipped = true
				continue
			}
			out = append(out, candidate{folderOption{id, name}, name, mount})
		}
		if limited || err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
	}
	slices.SortFunc(out, func(a, b candidate) int { return strings.Compare(a.Name, b.Name) })
	return out, limited || skipped, nil
}

func (r *hostReader) scope(ctx context.Context, q folderRequest, e hostEntry, root int, fs unix.Statfs_t, current func() bool) (Scan, bool) {
	var empty Scan
	if q.Review {
		return r.reviewShares(ctx, q, root, e, fs, current)
	}
	var options []candidate
	var limited bool
	system := q.System != ""
	if system {
		areas, key := r.systemAreas()
		if key != q.System || e.Name != "System drive" {
			return empty, false
		}
		for _, a := range areas {
			options = append(options, candidate{folderOption{digest(q.Token, q.Instance, key, q.Boundary, a), a.Label}, a.Path, a.Mount})
		}
	} else if q.List || len(q.Pick) > 0 {
		var err error
		top := q
		top.Parent = ""
		options, limited, err = folderOptions(ctx, root, top, e.mount)
		if err != nil {
			return empty, false
		}
	}
	var selection folderSelection
	defer selection.close()
	if !selection.resolve(ctx, root, q, e, fs, options, limited) {
		return empty, false
	}
	if q.List {
		out := Scan{Options: []folderOption{}, Partial: selection.limited}
		for _, v := range selection.options {
			out.Options = append(out.Options, v.folderOption)
		}
		if ctx.Err() != nil || !selection.recheck(root, q, e, fs) || !current() {
			return empty, false
		}
		return out, true
	}
	if ctx.Err() != nil || !current() {
		return empty, false
	}
	// Check the selected mount tree during long walks at most once per
	// second. A failed check discards all names even if access returns.
	changed := false
	next := time.Now().Add(time.Second)
	recheck := func() bool {
		if !changed && !time.Now().Before(next) {
			changed = !current() || !selection.recheck(root, q, e, fs)
			next = time.Now().Add(time.Second)
		}
		return !changed
	}
	out := walkRoots(ctx, root, Scan{Folders: []Folder{}}, 2_000_000, true, recheck, selection.roots)
	if changed || ctx.Err() != nil || !current() {
		return empty, false
	}
	// A refused result must be empty even inside the private reader.
	if !selection.recheck(root, q, e, fs) || ctx.Err() != nil || !current() {
		return empty, false
	}
	return out, true
}

func openChoice(root int, q folderRequest, v candidate, e hostEntry, fs unix.Statfs_t) (int, bool) {
	how := unix.OpenHow{Flags: unix.O_CLOEXEC | unix.O_PATH | unix.O_DIRECTORY, Resolve: unix.RESOLVE_NO_SYMLINKS}
	if q.System == "" || q.Parent != "" {
		how.Resolve |= unix.RESOLVE_NO_XDEV | unix.RESOLVE_BENEATH
	} else {
		root = unix.AT_FDCWD
	}
	fd, err := unix.Openat2(root, v.path, &how)
	if err != nil {
		return -1, false
	}
	var actual unix.Statfs_t
	var st unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID|unix.STATX_BASIC_STATS|unix.STATX_BTIME, &st) != nil ||
		fmt.Sprint(st.Mnt_id) != v.mount || fmt.Sprintf("%d:%d", st.Dev_major, st.Dev_minor) != e.device ||
		unix.Fstatfs(fd, &actual) != nil || fs.Fsid != actual.Fsid || actual.Flags&unix.ST_RDONLY == 0 ||
		(q.System == "" || q.Parent != "") && folderID(q, v.Name, st) != v.ID {
		unix.Close(fd)
		return -1, false
	}
	return fd, true
}

func validOptions(b []byte) (Scan, bool) {
	var s Scan
	if len(b) > replyLimit || decode(b, &s) != nil || len(s.Options) > 128 {
		return Scan{}, false
	}
	out := Scan{Options: s.Options, Partial: s.Partial}
	canonical, err := json.Marshal(out)
	if err != nil || string(canonical) != string(b) {
		return Scan{}, false
	}
	names, ids := map[string]bool{}, map[string]bool{}
	for _, o := range out.Options {
		if !inspectableLeaf(o.Name) || strings.Contains(o.Name, "/") || !validSelector(o.ID) || names[o.Name] || ids[o.ID] {
			return Scan{}, false
		}
		names[o.Name], ids[o.ID] = true, true
	}
	return out, true
}

func (d discoveryView) scopeKey(name string) string {
	if name == "System drive" && d.Insights && !d.Unavailable && !d.Refreshing {
		return d.system
	}
	return ""
}

func scanCapability(name, kind, scope string) bool {
	if name == "System drive" {
		return validDigest(scope) && canInspect("mnt", kind)
	}
	return canInspect(name, kind)
}

func (m *driveManager) folderList(ctx context.Context, in driveEdit, row driveRow) (Scan, int) {
	if !m.app.state.scanReady() {
		return Scan{}, 503
	}
	m.mu.Lock()
	w := m.live[row.ID]
	var q folderRequest
	if w != nil && row.Insights && w.hint == m.hint(row.item) {
		v := w.t.view(time.Now())
		if !m.current(w, v) || v.Good.IsZero() || v.State != "Normal" && v.State != "Warning" && v.State != "Recovering" {
			m.mu.Unlock()
			return Scan{}, 423
		}
		for _, c := range m.book.Choices {
			if c.ID == row.ID && c.Insights && c.System == row.scope {
				q = folderRequest{Boundary: row.boundary, Token: row.item.ref, Proof: c.Proof, Instance: c.Instance, Origin: c.Origin, System: c.System, Rules: v.Rules, List: true, Parent: in.Parent, Review: in.Action == "share-list"}
			}
		}
	}
	m.mu.Unlock()
	if q.Token == "" {
		return Scan{}, 409
	}
	if _, busy := m.busy.LoadOrStore("picker:"+row.ID, true); busy {
		return Scan{}, 429
	}
	defer m.busy.Delete("picker:" + row.ID)
	list, ok := requestFolders(ctx, m.reader, q)
	if !ok || ctx.Err() != nil {
		return Scan{}, 412
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	menu, _ := m.menu(m.app.discovery.snapshot(time.Now))
	if menu.Revision != in.Revision || m.live[row.ID] != w || !m.app.discovery.snapshot(time.Now).source.live(m.reader) {
		return Scan{}, 409
	}
	v := w.t.view(time.Now())
	if !m.current(w, v) || v.Good.IsZero() || v.State != "Normal" && v.State != "Warning" && v.State != "Recovering" {
		return Scan{}, 423
	}
	if !m.app.state.scanReady() {
		return Scan{}, 503
	}
	return list, 200
}
