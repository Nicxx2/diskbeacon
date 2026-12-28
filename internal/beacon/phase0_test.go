package beacon

import (
	"os"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Simulate one Linux system filesystem. Exercise the real table parser,
// reader socket, web monitor and SQLite, without opening any host mounts.
func systemReader(t *testing.T, bindID int, shared bool, extra string) *hostReader {
	t.Helper()
	r := fixtureReader(t)
	host := hostTable(t, mountLine(1, 0, "8:1", "/", "/", "ext4")+extra)
	binds := namespace + mountLine(bindID, 1, "8:1", "/usr/lib/os-release", "/sources/system", "ext4")
	if shared {
		binds += mountLine(bindID+1, 1, "8:1", "/srv", "/sources/srv", "ext4")
	}
	own := hostTable(t, binds)
	r.insights, r.system = true, true
	r.tables = func() (mountTable, mountTable, error) { return host, own, nil }
	return r
}

func TestS67ReaderRecreation(t *testing.T) {
	for _, mode := range []string{"reader", "both", "limited", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			dir := privateDir(t)
			path := fixtureSocket(t)
			extra := ""
			if mode == "limited" {
				extra = duplicateMount("/run/other")
			}
			first := systemReader(t, 11, true, extra)
			first.system = false
			stop := startFixtureReader(t, path, first)
			a, err := New(Config{Server: "Lab"}, dir, "", "dev")
			if err != nil {
				t.Fatal(err)
			}
			lab := webLabFor(t, a, dir)
			start := func() {
				if err := a.attachHost(path); err != nil {
					t.Fatal(err)
				}
				a.sessions.tokens["test"] = time.Now().Add(time.Hour)
				a.Start()
				waitForDrive(t, func() bool {
					d := a.dashboard()
					return !d.Discovery.Checking && !d.Discovery.Checked.IsZero() && len(d.Management.Rows) == 1
				})
			}
			start()
			row := a.dashboard().Management.Rows[0]
			if row.CanInspect || row.Relative != "System drive" {
				t.Fatal("unexpected initial scope")
			}
			driveAction(t, a, "monitor", row.ID)
			waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
			d := a.dashboard()
			id := d.Volumes[0].ID
			original := d.History[id][0]
			rules := Rules{"GB", 10, 15, 20, 300, 30}
			settingsCall(a, warningPath, preference(d.Volumes[0], true, rules), 200, t)
			lab.subscribe(t, id)
			before := a.web.current()["ntfy"].spec
			stale := driveBody(a.dashboard(), "stop", id)

			if mode == "both" {
				a.Close()
				lab.app = nil
			}
			stop()
			next := systemReader(t, 21, true, extra)
			if mode == "replacement" {
				probe := next.probe
				next.probe = func(e hostEntry) (hostResult, error) {
					r, err := probe(e)
					r.Proof = digest("replacement")
					return r, err
				}
			}
			startFixtureReader(t, path, next)
			if mode == "both" {
				dial := a.web.dial
				a, err = New(Config{Server: "Lab"}, dir, "", "dev")
				if err != nil {
					t.Fatal(err)
				}
				lab.app = a
				c := a.web.current()["ntfy"]
				if c == nil {
					t.Fatal("subscription missing after restart")
				}
				a.web.dial = dial
				c.link.p.web.dial = dial
				start()
			} else {
				// A cached token names the old bind until inventory is refreshed.
				a.drives.mu.Lock()
				watch := a.drives.live[id]
				a.drives.mu.Unlock()
				watch.t.wake <- struct{}{}
				waitForDrive(t, func() bool { return a.dashboard().Volumes[0].State == "Unavailable" })
				if d = a.dashboard(); d.Volumes[0].Total != 0 || len(d.History[id]) != 0 || d.Management.Rows[0].Mode != "watch" {
					t.Fatal("stale capacity exposed")
				}
				refreshInventory(t, a)
			}
			d = a.dashboard()
			if d.Management.Rows[0].Mode != "review" || d.Volumes[0].Total != 0 || len(d.History[id]) != 0 {
				t.Fatal("changed reader mount did not require review")
			}
			settingsCall(a, drivesURL, stale, 409, t)
			if mode == "replacement" {
				settingsCall(a, drivesURL, driveBody(d, "resume", id), 409, t)
				if a.dashboard().Management.Rows[0].Mode != "review" {
					t.Fatal("replacement inherited monitor")
				}
			} else {
				driveAction(t, a, "resume", id)
				waitForDrive(t, func() bool { d = a.dashboard(); return d.Volumes[0].Total != 0 && len(d.History[id]) != 0 })
				v := d.Volumes[0]
				row = d.Management.Rows[0]
				if mode != "both" && v.State != "Recovering" {
					t.Fatalf("expected recovery after a failed reading, got %s", v.State)
				}
				if v.ID != id || v.Rules != rules || v.WarningsOff || !slices.Contains(d.History[id], original) ||
					row.Insights || len(d.Scans) != 0 {
					t.Fatal("lost original or silently granted scans")
				}
				if d.Discovery.Limited != (mode == "limited") || !row.CanInspect {
					t.Fatal("unexpected scan permission after recovery")
				}
			}
			if c := a.web.current()["ntfy"]; c == nil || !reflect.DeepEqual(c.spec, before) || c.alerts[id] == nil || lab.deliveries.Load() != 1 {
				t.Fatal("topic lost, reassigned or sent unexpectedly")
			}
		})
	}
}

