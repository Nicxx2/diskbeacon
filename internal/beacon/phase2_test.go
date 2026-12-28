package beacon

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Actual inventory parser, sockets, store and monitor. Only the pinned
// filesystem counters and kernel device generations are simulated.
func anchoredReader(t *testing.T, bind int, generation uint64) *hostReader {
	t.Helper()
	r := systemReader(t, bind, true, "")
	probe := r.probe
	r.probe = func(e hostEntry) (hostResult, error) {
		out, err := probe(e)
		fs := unix.Statfs_t{Type: unix.EXT4_SUPER_MAGIC, Fsid: unix.Fsid{Val: [2]int32{23, 45}}}
		st := unix.Statx_t{Dev_major: 8, Dev_minor: 1, Mask: unix.STATX_BTIME | unix.STATX_INO, Ino: 42, Btime: unix.StatxTimestamp{Sec: 77}}
		out.Origin = hostOrigin(e, fs, st, func(uint32, uint32) uint64 { return generation })
		return out, err
	}
	return r
}

func TestS70ReaderContinuity(t *testing.T) {
	for _, mode := range []string{"reader", "both", "web", "instance", "boot", "clone", "mount", "missing", "replacement", "atomic", "late",
		"generation", "generation-paused", "generation-save", "counter-lost", "unchanged"} {
		t.Run(mode, func(t *testing.T) {
			dir, path := privateDir(t), fixtureSocket(t)
			stop := startFixtureReader(t, path, anchoredReader(t, 11, 71))
			open := func() *App {
				a, err := New(Config{Server: "Lab"}, dir, "", "dev")
				if err != nil || a.attachHost(path) != nil {
					t.Fatal("cannot start lab")
				}
				a.sessions.tokens["test"] = time.Now().Add(time.Hour)
				return a
			}
			a := open()
			lab := webLabFor(t, a, dir)
			a.Start()
			waitForDrive(t, func() bool { return len(a.dashboard().Management.Rows) == 1 })
			driveAction(t, a, "monitor-folders", a.dashboard().Management.Rows[0].ID)
			waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
			d := a.dashboard()
			id := d.Volumes[0].ID
			point := d.History[id][0]
			rules := Rules{"GB", 10, 15, 20, 300, 30}
			settingsCall(a, warningPath, preference(d.Volumes[0], true, rules), 200, t)
			lab.subscribe(t, id)
			sub := a.web.current()["ntfy"].spec
			book := func() driveChoice {
				a.drives.mu.Lock()
				defer a.drives.mu.Unlock()
				return a.drives.book.Choices[0]
			}
			initial := book()
			a.scans.mu.Lock()
			a.scans.results[id] = Scan{ID: id, At: time.Now(), Message: "Private report"}
			a.scans.complete[id] = a.scans.results[id]
			a.scans.mu.Unlock()
			wire, _ := json.Marshal(a.dashboard())
			if !initial.Insights || initial.Origin == "" || bytes.Contains(wire, []byte(initial.Origin)) || bytes.Contains(wire, []byte("Origin")) {
				t.Fatal("origin missing or disclosed")
			}
			// Change only the generation, keeping the bind, proof and mount instance identical.
			changed := mode == "generation" || mode == "generation-paused" || mode == "generation-save"
			sameBind := changed || mode == "counter-lost" || mode == "unchanged"
			restart := mode == "web" || mode == "both" || mode == "boot"
			if restart {
				a.Close()
				lab.app = nil
			}
			if mode == "atomic" {
				if _, err := a.state.db.Exec(`CREATE TRIGGER reject_binding BEFORE INSERT ON settings WHEN NEW.k LIKE 'mount/%' BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
					t.Fatal(err)
				}
			}
			var calls atomic.Int32
			var restored atomic.Bool
			entered, release := make(chan struct{}, 1), make(chan struct{})
			if mode != "web" {
				stop()
				bind, generation := 21, uint64(71)
				if mode == "instance" || sameBind {
					bind = 11
				}
				if mode == "clone" || changed {
					generation++
				}
				if mode == "missing" {
					generation = 0
				}
				next := anchoredReader(t, bind, generation)
				if mode == "mount" {
					host := hostTable(t, mountLine(4, 0, "8:1", "/", "/", "ext4"))
					_, own, _ := next.tables()
					next.tables = func() (mountTable, mountTable, error) { return host, own, nil }
				}
				probe := next.probe
				next.probe = func(e hostEntry) (hostResult, error) {
					n := calls.Add(1)
					if mode == "late" && n == 1 {
						entered <- struct{}{}
						select {
						case <-release:
						case <-time.After(3 * time.Second):
							return hostResult{}, noInventory
						}
					}
					out, err := probe(e)
					if mode == "counter-lost" && !restored.Load() {
						out.Origin = ""
					}
					if mode == "replacement" {
						out.Proof = digest("replacement")
					}
					if mode == "instance" {
						out.Instance = digest("new kernel instance")
					}
					return out, err
				}
				if !restart {
					a.discovery.checkReader(time.Now())
					d = a.dashboard()
					if !d.Discovery.Offline || d.Volumes[0].Total != 0 || len(d.History[id]) != 0 || len(d.Scans) != 0 {
						t.Fatal("offline data trusted")
					}
				}
				startFixtureReader(t, path, next)
			}
			if restart {
				dial := a.web.dial
				a = open()
				lab.app = a
				if mode == "boot" {
					a.drives.boot = randomID()
				}
				a.web.dial = dial
				a.web.current()["ntfy"].link.p.web.dial = dial
				a.Start()
			} else {
				a.discovery.mu.Lock()
				a.discovery.started = time.Now().Add(-16 * time.Second)
				a.discovery.mu.Unlock()
				a.discovery.checkReader(time.Now())
			}
			if mode == "late" {
				select {
				case <-entered:
				case <-time.After(3 * time.Second):
					t.Fatal("verification missing")
				}
				// A user may review the card before the pinned probe returns.
				// Never run two checks on the same path or block a stop.
				settingsCall(a, drivesURL, driveBody(a.dashboard(), "resume", id), 429, t)
				driveAction(t, a, "stop", id)
				close(release)
				a.Close()
				lab.app = nil
				a = open()
				lab.app = a
				if book().Mode != "paused" || len(a.drives.live) != 0 {
					t.Fatal("late reply reversed stop")
				}
				return
			}
			switch mode {
			case "unchanged":
				waitForDrive(t, func() bool { d = a.dashboard(); return calls.Load() > 0 && d.Volumes[0].Total != 0 })
				driveAction(t, a, "stop", id)
				settingsCall(a, drivesURL, driveBody(a.dashboard(), "new", id), 409, t)
				driveAction(t, a, "resume", id)
				waitForDrive(t, func() bool { d = a.dashboard(); return len(d.Volumes) == 1 && d.Volumes[0].Total != 0 })
				if d.Volumes[0].ID != id || d.Volumes[0].Rules != rules || !slices.Contains(d.History[id], point) || book().Origin != initial.Origin || book().Insights {
					t.Fatal("original drive did not resume safely")
				}
			case "reader", "both", "web", "instance":
				waitForDrive(t, func() bool { d = a.dashboard(); return d.Volumes[0].Total != 0 && len(d.History[id]) > 0 })
				v := d.Volumes[0]
				a.scans.mu.Lock()
				stale := len(a.scans.results) != 0 || len(a.scans.complete) != 0
				a.scans.mu.Unlock()
				if stale || len(d.Scans) != 0 {
					t.Fatal("old report survived recreation")
				}
				if v.ID != id || v.Rules != rules || v.WarningsOff || !slices.Contains(d.History[id], point) || d.Management.Rows[0].Mode != "watch" ||
					(mode != "web" && (book().Insights || book().System != "" || book().Instance == initial.Instance)) {
					t.Fatal("unsafe or incomplete recovery")
				}
			default:
				waitForDrive(t, func() bool {
					d = a.dashboard()
					// Same-bind mismatches need both the sample and the attempted rebind.
					if sameBind && (calls.Load() < 2 || d.Discovery.Refreshing) {
						return false
					}
					return calls.Load() > 0 && len(a.drives.verifying) == 0 && d.Management.Rows[0].Mode == "review" && (mode != "atomic" || d.Degraded)
				})
				if d.Volumes[0].Total != 0 || len(d.History[id]) != 0 || len(d.Scans) != 0 || d.Management.Rows[0].Insights || book().Instance != initial.Instance {
					t.Fatal("unverified transfer")
				}
				if mode == "atomic" {
					a.Close()
					lab.app = nil
					a = open()
					lab.app = a
					if book().Instance != initial.Instance {
						t.Fatal("torn save")
					}
				}
				if mode == "counter-lost" {
					for _, action := range []string{"new", "resume"} {
						reply := settingsCall(a, drivesURL, driveBody(d, action, id), 409, t)
						if !strings.Contains(reply, "try again") || book() != initial || a.dashboard().Management.Rows[0].Mode != "review" {
							t.Errorf("missing counter allowed a decision or misleading advice for %s", action)
						}
					}
					restored.Store(true)
					driveAction(t, a, "resume", id)
					waitForDrive(t, func() bool { d = a.dashboard(); return d.Volumes[0].Total != 0 })
					if d.Volumes[0].ID != id || d.Volumes[0].Rules != rules || !slices.Contains(d.History[id], point) || book().Origin != initial.Origin || book().Insights {
						t.Fatal("original drive not restored after counter returned")
					}
				}
				if mode == "generation-save" {
					if _, err := a.state.db.Exec(`CREATE TRIGGER reject_choice BEFORE INSERT ON settings WHEN NEW.k LIKE 'drives/%' BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
						t.Fatal(err)
					}
					settingsCall(a, drivesURL, driveBody(d, "new", id), 503, t)
					if book() != initial || !a.dashboard().Degraded {
						t.Fatal("failed save changed the monitor")
					}
					a.Close()
					lab.app = nil
					a = open()
					lab.app = a
					if book() != initial || len(a.drives.book.Choices) != 1 {
						t.Fatal("failed replacement persisted")
					}
				}
				if mode == "generation-paused" {
					driveAction(t, a, "stop", id)
					d = a.dashboard()
				}
				if mode == "replacement" || mode == "generation" || mode == "generation-paused" {
					before := book()
					settingsCall(a, drivesURL, driveBody(d, "resume", id), 409, t)
					if book() != before || a.dashboard().Management.Revision != d.Management.Revision {
						t.Fatal("restored a different drive")
					}
					body := driveBody(d, "new", id)
					settingsCall(a, drivesURL, body, 200, t)
					if book().Mode != "archived" {
						t.Fatal("old monitor not archived")
					}
					settingsCall(a, drivesURL, body, 409, t)
					waitForDrive(t, func() bool { d = a.dashboard(); return len(d.Volumes) == 1 && d.Volumes[0].Total > 0 })
					v := d.Volumes[0]
					if v.ID == id || !v.WarningsOff || len(d.History[id]) > 0 || d.Management.Rows[0].Insights || a.web.current()["ntfy"].alerts[v.ID] != nil || len(a.targets) != 0 {
						t.Fatal("replacement inherited privileges")
					}
					if changed {
						a.Close()
						lab.app = nil
						a = open()
						lab.app = a
						saved := a.drives.book.Choices
						if len(saved) != 2 || saved[0].ID != id || saved[0].Origin != initial.Origin || saved[0].Mode != "archived" ||
							saved[0].Insights || saved[0].Tree != "" || saved[0].System != "" || saved[0].Picked != "" {
							t.Fatal("old monitor not safely archived")
						}
						fresh := saved[1]
						if fresh.ID != v.ID || fresh.Mode != "watch" || !fresh.QuietStart || fresh.Insights || fresh.Origin == "" || fresh.Origin == initial.Origin ||
							fresh.Hint != initial.Hint || fresh.Instance != initial.Instance || fresh.Proof != initial.Proof || fresh.Seal != initial.Seal {
							t.Fatal("generation-only replacement not isolated on restart")
						}
						var history []Point
						if err := a.state.get("history/"+id, &history); err != nil || !slices.Contains(history, point) ||
							a.web.current()["ntfy"].alerts[v.ID] != nil || len(a.drives.live) != 1 || a.drives.live[v.ID] == nil {
							t.Fatal("lost old history or restored stale binding")
						}
					}
				}
			}
			if c := a.web.current()["ntfy"]; c == nil || !reflect.DeepEqual(c.spec, sub) || lab.deliveries.Load() != 1 {
				t.Fatal("alert subscription changed or sent")
			}
		})
	}
}

