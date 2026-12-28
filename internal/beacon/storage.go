// Package beacon monitors explicitly configured Linux paths. No client can write
// to monitored storage through this package.
package beacon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const GB uint64 = 1_000_000_000

type Config struct {
	Server    string
	Volumes   []Volume
	Providers []Provider
}
type Provider struct {
	web                                                    *webAccess
	Kind, URL, SecretFile, Username, Volume, Prefix, Topic string
	// Omit zero for backwards-compatible fingerprints of read-only connections.
	BufferGB               uint64 `json:",omitempty"`
	Independent            bool   `json:",omitempty"`
	PrivateRecovery        bool   `json:",omitempty"`
	TempVolume, TempPrefix string `json:",omitempty"`
	RepairGB, UnpackGB     uint64 `json:",omitempty"`
}
type Volume struct {
	ID, Name, Path string
	RequireMount   bool
	Marker         string
	Rules          *Rules
}
type Rules struct {
	Unit                        string
	Critical, Warning, Recovery uint64
	Dwell, Interval             int
}

func Defaults() Rules { return Rules{"%", 5, 10, 12, 300, 30} }
func (r Rules) Validate(total uint64) error {
	if r.Interval < 5 || r.Interval > 86400 || r.Dwell < 1 || r.Dwell > 86400 {
		return errors.New("Check every 5–86400 seconds and wait 1–86400 seconds for recovery.")
	}
	if r.Critical == 0 || r.Critical >= r.Warning || r.Warning >= r.Recovery {
		return errors.New("Use positive limits in ascending order from critical to warning to recovery.")
	}
	switch r.Unit {
	case "%":
		if r.Recovery > 100 {
			return errors.New("Percentage limits cannot exceed 100.")
		}
	case "GB":
		if r.Recovery > ^uint64(0)/GB || total > 0 && r.Recovery > total/GB {
			return errors.New("Recovery exceeds drive capacity.")
		}
	default:
		return errors.New("Select GB or percent.")
	}
	return nil
}

var idPattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$")

func validLabel(s string) bool {
	return len(s) <= 120 && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n\x00")
}
func decode(data []byte, v any) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' || !utf8.Valid(data) {
		return errors.New("expected a UTF-8 JSON object")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	_, config := v.(*Config)
	if d.Decode(new(any)) != io.EOF || !uniqueFields(data, config) {
		return errors.New("expected one JSON object with distinct fields")
	}
	return nil
}
func ReadConfig(path string) (Config, error) {
	var c Config
	b, e := readLocal(path, 128<<10, false)
	if e != nil {
		return c, e
	}
	if decode(b, &c) != nil {
		return c, errors.New("invalid configuration, check JSON field names, types and size")
	}
	return c, c.Validate()
}
func (c Config) Validate() error {
	if !validLabel(c.Server) || len(c.Volumes) > 64 {
		return errors.New("provide a server name and at most 64 volumes")
	}
	ids := map[string]bool{}
	for _, v := range c.Volumes {
		if !idPattern.MatchString(v.ID) || ids[v.ID] || !validLabel(v.Name) || !filepath.IsAbs(v.Path) || v.Path == "/" || filepath.Clean(v.Path) != v.Path || strings.ContainsAny(v.Path, "\x00\r\n") || v.Marker != "" && !idPattern.MatchString(v.Marker) {
			return errors.New("invalid volume, unique ID, name and clean absolute non-root path required")
		}
		ids[v.ID] = true
		if v.Rules != nil {
			if err := v.Rules.Validate(0); err != nil {
				return err
			}
		}
	}
	seen := map[string]bool{}
	for _, p := range c.Providers {
		if seen[p.Kind] || !p.Valid() || (p.Kind != "ntfy" && !ids[p.Volume]) {
			return errors.New("invalid or duplicate provider, check deployment configuration")
		}
		if p.SecretFile != "" {
			for _, v := range c.Volumes {
				if below(v.Path, p.SecretFile) {
					return errors.New("credential files must be outside monitored paths")
				}
			}
		}
		if p.TempVolume != "" || p.TempPrefix != "" {
			if p.BufferGB == 0 || !ids[p.TempVolume] || !filepath.IsAbs(p.TempPrefix) || filepath.Clean(p.TempPrefix) != p.TempPrefix || strings.ContainsAny(p.TempPrefix, "\r\n\x00") || below(p.Prefix, p.TempPrefix) || below(p.TempPrefix, p.Prefix) {
				return errors.New("temporary storage needs a marked volume, a separate absolute client root and a buffer")
			}
			for _, v := range c.Volumes {
				if v.ID == p.TempVolume && (!v.RequireMount || v.Marker == "") {
					return errors.New("unverified temporary mount")
				}
			}
		}
		if p.RepairGB != 0 || p.UnpackGB != 0 {
			if p.Kind != "sab" || p.BufferGB == 0 || p.RepairGB == 0 || p.RepairGB > 1_000_000 || p.UnpackGB > 1_000_000 {
				return errors.New("per-job processing allowances need SABnzbd protection and a repair allowance, up to 1000000 GB each")
			}
		}
		if p.PrivateRecovery && privatePort(p) == "" {
			return errors.New("private recovery needs a protected headless client on its own IPv4 loopback port")
		}
		if p.Independent && p.BufferGB == 0 {
			return errors.New("independent protection needs a verified mapping and buffer")
		}
		if p.BufferGB > 0 {
			var mapped bool
			for _, v := range c.Volumes {
				if v.ID == p.Volume && v.RequireMount && v.Marker != "" {
					mapped = true
				}
			}
			if !mapped || p.Kind == "ntfy" || p.BufferGB > 1_000_000 || p.Prefix == "/" || !filepath.IsAbs(p.Prefix) || filepath.Clean(p.Prefix) != p.Prefix || strings.ContainsAny(p.Prefix, "\r\n\x00") {
				return errors.New("protection needs a marked mount, a clean client root and a positive buffer up to 1000000 GB")
			}
		}
		seen[p.Kind] = true
	}
	return nil
}