func refreshInventory(t *testing.T, a *App) {
	t.Helper()
	d := a.discovery
	d.mu.Lock()
	d.started = time.Time{}
	d.mu.Unlock()
	if !d.request(time.Now()) {
		t.Fatal("inventory busy")
	}
	waitForDrive(t, func() bool { return !d.snapshot(time.Now).Checking })
}

func duplicateMount(point string) string {
	return mountLine(41, 1, "0:41", "/", point, "tmpfs") +
		mountLine(42, 1, "0:42", "/", point, "tmpfs")
}

// An unrelated stack leaves this share verifiable. Conflicts below
// the share and missing binds still preclude granting access.
func TestS68LimitedScope(t *testing.T) {
	for _, tc := range []struct {
		name, duplicate string
		shared, valid   bool
	}{
		{"clean", "", true, true},
		{"unrelated", "/run/other", true, true},
		{"inside", "/srv/child", true, false},
		{"missing", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			extra := ""
			if tc.duplicate != "" {
				extra = duplicateMount(tc.duplicate)
			}
			r := systemReader(t, 11, tc.shared, extra)
			areas, key := r.systemAreas()
			if (len(areas) == 1 && validDigest(key)) != tc.valid || (!tc.valid && len(areas) != 0) {
				t.Fatal("independent share evidence")
			}
			sock := runFixtureReader(t, r)
			a, err := New(Config{Server: "Lab"}, privateDir(t), "", "dev")
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			if err = a.attachHost(sock); err != nil {
				t.Fatal(err)
			}
			a.sessions.tokens["test"] = time.Now().Add(time.Hour)
			a.Start()
			waitForDrive(t, func() bool { return len(a.dashboard().Management.Rows) == 1 })
			driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
			waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
			d := a.dashboard()
			row := d.Management.Rows[0]
			if d.Discovery.Limited != (tc.duplicate != "") || !row.Available || row.Insights ||
				row.CanInspect != tc.valid || d.Volumes[0].Available != 30*GB {
				t.Fatal("unexpected system scan capability or capacity")
			}
			if !row.CanInspect {
				settingsCall(a, drivesURL, driveBody(d, "folders", row.ID), 400, t)
			} else {
				driveAction(t, a, "folders", row.ID)
				if !a.dashboard().Management.Rows[0].Insights {
					t.Fatal("explicit grant missing")
				}
			}
			if d = a.dashboard(); d.Scanning != "" || len(d.Scans) != 0 {
				t.Fatal("implicit walk")
			}
		})
	}
}

func TestF15EmptyAndInaccessible(t *testing.T) {
	path := privateDir(t)
	fd, err := unix.Open(path, unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	scan := func() Scan {
		return walkRoots(t.Context(), fd, Scan{}, 100, true, func() bool { return true }, []folderRoot{{fd, "Shared"}})
	}
	if s := scan(); s.Partial || s.Skipped != 0 || len(s.Files) != 0 {
		t.Fatal("empty share")
	}
	if err = os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	// The suite runs as namespace root. Drop capabilities only on a
	// dedicated worker thread. Go retires that thread when the worker exits.
	result := make(chan Scan, 1)
	go func() {
		runtime.LockOSThread()
		defer close(result)
		caps := [2]unix.CapUserData{}
		if err := unix.Capset(&unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}, &caps[0]); err != nil {
			t.Error(err)
			return
		}
		result <- scan()
	}()
	s := <-result
	if err = os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	if !s.Partial || s.Skipped == 0 || len(s.Files) != 0 {
		t.Fatal("unreadable share looked empty")
	}
}

func (l *connectionLab) subscribe(t *testing.T, id string) {
	t.Helper()
	in := connectionRequest{Kind: "ntfy", Action: "open"}
	in.Revision = l.call(t, in, 200).Revision
	in.Action = "test"
	in.Topic, in.Secret = "synthetic-topic", l.credential
	in.Fields = &connectionFields{URL: exampleService, Drives: []string{id}, Events: []string{"Warning", "Critical"}}
	ticket := l.call(t, in, 200).Ticket
	in = connectionRequest{Kind: "ntfy", Action: "send", Revision: in.Revision, Ticket: ticket}
	l.call(t, in, 200)
	in.Action = "save"
	l.call(t, in, 200)
}

func TestN17SavedTopicEdit(t *testing.T) {
	l := webLab(t)
	l.subscribe(t, "test")
	current := l.app.web.current()["ntfy"]
	requests := l.calls.Load()
	in := connectionRequest{Kind: "ntfy", Action: "open"}
	out := l.call(t, in, 200)
	if out.Fields == nil || !reflect.DeepEqual(*out.Fields, current.spec.Fields) {
		t.Fatal("missing saved filters")
	}
	in.Revision = out.Revision
	in.Action = "test"
	in.Fields = out.Fields
	in.Fields.Events = []string{"Critical"}
	// Blank input is not consent to reuse credentials in the 0.2.0 API.
	l.call(t, in, 400)
	if l.calls.Load() != requests {
		t.Fatal("blank edit sent a request")
	}
	in.Topic, in.Secret = "synthetic-topic", l.credential
	ticket := l.call(t, in, 200).Ticket
	l.call(t, connectionRequest{Kind: "ntfy", Action: "cancel", Revision: in.Revision, Ticket: ticket}, 200)
	if l.app.web.current()["ntfy"] != current || l.deliveries.Load() != 1 ||
		!slices.Equal(current.spec.Fields.Events, []string{"Warning", "Critical"}) {
		t.Fatal("opening or cancelling changed delivery")
	}
}