func TestS71GenerationEvidence(t *testing.T) {
	if boundOrigin("", randomID()) != "" || boundOrigin(randomID(), "short") != "" {
		t.Fatal("weak origin")
	}
	q := folderRequest{Proof: randomID(), Instance: randomID(), Token: randomID(), Origin: "malformed", Rules: Defaults()}
	raw, _ := json.Marshal(q)
	if parseFolderRequest(raw, &folderRequest{}) {
		t.Fatal("malformed scan origin")
	}
	q.Origin = randomID()
	raw, _ = json.Marshal(q)
	if !parseFolderRequest(raw, &folderRequest{}) {
		t.Fatal("valid scan origin lost")
	}
	for _, bad := range []string{"", "0", "012", "-12", "18446744073709551616", "1\n2"} {
		if generationNumber(bad) != 0 {
			t.Fatal("accepted malformed sequence")
		}
	}
	for _, attrs := range []map[string]uint64{{"diskseq": 42}, {"partition": 1, "../diskseq": 42}, {"../diskseq": 42}, {}} {
		got := blockGeneration(func(s string) uint64 { return attrs[s] })
		if (got == 42) != (attrs["diskseq"] > 0 || attrs["partition"] > 0) {
			t.Fatal("wrong parent sequence")
		}
	}
	fs := unix.Statfs_t{Type: unix.EXT4_SUPER_MAGIC, Fsid: unix.Fsid{Val: [2]int32{23, 45}}}
	st := unix.Statx_t{Dev_major: 8, Dev_minor: 1, Ino: 2, Mask: unix.STATX_BTIME | unix.STATX_INO, Btime: unix.StatxTimestamp{Sec: 64}}
	e := hostEntry{hostMount: randomID(), hostItem: hostItem{Filesystem: "ext4"}}
	seq := func(a, b uint32) uint64 {
		if a != 8 || b != 1 {
			t.Fatal("wrong device")
		}
		return generationNumber("42")
	}
	first := hostOrigin(e, fs, st, seq)
	if !validDigest(first) {
		t.Fatal("no origin")
	}
	st.Ino++
	if hostOrigin(e, fs, st, seq) == first {
		t.Fatal("changed root")
	}
	for _, kind := range []string{"nfs4", "btrfs", "xfs", "cifs", "overlay"} {
		e.Filesystem = kind
		if hostOrigin(e, fs, st, seq) != "" {
			t.Fatal("inconsistent evidence accepted")
		}
	}
	e.Filesystem = "ext4"
	st.Mask = 0
	if hostOrigin(e, fs, st, seq) != "" {
		t.Fatal("missing birth time accepted")
	}
	for _, id := range []string{"list", "verify", randomID()} {
		var r hostResult
		if len(id) == 64 {
			r = hostResult{Proof: randomID(), Instance: randomID(), Sample: &Capacity{Total: 1, Used: 1}, Origin: "bad"}
		} else {
			r = hostResult{Items: []hostItem{}, Origin: first}
		}
		wire, _ := json.Marshal(r)
		if _, err := validatedHostReply(id, wire); err == nil {
			t.Fatal("invalid origin on wire")
		}
	}
}

