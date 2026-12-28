package beacon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// The reader runs with no network. Only these public fields leave it.
// Token names a mount in a fresh kernel snapshot, never a caller's path.
type hostItem struct {
	Name, Filesystem, Token string
	Locked                  bool
}
type hostEntry struct {
	hostItem
	path, device, mount, refreshKey, hostMount string
}
type hostResult struct {
	Scopes          map[string]string `json:",omitempty"`
	SystemIssue     string            `json:",omitempty"`
	Truncated       bool              `json:",omitempty"`
	Origin          string            `json:",omitempty"`
	Seal            string            `json:",omitempty"`
	System          string            `json:",omitempty"`
	Insights        bool              `json:",omitempty"`
	Items           []hostItem
	Limited         bool
	Sample          *Capacity
	Proof, Instance string
	Refreshing      bool `json:",omitempty"`
}
type hostReader struct {
	system, insights bool
	scanning         sync.Mutex
	tables           func() (mountTable, mountTable, error)
	probe            func(hostEntry) (hostResult, error)
	// A blocked filesystem retains its slot even when its client times out.
	busy    sync.Map
	refresh *mountRefresh
}

var noInventory = errors.New("host storage unavailable")

func readTable(path string) (mountTable, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, noInventory
	}
	defer f.Close()
	return parseTable(f)
}

func readerTables() (mountTable, mountTable, error) {
	own, err := readTable("/proc/self/mountinfo")
	if err != nil {
		return nil, nil, err
	}
	src := own["/inventory"]
	var flags unix.Statfs_t
	if src.kind != "proc" || src.root != "/1/mountinfo" || !own.visible(src) || unix.Statfs("/inventory", &flags) != nil || flags.Flags&unix.ST_RDONLY == 0 {
		return nil, nil, noInventory
	}
	host, err := readTable("/inventory")
	return host, own, err
}

func hostCandidate(row mountRow) bool {
	if !row.eligible() && !(row.point == "/" && row.kind == "btrfs") {
		return false
	}
	if row.point == "/" {
		return true
	}
	top := strings.SplitN(row.point[1:], "/", 2)[0]
	switch top {
	case "proc", "dev", "boot", "sys", "var", "usr", "etc", "opt", "snap", "tmp", "root", "lib", "lib64", "bin", "sbin", "lost+found":
		return false
	case "run":
		return strings.HasPrefix(row.point, "/run/media/")
	case "home":
		return row.point == "/home"
	}
	return true
}

func (r *hostReader) catalog() ([]hostEntry, bool, error) {
	return r.catalogFor(nil)
}

