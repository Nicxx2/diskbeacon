package beacon

import (
	"context"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type Folder struct {
	Name     string
	Bytes    uint64
	Previous *uint64
}
type Scan struct {
	boundary         string
	review           *shareReview   // one private list response, never a scan result
	Branches         []Folder       `json:",omitempty"`
	Clipped          bool           `json:",omitempty"`
	Saved            []string       `json:",omitempty"`
	Options          []folderOption `json:",omitempty"`
	Scope            string         `json:",omitempty"`
	Files            []Folder       `json:",omitempty"`
	ID               string
	Folders          []Folder
	At, Compared     time.Time
	Entries, Skipped int
	Partial          bool
	Message          string
	Identity         string
}
type scans struct {
	mu       sync.Mutex
	results  map[string]Scan
	complete map[string]Scan
	current  string
	entries  int
	cancel   context.CancelFunc
}

func (s *scans) snapshot() (string, map[string]Scan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := map[string]Scan{}
	for k, v := range s.results {
		m[k] = v
	}
	return s.current, m
}
func (s *scans) stop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil && s.current == id {
		s.cancel()
	}
}

func scanTree(ctx context.Context, v Volume, identity string, limit int) Scan {
	out := Scan{ID: v.ID, Identity: identity, Folders: []Folder{}}
	if ctx.Err() != nil {
		out.interrupted(ctx)
		out.At = time.Now().UTC()
		return out
	}
	root, r, problem := openVolume(v)
	if root >= 0 {
		defer unix.Close(root)
	}
	if problem != "" || r.Identity != identity {
		out.Partial = true
		out.Message = "Storage changed or unavailable"
		out.At = time.Now().UTC()
		return out
	}
	return walkMetadata(ctx, root, out, limit, false, func() bool {
		current, why := Sample(v)
		return why == "" && current.Identity == identity
	})
}
func walkMetadata(ctx context.Context, root int, out Scan, limit int, insights bool, unchanged func() bool) Scan {
	return walkRoots(ctx, root, out, limit, insights, unchanged, nil)
}
func walkRoots(ctx context.Context, root int, out Scan, limit int, insights bool, unchanged func() bool, roots []folderRoot) Scan {
	progress, _ := ctx.Value(progressKey{}).(func(int) bool)
	var parents []string
	seen := map[uint64]bool{}
	totals := map[string]uint64{}
	skip := func() { out.Partial = true; out.Skipped++ }
	var walk func(int, string, string, int, bool) bool
	walk = func(parent int, name, group string, depth int, visible bool) bool {
		if depth > 64 {
			skip()
			return true
		}
		fd, e := unix.Openat2(parent, name, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV | unix.RESOLVE_BENEATH})
		if e != nil {
			skip()
			return true
		}
		dir := os.NewFile(uintptr(fd), "scan")
		defer dir.Close()
		var boundary unix.Statx_t
		if insights && (unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID, &boundary) != nil || boundary.Mnt_id == 0) {
			skip()
			return true
		}
		for {
			entries, e := dir.ReadDir(128)
			for _, entry := range entries {
				if ctx.Err() != nil || out.Entries >= limit {
					return false
				}
				out.Entries++
				if insights && out.Entries%256 == 0 && !unchanged() {
					return false
				}
				if out.Entries%256 == 0 {
					if progress != nil && !progress(out.Entries) {
						return false
					}
					select {
					case <-ctx.Done():
						return false
					case <-time.After(25 * time.Millisecond):
					}
				}
				n := entry.Name()
				if insights && !inspectableLeaf(n) {
					skip()
					continue
				}
				var st unix.Stat_t
				if insights {
					var meta unix.Statx_t
					if unix.Statx(fd, n, unix.AT_SYMLINK_NOFOLLOW|unix.AT_NO_AUTOMOUNT, unix.STATX_BASIC_STATS|unix.STATX_MNT_ID, &meta) != nil || meta.Mnt_id != boundary.Mnt_id {
						skip()
						continue
					}
					st.Mode, st.Ino, st.Blocks = uint32(meta.Mode), meta.Ino, int64(meta.Blocks)
					if meta.Nlink > 1 {
						st.Nlink = 2
					}
				} else if unix.Fstatat(fd, n, &st, unix.AT_SYMLINK_NOFOLLOW) != nil {
					skip()
					continue
				}
				key := group
				if depth == 0 {
					key = "Files at root"
					if st.Mode&unix.S_IFMT == unix.S_IFDIR {
						key = n + "/"
					}
					if _, ok := totals[key]; !ok && len(totals) >= 4096 {
						skip()
						continue
					}
					totals[key] += 0
				}
				switch st.Mode & unix.S_IFMT {
				case unix.S_IFDIR:
					parents = append(parents, n)
					child := visible && (insights || inspectableLeaf(n))
					idx, before := -1, totals[key]
					if child && depth > 0 {
						idx = out.openBranch(parents)
						child = idx >= 0
					}
					done := walk(fd, n, key, depth+1, child)
					if idx >= 0 {
						out.Branches[idx].Bytes = totals[key] - before
					}
					parents = parents[:len(parents)-1]
					if !done {
						return false
					}
				case unix.S_IFREG:
					if st.Nlink > 1 {
						if seen[st.Ino] {
							continue
						}
						if len(seen) >= 100000 {
							skip()
							continue
						}
						seen[st.Ino] = true
					}
					if st.Blocks < 0 || uint64(st.Blocks) > (^uint64(0)-totals[key])/512 {
						skip()
						continue
					}
					totals[key] += uint64(st.Blocks) * 512
					if st.Blocks > 0 && (insights || visible && inspectableLeaf(n)) {
						out.largest(parents, n, uint64(st.Blocks)*512)
					}
				default:
					skip()
				}
			}
			if e == io.EOF {
				return true
			}
			if e != nil {
				skip()
				return true
			}
		}
	}
	complete := true
	if len(roots) == 0 {
		complete = walk(root, ".", "", 0, true)
	} else {
		for _, d := range roots {
			parents = []string{d.name}
			key := d.name + "/"
			totals[key] = 0
			if !walk(d.fd, ".", key, 1, true) {
				complete = false
				break
			}
		}
	}
	if !complete {
		out.Partial = true
		out.Message = "Entry or time limit reached"
	} else if !out.Partial && ctx.Err() == nil {
		// A held directory descriptor can still lead to the old filesystem
		// after a detach or path swap. Reopen the configured path before
		// treating its contents as a comparable snapshot.
		if !unchanged() {
			out.Partial = true
			out.Message = "Storage changed or unavailable"
		}
	}
	for name, n := range totals {
		if !strings.HasSuffix(name, "/") && n == 0 {
			continue
		}
		out.Folders = append(out.Folders, Folder{Name: name, Bytes: n})
	}
	sort.Slice(out.Folders, func(i, j int) bool {
		a, b := out.Folders[i], out.Folders[j]
		if a.Bytes == b.Bytes {
			return a.Name < b.Name
		}
		return a.Bytes > b.Bytes
	})
	out.Folders = out.Folders[:min(100, len(out.Folders))]
	out.finishBranches()
	out.interrupted(ctx)
	out.At = time.Now().UTC()
	return out
}
func (s *Scan) interrupted(ctx context.Context) {
	if err := ctx.Err(); err != nil {
		s.Partial = true
		s.Message = "Entry or time limit reached"
		if err == context.Canceled {
			s.Message = "Scan cancelled"
		}
	}
}

func compareScan(s *Scan, prev Scan) {
	if s.Partial || prev.Partial || prev.At.IsZero() || !prev.At.Before(s.At) || prev.Identity != s.Identity {
		return
	}
	s.Compared = prev.At
	compareGroups(s.Files, prev.Files)
	compareGroups(s.Branches, prev.Branches)
	compareGroups(s.Folders, prev.Folders)
}
func compareGroups(now, old []Folder) {
	for i, f := range now {
		for _, p := range old {
			if f.Name == p.Name {
				n := p.Bytes
				now[i].Previous = &n
				break
			}
		}
	}
}
