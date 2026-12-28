package beacon

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// Locations are display hints, never Volume IDs, verified mounts or pool
// identities. Names are relative to the operator's discovery boundary.
type location struct {
	Name, Filesystem string
	ref              string
}
type discoveryView struct {
	source                         readerStamp
	scopes                         map[string]string
	systemIssue                    string
	truncated                      bool
	Offline                        bool `json:",omitempty"`
	spans                          map[location]uint64
	system                         string
	Insights                       bool `json:",omitempty"`
	Refreshing                     bool `json:",omitempty"`
	Host                           bool `json:",omitempty"`
	Items                          []location
	Checked                        time.Time
	Checking, Unavailable, Limited bool
}

const discoveryInterval = 10 * time.Minute

type discovery struct {
	reader    string
	recheck   func()
	after     func()
	sequence  uint64
	inventory func() ([]location, hostResult, error)
	ready     chan struct{}
	first     sync.Once
	mu        sync.Mutex
	view      discoveryView
	started   time.Time
	wake      chan struct{}
	read      func() ([]location, bool, error)
}

func safeMountName(name string) bool {
	if len(name) > 256 || !utf8.ValidString(name) || strings.TrimSpace(name) != name {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// NewWithDiscovery keeps the operator's scope independent from Config.
// Nothing in the dashboard can change this boundary or request a path.
func NewWithDiscovery(c Config, dir, keyPath, version, root string) (*App, error) {
	invalid := errors.New("discovery needs private state and a dedicated absolute storage directory")
	if dir == "" || root == "/" || !filepath.IsAbs(root) || filepath.Clean(root) != root || !safeMountName(root) {
		return nil, invalid
	}
	for _, system := range []string{"/proc", "/sys", "/dev", "/etc", "/boot", "/var/lib/docker", "/var/lib/containerd"} {
		if below(system, root) || below(root, system) {
			return nil, invalid
		}
	}
	private := []string{dir, keyPath}
	for _, p := range c.Providers {
		private = append(private, p.SecretFile)
	}
	for _, value := range private {
		if value != "" {
			full, err := filepath.Abs(value)
			if err != nil || below(root, full) || below(full, root) {
				return nil, invalid
			}
		}
	}
	a, err := New(c, dir, keyPath, version)
	if err != nil {
		return nil, err
	}
	a.discovery = newDiscovery(root, c.Volumes)
	a.drives, err = newDriveManager(a, root)
	if err != nil {
		a.Close()
		return nil, err
	}
	return a, nil
}

func newDiscovery(root string, configured []Volume) *discovery {
	return &discovery{
		ready: make(chan struct{}),
		wake:  make(chan struct{}, 1),
		view:  discoveryView{Items: []location{}},
		read: func() ([]location, bool, error) {
			f, err := os.Open("/proc/self/mountinfo")
			if err != nil {
				return nil, false, err
			}
			defer f.Close()
			return discoverMounts(f, root, configured)
		},
	}
}

// At most one read, with no queue of retries. A stuck kernel read cannot
// hold an App lock, a connection, or shutdown. Selection also checks a fresh table before committing.
func (d *discovery) request(now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.view.Checking || !d.started.IsZero() && now.Sub(d.started) < 15*time.Second {
		return false
	}
	d.view.Checking = true
	d.started = now
	d.wake <- struct{}{}
	return true
}
func (d *discovery) run(ctx context.Context) {
	ticker := time.NewTicker(discoveryInterval)
	defer ticker.Stop()
	d.loopTimer(ctx, ticker.C, ticker)
}

func (d *discovery) loop(ctx context.Context, ticks <-chan time.Time) {
	d.loopTimer(ctx, ticks, nil)
}
func (d *discovery) loopTimer(ctx context.Context, ticks <-chan time.Time, ticker *time.Ticker) {
	var changes <-chan time.Time
	if d.reader != "" {
		probe := time.NewTicker(3 * time.Second)
		defer probe.Stop()
		changes = probe.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticks:
			d.request(now)
		case now := <-changes:
			d.checkReader(now)
		case <-d.wake:
			if ctx.Err() != nil {
				return
			}
			var result hostResult
			source := socketStamp(d.reader)
			var items []location
			var err error
			if d.inventory != nil {
				items, result, err = d.inventory()
			} else {
				items, result.Limited, err = d.read()
			}
			current := socketStamp(d.reader)
			d.mu.Lock()
			recheck := !d.view.Checked.IsZero() || d.view.Unavailable
			if d.view.source != source {
				d.view.spans = nil
			}
			d.view.source = source
			d.view.Offline = d.reader != "" && current == (readerStamp{})
			d.first.Do(func() {
				if d.ready != nil {
					close(d.ready)
				}
			})
			d.view.Checking = false
			d.view.Unavailable = err != nil || d.view.Offline || source != current || time.Since(d.started) > 10*time.Second
			d.view.Refreshing = !d.view.Unavailable && result.Refreshing
			d.view.Insights = !d.view.Unavailable && result.Insights
			d.view.system = result.System
			d.view.scopes, d.view.systemIssue, d.view.truncated = result.Scopes, result.SystemIssue, result.Truncated
			if !d.view.Unavailable {
				now := time.Now().UTC()
				d.track(items, now)
				d.view.Items, d.view.Limited, d.view.Checked = items, result.Limited, now
			} else {
				d.view.spans = nil
			}
			hostRetry := d.view.Host && (d.view.Unavailable || d.view.Refreshing)
			recheck = recheck && !d.view.Unavailable && d.view.Host
			d.mu.Unlock()
			if recheck && d.recheck != nil {
				d.recheck()
			}
			if d.after != nil {
				d.after()
			}
			if ticker != nil && d.view.Host {
				if hostRetry {
					ticker.Reset(30 * time.Second)
				} else {
					ticker.Reset(discoveryInterval)
				}
			}
		}
	}
}

// Watch only the local private socket, even when the dashboard is closed.
// The stamp detects replacement, never establishes storage identity.
type readerStamp struct {
	dev, ino uint64
	changed  unix.Timespec
}

func socketStamp(path string) readerStamp {
	var st unix.Stat_t
	if path == "" || unix.Lstat(path, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFSOCK {
		return readerStamp{}
	}
	return readerStamp{st.Dev, st.Ino, st.Ctim}
}

func (s readerStamp) live(path string) bool {
	return s != (readerStamp{}) && s == socketStamp(path)
}

func (d *discovery) checkReader(now time.Time) {
	source := socketStamp(d.reader)
	d.mu.Lock()
	changed := d.view.source != source
	if changed {
		// Invalidate immediately, even when a refresh is rate-limited.
		// The same socket can return after its parent becomes accessible.
		d.view.source = readerStamp{}
		d.view.Unavailable = true
		d.view.spans = nil
	}
	if d.view.Unavailable {
		d.view.Offline = source == (readerStamp{})
	}
	d.mu.Unlock()
	if changed {
		d.request(now)
	}
}

func (d *discovery) snapshot(clock func() time.Time) discoveryView {
	d.mu.Lock()
	defer d.mu.Unlock()
	// Capture time under the same lock as publication. A just-finished
	// read could otherwise look newer than the dashboard's clock.
	now := clock()
	v := d.view // Published slices are immutable.
	slow := v.Checking && now.Sub(d.started) > 10*time.Second
	expired := !v.Checked.IsZero() && (now.Before(v.Checked) || now.Sub(v.Checked) > discoveryInterval+time.Minute)
	if slow || expired {
		v.Unavailable = true
	}
	return v
}

type mountRow struct{ id, parent, device, root, point, kind string }

func mountNumber(s string) bool {
	n, err := strconv.ParseUint(s, 10, 64)
	return err == nil && strconv.FormatUint(n, 10) == s
}

// nsfs uses kernel namespace handles rather than absolute paths. Docker
// pins these for bridge networks. Retain the row for parent validation but
// never offer it as storage, or allow that syntax for a real filesystem.
func validMountRoot(row mountRow) bool {
	// When reading the host table from a private cgroup namespace the
	// kernel can represent its ancestor as /../.. . This is a label,
	// never a path to clean, resolve, display or offer as a drive.
	if (row.kind == "cgroup2" || row.kind == "cgroup") && (row.point == "/sys/fs/cgroup" || strings.HasPrefix(row.point, "/sys/fs/cgroup/")) && strings.HasPrefix(row.root, "/..") {
		rest := row.root
		for strings.HasPrefix(rest, "/..") {
			rest = rest[3:]
		}
		return rest == ""
	}
	if filepath.IsAbs(row.root) {
		return filepath.Clean(row.root) == row.root
	}
	if row.kind != "nsfs" {
		return false
	}
	name, suffix, ok := strings.Cut(row.root, ":[")
	if !ok {
		return false
	}
	id, end := strings.CutSuffix(suffix, "]")
	switch name {
	case "net", "mnt", "uts", "ipc", "user", "cgroup", "time", "pid":
		return end && id != "0" && mountNumber(id)
	}
	return false
}
func parseMountRow(line string) (mountRow, bool) {
	// Split only on ASCII spaces. Unicode whitespace may be part of a name.
	left, right, ok := strings.Cut(line, " - ")
	fields := strings.SplitN(left, " ", 7)
	suffix := strings.SplitN(right, " ", 3)
	if !ok || len(fields) < 6 || len(suffix) != 3 || fields[5] == "" || suffix[0] == "" || suffix[1] == "" || suffix[2] == "" {
		return mountRow{}, false
	}
	row := mountRow{fields[0], fields[1], fields[2], mountEscapes.Replace(fields[3]), mountEscapes.Replace(fields[4]), suffix[0]}
	major, minor, _ := strings.Cut(row.device, ":")
	if row.id == "0" || !mountNumber(row.id) || !mountNumber(row.parent) || !mountNumber(major) || !mountNumber(minor) ||
		!filepath.IsAbs(row.point) || filepath.Clean(row.point) != row.point || !validMountRoot(row) {
		return mountRow{}, false
	}
	return row, true
}

func (row mountRow) eligible() bool {
	// Subdirectory and file binds cannot be distinguished without opening
	// them. Only offer filesystem roots. Subvolume binds stay manual.
	if row.root != "/" {
		return false
	}
	switch row.kind {
	case "ext2", "ext3", "ext4", "xfs", "btrfs", "zfs", "f2fs", "exfat", "vfat", "ntfs", "ntfs3", "bcachefs", "jfs", "nilfs2", "udf", "iso9660", "nfs", "nfs4", "cifs", "smb3", "ceph":
		return true
	}
	return false
}

type mountTable map[string]mountRow

func (table mountTable) cover(path string) mountRow {
	for {
		if row, ok := table[path]; ok {
			return row
		}
		at := strings.LastIndexByte(path, '/')
		if at <= 0 {
			return table["/"]
		}
		path = path[:at]
	}
}

// A lexical prefix alone includes stale children of overmounted parents.
// Check each link against the *current* nearest covering mount. An empty
// row marks a stack, so neither the stack nor its descendants are offered.
func (table mountTable) visible(row mountRow) bool {
	for row.point != "/" {
		parent := table.cover(filepath.Dir(row.point))
		if parent.id == "" || parent.id != row.parent {
			return false
		}
		row = parent
	}
	return true
}

func parseTable(r io.Reader) (mountTable, error) {
	invalid := errors.New("incomplete mount table")
	const limit = 4 << 20
	input := &io.LimitedReader{R: r, N: limit + 1}
	reader := bufio.NewReaderSize(input, 64<<10)
	table := mountTable{}
	ids := map[string]bool{}
	for {
		line, err := reader.ReadSlice('\n')
		if input.N == 0 {
			return nil, invalid
		}
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil || len(ids) >= 8192 {
			return nil, invalid
		}
		row, ok := parseMountRow(string(line[:len(line)-1]))
		if !ok || ids[row.id] {
			return nil, invalid
		}
		ids[row.id] = true
		if _, exists := table[row.point]; exists {
			table[row.point] = mountRow{}
		} else {
			table[row.point] = row
		}
	}
	return table, nil
}

func discoverMounts(r io.Reader, root string, configured []Volume) ([]location, bool, error) {
	table, err := parseTable(r)
	if err != nil {
		return nil, false, err
	}
	invalid := errors.New("incomplete mount table")
	if scope := table.cover(root); scope.id == "" || !table.visible(scope) {
		return nil, false, invalid
	}
	excluded := map[string]bool{}
	for _, v := range configured {
		cover := table.cover(v.Path)
		if !v.RequireMount || cover.point == v.Path {
			excluded[cover.device] = true
		}
	}
	// Deduplicate only within this observation. A device number is not a
	// persistent identity. A matching configured location always wins.
	chosen := map[string]location{}
	limited := false
	for path, row := range table {
		name, ok := strings.CutPrefix(path, root+"/")
		if !ok {
			continue
		}
		if row.id == "" {
			limited = true
			continue
		}
		if !row.eligible() || excluded[row.device] {
			continue
		}
		if !safeMountName(name) || !table.visible(row) {
			limited = true
			continue
		}
		if previous, exists := chosen[row.device]; !exists || name < previous.Name {
			chosen[row.device] = location{strings.Clone(name), strings.Clone(row.kind), row.device + "/" + row.id}
		}
	}
	items := make([]location, 0, len(chosen))
	for _, item := range chosen {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	if len(items) > 64 {
		kept := make([]location, 64)
		copy(kept, items)
		items, limited = kept, true
	}
	return items, limited, nil
}
