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
	seen := map[uint64]bool{}
	totals := map[string]uint64{}
	skip := func() { out.Partial = true; out.Skipped++ }
	var walk func(int, string, string, int) bool
	walk = func(parent int, name, group string, depth int) bool {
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
		for {
			entries, e := dir.ReadDir(128)
			for _, entry := range entries {
				if ctx.Err() != nil || out.Entries >= limit {
					return false
				}
				out.Entries++
				if out.Entries%256 == 0 {
					select {
					case <-ctx.Done():
						return false
					case <-time.After(25 * time.Millisecond):
					}
				}
				n := entry.Name()
				var st unix.Stat_t
				if unix.Fstatat(fd, n, &st, unix.AT_SYMLINK_NOFOLLOW) != nil {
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
					if !walk(fd, n, key, depth+1) {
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
	if !walk(root, ".", "", 0) {
		out.Partial = true
		out.Message = "Entry or time limit reached"
	} else if !out.Partial && ctx.Err() == nil {
		// A held directory descriptor can still lead to the old filesystem
		// after a detach or path swap. Reopen the configured path before
		// treating its contents as a comparable snapshot.
		if current, why := Sample(v); why != "" || current.Identity != identity {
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
	for i, f := range s.Folders {
		for _, p := range prev.Folders {
			if f.Name == p.Name {
				n := p.Bytes
				s.Folders[i].Previous = &n
				break
			}
		}
	}
}