type Capacity struct {
	Total, Available, Used, Reserved, Inodes, FreeInodes uint64
}
type Reading struct {
	Capacity
	Pool      string
	Identity  string
	Binding   string
	rootProof string
	seal      string
	origin    string
	span      uint64
	Pinned    bool
}
type Observation struct {
	Reading
	Checked time.Time
	Good    time.Time
	Problem string
}
type Reader func(Volume) (Reading, string)

func capacity(s unix.Statfs_t) (Capacity, string) {
	unit := s.Frsize
	if unit == 0 {
		unit = s.Bsize
	}
	if unit <= 0 || s.Blocks == 0 || s.Bfree > s.Blocks || s.Bavail > s.Bfree || s.Blocks > ^uint64(0)/uint64(unit) {
		return Capacity{}, "Invalid filesystem counters"
	}
	u := uint64(unit)
	c := Capacity{s.Blocks * u, s.Bavail * u, (s.Blocks - s.Bfree) * u, (s.Bfree - s.Bavail) * u, 0, 0}
	if s.Files != 0 && s.Ffree <= s.Files && s.Files != ^uint64(0) {
		c.Inodes = s.Files
		c.FreeInodes = s.Ffree
	}
	return c, ""
}
func fsError(e error) string {
	switch {
	case errors.Is(e, unix.ENOENT):
		return "Path missing"
	case errors.Is(e, unix.EACCES), errors.Is(e, unix.EPERM):
		return "Permission denied"
	case errors.Is(e, unix.ELOOP):
		return "Symlink refused"
	case errors.Is(e, unix.ENOSYS):
		return "Kernel lacks safe path resolution"
	default:
		return "Storage unavailable"
	}
}
func openVolume(v Volume) (int, Reading, string) {
	var r Reading
	fd, e := unix.Openat2(unix.AT_FDCWD, v.Path, &unix.OpenHow{Flags: unix.O_CLOEXEC | unix.O_DIRECTORY | unix.O_PATH, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if e != nil {
		return -1, r, fsError(e)
	}
	fail := func(msg string) (int, Reading, string) { unix.Close(fd); return -1, Reading{}, msg }
	var st unix.Statx_t
	if e = unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BASIC_STATS|unix.STATX_MNT_ID|unix.STATX_BTIME, &st); e != nil {
		return fail(fsError(e))
	}
	if v.RequireMount && st.Attributes&unix.STATX_ATTR_MOUNT_ROOT == 0 {
		return fail("Expected mount missing")
	}
	var marker unix.Stat_t
	if v.Marker != "" {
		if unix.Fstatat(fd, v.Marker, &marker, unix.AT_SYMLINK_NOFOLLOW) != nil || marker.Mode&unix.S_IFMT != unix.S_IFREG {
			return fail("Identity marker missing")
		}
	}
	var s unix.Statfs_t
	if e = unix.Fstatfs(fd, &s); e != nil {
		return fail(fsError(e))
	}
	c, problem := capacity(s)
	if problem != "" {
		return fail(problem)
	}
	r.Capacity = c
	r.Pool = fmt.Sprintf("%d:%d", st.Dev_major, st.Dev_minor)
	r.Identity = fmt.Sprintf("%s/%d/%d", r.Pool, st.Mnt_id, st.Ino)
	// Observation evidence only. Mount IDs can change on recreation and
	// directory ctime changes with normal writes. Birth time is optional.
	r.rootProof = digest(v.Path, r.Pool, st.Ino, s.Type, s.Fsid, st.Btime)
	if strings.HasPrefix(v.ID, webDrive) {
		r.seal = filesystemSeal(s, st)
	}
	if v.Marker != "" {
		// Mount IDs change when a container is recreated. The device,
		// root and operator-managed marker must survive the transition.
		r.Binding = digest(r.Pool, st.Ino, marker.Dev, marker.Ino, marker.Ctim)
		r.Identity += "/" + r.Binding
	}
	// A direct bind can outlive a host unmount. It is still useful for
	// observation, but it must never authorise a download command.
	r.Pinned = os.Getenv("DISKBEACON_CONTAINER") == "1" && (!v.RequireMount || !propagatedChild(v.Path, st.Mnt_id))
	return fd, r, ""
}

// Linux mountinfo uses octal escapes. Build the decoder once per process.
var mountEscapes = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

// The packaged container must observe a mount *below* a dedicated slave
// bind. Checking the child's own propagation alone accepts pinned direct binds.
func propagatedChild(path string, mount uint64) bool {
	parent := filepath.Dir(path)
	if parent == "/" || mount == 0 {
		return false
	}
	f, e := os.Open("/proc/self/mountinfo")
	if e != nil {
		return false
	}
	defer f.Close()
	scan := bufio.NewScanner(io.LimitReader(f, 4<<20))
	var childParent, slave string
	id := strconv.FormatUint(mount, 10)
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) < 10 {
			return false
		}
		at := fields[4]
		if strings.Contains(at, `\`) {
			at = mountEscapes.Replace(at)
		}
		if fields[0] == id && at == path {
			childParent = fields[1]
		}
		if at == parent {
			for _, opt := range fields[6:] {
				if opt == "-" {
					break
				}
				if strings.HasPrefix(opt, "master:") {
					slave = fields[0]
				}
			}
		}
	}
	return scan.Err() == nil && slave != "" && slave == childParent
}

func Sample(v Volume) (Reading, string) {
	fd, r, msg := openVolume(v)
	if fd >= 0 {
		unix.Close(fd)
	}
	return r, msg
}

// Compare n/total to percent/100 without overflow or display rounding.
func percentCmp(n, total, percent uint64) int {
	a, b := bits.Mul64(n, 100)
	c, d := bits.Mul64(total, percent)
	if a < c || a == c && b < d {
		return -1
	}
	if a == c && b == d {
		return 0
	}
	return 1
}
func (r Rules) compare(c Capacity, x uint64) int {
	if r.Unit == "%" {
		return percentCmp(c.Available, c.Total, x)
	}
	if c.Available < x*GB {
		return -1
	}
	if c.Available == x*GB {
		return 0
	}
	return 1
}
func evaluate(o Observation, r Rules) (string, string, bool) {
	if o.Problem != "" {
		return "Unavailable", o.Problem, false
	}
	if o.Good.IsZero() {
		return "Checking", "Waiting for first sample", false
	}
	if r.Validate(o.Total) != nil {
		return "Unavailable", "Limits exceed capacity", false
	}
	if o.Inodes > 0 && percentCmp(o.FreeInodes, o.Inodes, 2) <= 0 {
		return "Critical", "Very few free inodes", false
	}
	if r.compare(o.Capacity, r.Critical) <= 0 {
		return "Critical", "Critical space limit reached", false
	}
	if o.Inodes > 0 && percentCmp(o.FreeInodes, o.Inodes, 5) <= 0 {
		return "Warning", "Running low on inodes", false
	}
	if r.compare(o.Capacity, r.Warning) <= 0 {
		return "Warning", "Low available space", false
	}
	return "Normal", "", r.compare(o.Capacity, r.Recovery) >= 0 && (o.Inodes == 0 || percentCmp(o.FreeInodes, o.Inodes, 7) >= 0)
}

type Transition struct {
	State, Reason string
	Since         time.Time
}

func (t *Transition) update(raw, reason string, clear bool, now time.Time, r Rules) {
	if raw != "Normal" {
		t.Since = time.Time{}
		if t.State == "Critical" && raw == "Warning" {
			t.Reason = "Below recovery limit"
			return
		}
		t.State = raw
		t.Reason = reason
		return
	}
	if t.State != "" && t.State != "Normal" && t.State != "Checking" {
		if !clear {
			t.Since = time.Time{}
			t.State = "Recovering"
			t.Reason = "Below recovery limit"
			return
		}
		if t.Since.IsZero() {
			t.Since = now
		}
		if now.Sub(t.Since) < time.Duration(r.Dwell)*time.Second {
			t.State = "Recovering"
			t.Reason = "Waiting for stable readings"
			return
		}
	}
	*t = Transition{State: "Normal"}
}

type target struct {
	mu            sync.Mutex
	v             Volume
	rules         Rules
	warningsOff   bool
	rulesRevision string
	obs           Observation
	tr            Transition
	wake          chan struct{}
	expected      string
	expectedRoot  string
	legacyRoot    string
	quarantined   bool
	// A preflight requires a check begun after the request, even if a
	// previous read of this path is already running.
	started, completed uint64
}
type View struct {
	ID, Name, Path, Pool, State, Reason string
	Capacity
	Rules                Rules
	Checked, Good, Since time.Time
	Age                  int64
	RequireMount, Marker bool
	Pinned               bool `json:",omitempty"`
	Managed              bool `json:",omitempty"`
	WarningsOff          bool `json:",omitempty"`
	RulesRevision        string
	binding              mountBinding
	span                 uint64
}

func newTarget(v Volume) *target {
	r := Defaults()
	if v.Rules != nil {
		r = *v.Rules
	}
	return &target{v: v, rules: r, rulesRevision: randomID(), wake: make(chan struct{}, 1)}
}
func (t *target) view(now time.Time) View { t.mu.Lock(); defer t.mu.Unlock(); return t.lockedView(now) }

func (t *target) alertCurrent(sent View, clock func() time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	v := t.lockedView(clock())
	return v.State == sent.State && (v.State == "Unavailable" || v.RulesRevision == sent.RulesRevision)
}

type mountBinding struct{ Marker, Identity string }

// An older unmarked scan recorded device/mount/inode. Only the mount
// number can legitimately change on an otherwise identical restart.
func sameLegacyRoot(old, current string) bool {
	a, b := strings.Split(old, "/"), strings.Split(current, "/")
	return len(a) == 3 && len(b) >= 3 && a[0] == b[0] && a[2] == b[2]
}

func (t *target) awaitingIdentity() bool {
	return t.quarantined || t.obs.Identity == "" && (t.expectedRoot != "" || t.legacyRoot != "")
}

func binding(v Volume, r Reading) mountBinding {
	if v.Marker == "" && r.rootProof != "" {
		return mountBinding{digest(""), r.rootProof}
	}
	if v.Marker == "" || r.Identity == "" || r.Pinned {
		return mountBinding{}
	}
	id := r.Binding
	if id == "" {
		id = digest(r.Pool, r.Identity)
	}
	return mountBinding{digest(v.Marker), id}
}

// Compare both elapsed and wall time. Linux monotonic time can pause
// during sleep. Negative jumps also invalidate a recovery window.
func outsideWindow(start, end time.Time, limit time.Duration) bool {
	elapsed, wall := end.Sub(start), end.Round(0).Sub(start.Round(0))
	return elapsed < 0 || elapsed > limit || wall < 0 || wall > limit
}

func (t *target) lockedView(now time.Time) View {
	o := t.obs
	s, reason := t.tr.State, t.tr.Reason
	if s == "" {
		s = "Checking"
	}
	age := int64(0)
	if !o.Good.IsZero() {
		age = max(0, int64(now.Sub(o.Good).Seconds()))
		if o.Problem == "" && outsideWindow(o.Good, now, time.Duration(2*t.rules.Interval)*time.Second) {
			s = "Stale"
			reason = "Check overdue"
		}
	}
	return View{t.v.ID, t.v.Name, t.v.Path, o.Pool, s, reason, o.Capacity, t.rules, o.Checked, o.Good, t.tr.Since, age, t.v.RequireMount, t.v.Marker != "", o.Pinned, false, t.warningsOff, t.rulesRevision, binding(t.v, o.Reading), o.span}
}
func (t *target) record(at time.Time, r Reading, problem string) View {
	t.mu.Lock()
	defer t.mu.Unlock()
	if problem == "" {
		t.quarantined = true
		switch {
		case t.expected != "" && (t.v.Marker == "" || binding(t.v, r).Identity != t.expected):
			problem = "Marked storage changed since last run. Verify the drive and marker."
		case t.expectedRoot != "" && t.expectedRoot != r.rootProof ||
			t.legacyRoot != "" && !sameLegacyRoot(t.legacyRoot, r.Identity):
			problem = "Storage identity changed. Verify the original drive and path. Use a new drive ID for replacement storage."
		case t.obs.Identity != "" && t.obs.Identity != r.Identity ||
			t.obs.rootProof != "" && t.obs.rootProof != r.rootProof:
			problem = "Storage identity changed"
		default:
			t.quarantined = false
		}
	}
	t.completed = t.started
	if !t.obs.Checked.IsZero() && outsideWindow(t.obs.Checked, at, time.Duration(2*t.rules.Interval)*time.Second) {
		t.tr.Since = time.Time{}
		if t.tr.State == "Normal" {
			t.tr.State = "Recovering"
		}
	}
	t.obs.Checked = at
	t.obs.Problem = problem
	if problem == "" {
		t.obs.Reading = r
		t.obs.Good = at
	}
	s, why, clear := evaluate(t.obs, t.rules)
	t.tr.update(s, why, clear, at, t.rules)
	return t.lockedView(at)
}

// One worker per target, even if a kernel call cannot be interrupted. A timeout
// invalidates the response. Never stack retries behind a blocked filesystem.
func (t *target) loop(ctx context.Context, read Reader, clock func() time.Time, timeout time.Duration, publish func(View)) {
	for ctx.Err() == nil {
		t.mu.Lock()
		t.started++
		t.mu.Unlock()
		started := clock()
		type result struct {
			r Reading
			e string
		}
		ch := make(chan result, 1)
		go func() { r, err := read(t.v); ch <- result{r, err} }()
		var v View
		select {
		case <-ctx.Done():
			return
		case x := <-ch:
			finished := clock()
			// The timer and the response can both be ready after suspension.
			if outsideWindow(started, finished, timeout) {
				x.r, x.e = Reading{}, "Check timed out"
			}
			v = t.record(finished, x.r, x.e)
			publish(v)
		case <-time.After(timeout):
			v = t.record(clock(), Reading{}, "Check timed out")
			publish(v)
			select {
			case <-ctx.Done():
				return
			case <-ch:
			}
		}
		wait := max(time.Second, time.Duration(v.Rules.Interval)*time.Second-clock().Sub(started))
		select {
		case <-ctx.Done():
			return
		case <-t.wake:
		case <-time.After(wait):
		}
	}
}