func TestS72ReaderReturn(t *testing.T) {
	path := fixtureSocket(t)
	stop := startFixtureReader(t, path, fixtureReader(t))
	d := newDiscovery(hostScope, nil)
	d.reader = path
	d.view.Host = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	item := location{"System drive", "ext4", randomID()}
	d.inventory = func() ([]location, hostResult, error) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-ctx.Done():
				return nil, hostResult{}, noInventory
			case <-release:
			}
		}
		return []location{item}, hostResult{}, nil
	}
	go d.loop(ctx, nil)
	now := time.Now()
	d.request(now)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("no inventory")
	}
	stop()
	next := startFixtureReader(t, path, fixtureReader(t))
	close(release)
	waitForDrive(t, func() bool { return !d.snapshot(time.Now).Checking })
	if v := d.snapshot(time.Now); !v.Unavailable || len(v.Items) != 0 || len(v.spans) != 0 {
		t.Fatal("previous socket published late inventory")
	}
	for i := range 10 {
		d.checkReader(now.Add(time.Duration(i) * time.Second))
	}
	if d.snapshot(time.Now).Checking || calls.Load() != 1 {
		t.Fatal("retry storm")
	}
	d.checkReader(now.Add(16 * time.Second))
	waitForDrive(t, func() bool { return !d.snapshot(time.Now).Unavailable })
	v := d.snapshot(time.Now)
	if v.Offline || v.spans[item] == 0 || calls.Load() != 2 {
		t.Fatal("reader not recovered")
	}
	if !d.snapshot(func() time.Time { return v.Checked.Add(12 * time.Minute) }).Unavailable {
		t.Fatal("expired list visible")
	}
	// Access can disappear during the cooldown without replacing the
	// socket itself. Move only the disposable parent directory away.
	dir := filepath.Dir(path)
	if err := os.Rename(dir, dir+".hidden"); err != nil {
		t.Fatal(err)
	}
	d.checkReader(now.Add(17 * time.Second))
	if err := os.Rename(dir+".hidden", dir); err != nil {
		t.Fatal(err)
	}
	if socketStamp(path) != v.source {
		t.Fatal("socket was unexpectedly replaced")
	}
	d.checkReader(now.Add(18 * time.Second))
	if !d.snapshot(time.Now).Unavailable || calls.Load() != 2 {
		t.Fatal("old result exposed during cooldown")
	}
	d.checkReader(now.Add(32 * time.Second))
	waitForDrive(t, func() bool { return !d.snapshot(time.Now).Unavailable })
	if calls.Load() != 3 || d.snapshot(time.Now).spans[item] == v.spans[item] {
		t.Fatal("restored access reused stale readings")
	}
	next()
	d.checkReader(now.Add(33 * time.Second))
	if v = d.snapshot(time.Now); !v.Offline || !v.Unavailable || len(v.spans) != 0 {
		t.Fatal("missing socket kept evidence")
	}
}

func TestS77OriginReview(t *testing.T) {
	var m driveManager
	original := driveChoice{Relative: "Data", Filesystem: "ext4", Proof: randomID(), Hint: randomID(), Instance: randomID(), Seal: randomID(), Origin: randomID()}
	legacy := original
	legacy.Origin = ""
	if !m.canResume(legacy, original) || !m.canResume(legacy, legacy) || !m.canResume(original, original) {
		t.Fatal("matching or legacy monitor refused")
	}
	changed := original
	changed.Origin = randomID()
	if m.canResume(original, changed) || m.canResume(original, legacy) {
		t.Fatal("reused mount defeated saved device evidence")
	}
	changed.Instance = randomID()
	if m.canResume(original, changed) {
		t.Fatal("changed instance defeated conflicting evidence")
	}
	// A reboot changes the hint and origin together. Manual confirmation
	// must still check the previously saved filesystem evidence.
	changed.Hint = randomID()
	if !m.canResume(original, changed) {
		t.Fatal("reboot blocked confirmation")
	}
	changed.Seal = randomID()
	if m.canResume(original, changed) {
		t.Fatal("reboot bypassed filesystem verification")
	}
}