func (r *hostReader) catalogFor(out *hostResult) ([]hostEntry, bool, error) {
	host, own, err := r.tables()
	if err != nil || host["/"].id == "" || own["/"].id == "" {
		return nil, false, noInventory
	}
	byDevice := map[string]hostEntry{}
	limited := false
	for _, row := range host {
		if row.id == "" {
			limited = true
			continue
		}
		if !hostCandidate(row) || !host.visible(row) {
			continue
		}
		system := row.point == "/"
		name := strings.TrimPrefix(row.point, "/")
		path := "/sources" + row.point
		switch {
		case system:
			name = "System drive"
			path = "/sources/system"
		case row.point == "/mnt" || row.point == "/srv" || row.point == "/media" || strings.HasPrefix(row.point, "/mnt/") || strings.HasPrefix(row.point, "/media/") || strings.HasPrefix(row.point, "/srv/"):
			if !safeMountName(name) {
				limited = true
				continue
			}
			if strings.Contains(name, "dev-disk-by-") {
				name = "Storage " + digest(row.point)[:8]
			}
		case extraShare(own, row.point) && safeMountName("Shared/"+name):
			name = "Shared/" + name
			if strings.Contains(name, "dev-disk-by-") {
				name = "Storage " + digest(row.point)[:8]
			}
		default:
			// Avoid sharing private host paths with the dashboard.
			name = "Other storage " + digest(row.point)[:8]
			path = ""
		}
		bind := own[path]
		matched := path != "" && bind.id != "" && bind.device == row.device && bind.kind == row.kind && own.visible(bind)
		if system {
			matched = matched && (bind.root == filepath.Join(row.root, "etc/os-release") ||
				bind.root == filepath.Join(row.root, "usr/lib/os-release") || bind.root == filepath.Join(row.root, "lib/os-release"))
		} else {
			matched = matched && bind.root == row.root
		}
		token := digest("host-v1", row.point, row.device, row.id, row.root, row.kind, matched, bind.id)
		entry := hostEntry{hostItem: hostItem{name, row.kind, token, !matched}, path: path, device: row.device, mount: bind.id}
		if matched {
			// Only the container bind ID may vary across a redeploy.
			entry.hostMount = digest("host-mount-v1", row.point, row.device, row.id, row.parent, row.root, row.kind, bind.root)
		}
		if !matched && !system && path != "" && r.refresh != nil {
			if extraShare(own, path[len("/sources"):]) {
				entry.refreshKey = digest("refresh-v1", row.point, row.device, row.id, row.root, row.kind)
			}
		}
		// Prefer the system filesystem, then a readable alias, then stable order.
		if old, ok := byDevice[row.device]; ok {
			oldReady, newReady := old.refreshKey != "", entry.refreshKey != ""
			if old.Name == "System drive" || !system && (!old.Locked && entry.Locked ||
				old.Locked == entry.Locked && (oldReady && !newReady || oldReady == newReady && old.Name <= name)) {
				continue
			}
		}
		byDevice[row.device] = entry
	}
	entries := make([]hostEntry, 0, len(byDevice))
	for _, entry := range byDevice {
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, b hostEntry) int {
		if a.Name == b.Name {
			return 0
		}
		if a.Name == "System drive" {
			return -1
		}
		if b.Name == "System drive" {
			return 1
		}
		if a.Locked != b.Locked {
			if a.Locked {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	truncated := len(entries) > 64
	if truncated {
		entries = entries[:64]
		limited = true
	}
	if out != nil {
		r.scanScopes(out, entries, host, own, truncated)
	}
	return entries, limited, nil
}

// Use an O_PATH descriptor, including for the small system-file bind. Its
// contents are never read. Match both sides of the bind before using statfs.
func hostProbe(nonce string, entry hostEntry) (hostResult, error) {
	return probeAt(nonce, entry, "/sources/")
}
func probeAt(nonce string, entry hostEntry, prefix string) (hostResult, error) {
	fail := func() (hostResult, error) { return hostResult{}, noInventory }
	if entry.Locked || entry.path == "" || filepath.Clean(entry.path) != entry.path || !strings.HasPrefix(entry.path, prefix) {
		return fail()
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, entry.path, &unix.OpenHow{Flags: unix.O_CLOEXEC | unix.O_PATH, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return fail()
	}
	defer unix.Close(fd)
	var st unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BASIC_STATS|unix.STATX_MNT_ID|unix.STATX_BTIME, &st) != nil ||
		st.Attributes&unix.STATX_ATTR_MOUNT_ROOT == 0 ||
		fmt.Sprintf("%d:%d", st.Dev_major, st.Dev_minor) != entry.device || fmt.Sprint(st.Mnt_id) != entry.mount {
		return fail()
	}
	expected := uint16(unix.S_IFDIR)
	if entry.Name == "System drive" {
		expected = unix.S_IFREG
	}
	if st.Mode&unix.S_IFMT != expected {
		return fail()
	}
	var fs unix.Statfs_t
	if unix.Fstatfs(fd, &fs) != nil || fs.Flags&unix.ST_RDONLY == 0 {
		return fail()
	}
	c, problem := capacity(fs)
	if problem != "" {
		return fail()
	}
	instance := digest(nonce, entry.Token)
	var unique unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID_UNIQUE, &unique) == nil && unique.Mask&unix.STATX_MNT_ID_UNIQUE != 0 && unique.Mnt_id != 0 {
		instance = digest(entry.Token, unique.Mnt_id)
	}
	proof := digest(entry.Name, entry.device, entry.Filesystem, fs.Fsid, st.Ino, st.Btime)
	out := hostResult{Sample: &c, Proof: proof, Instance: instance}
	out.Origin = hostOrigin(entry, fs, st, diskSequence)
	if portable(entry.Filesystem) && entry.Name != "System drive" {
		out.Seal = filesystemSeal(fs, st)
	}
	return out, nil
}

func (r *hostReader) answer(id string) (hostResult, error) {
	var out hostResult
	if id != "list" && id != "verify" && !validDigest(id) {
		return out, noInventory
	}
	var list *hostResult
	if id == "list" || id == "verify" {
		list = &out
	}
	entries, limited, err := r.catalogFor(list)
	if err != nil {
		return out, err
	}
	if id == "list" || id == "verify" {
		out.Insights = r.insights
		out.Items = []hostItem{}
		for _, e := range entries {
			out.Items = append(out.Items, e.hostItem)
		}
		out.Limited = limited
		if id == "list" && r.refresh != nil {
			out.Refreshing = r.refresh.consider(r, refreshKey(entries, limited))
		}
		return out, nil
	}
	for _, e := range entries {
		if e.Token != id || e.Locked {
			continue
		}
		if _, ok := r.busy.LoadOrStore(e.device, true); ok {
			return out, noInventory
		}
		defer r.busy.Delete(e.device)
		measurement, err := r.probe(e)
		if err != nil {
			return out, err
		}
		current, _, err := r.catalog()
		if err != nil || !slices.Contains(current, e) {
			return out, noInventory
		}
		return measurement, nil
	}
	return out, noInventory
}
