package beacon

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Publish real discovery refreshes without waiting for the timer.
func setInventory(t *testing.T, a *App, items []location) {
	t.Helper()
	d := a.discovery
	d.mu.Lock()
	d.read = func() ([]location, bool, error) { return items, false, nil }
	d.started = time.Time{}
	d.mu.Unlock()
	if !d.request(time.Now()) {
		t.Fatal("inventory busy")
	}
	waitForDrive(t, func() bool { return !d.snapshot(time.Now).Checking })
}

func TestS56DriveGap(t *testing.T) {
	a := driveApp(t, privateDir(t))
	d := a.dashboard()
	driveAction(t, a, "monitor", d.Management.Rows[0].ID, d.Management.Rows[1].ID)
	waitForDrive(t, func() bool { d = a.dashboard(); return len(d.History) == 2 })
	id := d.Volumes[0].ID
	old := driveBody(d, "stop", id)
	setInventory(t, a, demoDisks[1:])
	if d = a.dashboard(); d.Volumes[0].Total != 0 || len(d.History[id]) != 0 {
		t.Fatal("missing drive visible")
	}
	if a.state.trendFor(d, id, d.AsOf) != nil {
		t.Fatal("daily history visible after disconnection")
	}
	setInventory(t, a, demoDisks)
	d = a.dashboard()
	if d.Volumes[0].Total != 0 || len(d.History[id]) != 0 || d.Volumes[1].Total == 0 {
		t.Fatal("old sample appeared after a gap or healthy peer hidden")
	}
	if a.state.trendFor(d, id, d.AsOf) != nil || a.state.trendFor(d, d.Volumes[1].ID, d.AsOf) == nil {
		t.Fatal("daily history crossed an inventory gap or lost the healthy peer")
	}
	settingsCall(a, drivesURL, old, 409, t)
	a.drives.live[id].t.wake <- struct{}{}
	waitForDrive(t, func() bool { d = a.dashboard(); return d.Volumes[0].Total > 0 })
	if d.Volumes[0].ID != id || len(d.History[id]) != 1 {
		t.Fatal("did not recover original")
	}
}

func TestS57DriveRenumber(t *testing.T) {
	a := driveApp(t, privateDir(t))
	original := demoDisks[0]
	changed := location{original.Name, original.Filesystem, "8:4/18"}
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		item := a.discovery.snapshot(time.Now).Items[0]
		r := fixtureDisk(item)
		r.rootProof = digest(item.ref)
		r.seal = digest("original filesystem")
		return r, item.ref, ""
	}
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	id := a.dashboard().Volumes[0].ID
	setInventory(t, a, []location{changed})
	if d := a.dashboard(); d.Management.Rows[0].Mode != "review" || d.Volumes[0].Total != 0 {
		t.Fatal("device change silently accepted")
	}
	driveAction(t, a, "resume", id)
	waitForDrive(t, func() bool { return a.dashboard().Volumes[0].Total > 0 })
}

// Synthetic metadata with independent mount and filesystem identifiers.
// The Linux mount lab checks kernel descriptor behaviour separately.
func identityApp(t *testing.T, dir string, items []location) *App {
	t.Helper()
	return driveAppWithEvidence(t, dir, items, digest("original filesystem"))
}
func driveAppWithEvidence(t *testing.T, dir string, items []location, evidence string) *App {
	t.Helper()
	a, err := NewWithDiscovery(Config{Server: "Lab"}, dir, "", "dev", "/storage")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	a.discovery.read = func() ([]location, bool, error) { return items, false, nil }
	a.drives.inspectItem = func(x location) (Reading, string, string) {
		r := fixtureDisk(x)
		r.rootProof = digest(x.Name, x.ref)
		r.seal = evidence
		if x.Name == "Replacement" {
			r.seal = digest("another filesystem")
		}
		return r, x.ref, ""
	}
	a.Start()
	waitForDrive(t, func() bool { return !a.discovery.snapshot(time.Now).Checking })
	return a
}

func TestS58DriveMove(t *testing.T) {
	dir := privateDir(t)
	start := []location{demoDisks[0]}
	moved := []location{{"New home", "ext4", "8:4/18"}}
	a := identityApp(t, dir, start)
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	original := a.dashboard().Volumes[0]
	id := original.ID
	settingsCall(a, warningPath, preference(original, true), 200, t)
	body, _ := json.Marshal(map[string]any{"Revision": a.dashboard().Management.Revision, "Action": "rename", "IDs": []string{id}, "Name": "Library"})
	settingsCall(a, drivesURL, string(body), 200, t)
	settingsCall(a, "/api/rules", fmt.Sprintf(`{"ID":%q,"Rules":{"Unit":"GB","Warning":15,"Critical":5,"Recovery":20,"Interval":30,"Dwell":300}}`, id), 200, t)
	a.Close()
	b := identityApp(t, dir, moved)
	d := b.dashboard()
	row := d.Management.Rows[0]
	if row.Available || !row.Movable || row.Name != "Library" || d.Volumes[0].Total != 0 || len(d.History) > 0 {
		t.Fatal("moved disk silently trusted or no review")
	}
	dest := d.Management.Rows[1].ID
	for _, ids := range [][]string{{id}, {id, id}, {id, "/storage/New home"}, {dest, id}, {id, dest, dest}} {
		settingsCall(b, drivesURL, driveBody(d, "reconnect", ids...), 400, t)
	}
	action := driveBody(d, "reconnect", id, dest)
	// The original location returned just before the check. Never transfer
	// its history to a possible clone at a different location.
	b.discovery.read = func() ([]location, bool, error) { return append(start, moved...), false, nil }
	settingsCall(b, drivesURL, action, 409, t)
	b.discovery.read = func() ([]location, bool, error) { return moved, true, nil }
	settingsCall(b, drivesURL, action, 409, t)
	b.discovery.read = func() ([]location, bool, error) { return moved, false, nil }
	settingsCall(b, drivesURL, action, 200, t)
	settingsCall(b, drivesURL, action, 409, t)
	verify := func(app *App) {
		waitForDrive(t, func() bool { return app.dashboard().Volumes[0].Total != 0 })
		d := app.dashboard()
		v := d.Volumes[0]
		if len(d.Management.Rows) != 1 || v.Name != "Library" || v.ID != id || v.Path != moved[0].Name || v.WarningsOff || v.Rules.Warning != 15 || len(d.History[id]) != 1 || d.Management.Rows[0].Insights || app.target(id) != nil || len(d.Connections) != 0 {
			t.Fatal("lost preference or inherited access")
		}
		raw, _ := json.Marshal(d)
		if strings.Contains(string(raw), digest("original filesystem")) || strings.Contains(string(raw), moved[0].ref) {
			t.Fatal("private evidence in dashboard")
		}
	}
	verify(b)
	b.Close()
	verify(identityApp(t, dir, moved))
}

func TestS59DriveReplacement(t *testing.T) {
	dir := privateDir(t)
	a := identityApp(t, dir, []location{demoDisks[0]})
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	v := a.dashboard().Volumes[0]
	settingsCall(a, warningPath, preference(v, true), 200, t)
	driveAction(t, a, "stop", v.ID)
	a.Close()
	replacement := []location{{"Replacement", "ext4", "8:3/6"}}
	b := identityApp(t, dir, replacement)
	d := b.dashboard()
	settingsCall(b, drivesURL, driveBody(d, "reconnect", v.ID, d.Management.Rows[1].ID), 409, t)
	if len(b.dashboard().Volumes) > 0 {
		t.Fatal("wrong location reused history")
	}
	setInventory(t, b, []location{demoDisks[0]})
	check := b.drives.inspectItem
	b.drives.inspectItem = func(x location) (Reading, string, string) {
		r, k, msg := check(x)
		r.seal = digest("different filesystem")
		return r, k, msg
	}
	settingsCall(b, drivesURL, driveBody(b.dashboard(), "resume", v.ID), 409, t)
	driveAction(t, b, "new", v.ID)
	waitForDrive(t, func() bool { return b.dashboard().Volumes[0].Total != 0 })
	d = b.dashboard()
	if d.Volumes[0].ID == v.ID || !d.Volumes[0].WarningsOff || len(d.History[v.ID]) > 0 || d.Management.Rows[0].Insights || b.drives.book.Choices[0].Mode != "archived" {
		t.Fatal("replacement inherited permissions")
	}
	var history []Point
	if err := b.state.get("history/"+v.ID, &history); err != nil || len(history) != 1 {
		t.Fatal("original history erased")
	}
}

func TestS60DriveCollision(t *testing.T) {
	a := identityApp(t, privateDir(t), []location{demoDisks[0], {"Twin", "ext4", "8:2/4"}})
	d := a.dashboard()
	driveAction(t, a, "monitor", d.Management.Rows[0].ID, d.Management.Rows[1].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 2 })
	d = a.dashboard()
	id := d.Volumes[0].ID
	driveAction(t, a, "stop", id)
	setInventory(t, a, []location{{"Moved", "ext4", "8:5/22"}, {"Twin", "ext4", "8:2/4"}})
	d = a.dashboard()
	settingsCall(a, drivesURL, driveBody(d, "reconnect", id, d.Management.Rows[2].ID), 409, t)
	if len(d.Volumes) != 1 || d.Volumes[0].Total == 0 || d.Volumes[0].Name != "Twin" {
		t.Fatal("peer affected by ambiguity")
	}
	setInventory(t, a, []location{demoDisks[0], {"Twin", "ext4", "8:2/4"}})
	driveAction(t, a, "resume", id) // unchanged exact mount
}

func TestS61DriveAtomic(t *testing.T) {
	dir := privateDir(t)
	start := []location{demoDisks[0]}
	a := identityApp(t, dir, start)
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	id := a.dashboard().Volumes[0].ID
	driveAction(t, a, "stop", id)
	setInventory(t, a, []location{{"Moved", "ext4", "8:3/7"}})
	d := a.dashboard()
	if _, err := a.state.db.Exec(`CREATE TRIGGER reject_binding BEFORE INSERT ON settings WHEN NEW.k LIKE 'mount/%' BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	settingsCall(a, drivesURL, driveBody(d, "reconnect", id, d.Management.Rows[1].ID), 503, t)
	if len(a.dashboard().Volumes) != 0 || a.drives.book.Choices[0].Relative != "Media" {
		t.Fatal("failed commit started a monitor")
	}
	a.Close()
	b := identityApp(t, dir, start)
	if c := b.drives.book.Choices[0]; c.ID != id || c.Relative != "Media" || c.Mode != "paused" {
		t.Fatal("torn identity survived restart")
	}
}

func TestS62DriveEvidence(t *testing.T) {
	st := unix.Statx_t{Ino: 2, Mask: unix.STATX_BTIME | unix.STATX_INO, Btime: unix.StatxTimestamp{Sec: 123, Nsec: 456}}
	fs := unix.Statfs_t{Type: unix.EXT4_SUPER_MAGIC, Fsid: unix.Fsid{Val: [2]int32{33, 44}}}
	seal := filesystemSeal(fs, st)
	if !validDigest(seal) {
		t.Fatal("complete descriptor evidence refused")
	}
	st.Mnt_id, st.Dev_minor = 88, 20
	fs.Bavail = 999
	if filesystemSeal(fs, st) != seal {
		t.Fatal("mount or free bytes changed filesystem fingerprint")
	}
	for _, change := range []func(*unix.Statfs_t, *unix.Statx_t){
		func(f *unix.Statfs_t, _ *unix.Statx_t) { f.Type = unix.NFS_SUPER_MAGIC },
		func(f *unix.Statfs_t, _ *unix.Statx_t) { f.Fsid = unix.Fsid{} },
		func(_ *unix.Statfs_t, s *unix.Statx_t) { s.Mask &^= unix.STATX_BTIME },
		func(_ *unix.Statfs_t, s *unix.Statx_t) { s.Ino = 0 },
		func(_ *unix.Statfs_t, s *unix.Statx_t) { s.Btime.Sec = 0 },
		func(_ *unix.Statfs_t, s *unix.Statx_t) { s.Btime.Nsec = 1e9 },
	} {
		x, y := fs, st
		change(&x, &y)
		if filesystemSeal(x, y) != "" {
			t.Fatal("weak proof accepted")
		}
	}
	st.Btime.Sec++
	if filesystemSeal(fs, st) == seal {
		t.Fatal("root replacement missed")
	}
	r := fixtureReader(t)
	list, _ := r.answer("list")
	item := list.Items[1]
	out, _ := r.answer(item.Token)
	out.Seal = seal
	good, _ := json.Marshal(out)
	if x, err := validatedHostReply(item.Token, good); err != nil || x.Seal != seal {
		t.Fatal("lost reader proof")
	}
	out.Seal = "invalid"
	bad, _ := json.Marshal(out)
	if _, err := validatedHostReply(item.Token, bad); err == nil {
		t.Fatal("bad reader evidence")
	}
	list.Seal = seal
	bad, _ = json.Marshal(list)
	if _, err := validatedHostReply("list", bad); err == nil {
		t.Fatal("inventory included filesystem evidence")
	}
}
func TestS63DriveDelayed(t *testing.T) {
	a := driveApp(t, privateDir(t))
	original := a.drives.inspect
	entered, release := make(chan struct{}), make(chan struct{})
	var slow atomic.Bool
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		if slow.CompareAndSwap(true, false) {
			close(entered)
			<-release
		}
		return original(v)
	}
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	d := a.dashboard()
	v := d.Volumes[0]
	w := a.drives.live[v.ID]
	if !a.drives.current(w, v) {
		t.Fatal("healthy sample rejected")
	}
	slow.Store(true)
	w.t.wake <- struct{}{}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("missing probe")
	}
	setInventory(t, a, nil)
	setInventory(t, a, demoDisks)
	close(release)
	waitForDrive(t, func() bool { return w.t.view(time.Now()).Checked.After(v.Checked) })
	if a.drives.current(w, v) || a.dashboard().Volumes[0].Total != 0 || len(a.dashboard().History) != 0 {
		t.Fatal("late result or queued alert crossed inventory gap")
	}
	settingsCall(a, warningPath, preference(v, true), 409, t)
	w.t.wake <- struct{}{}
	waitForDrive(t, func() bool { return a.dashboard().Volumes[0].Total > 0 })
	if a.drives.current(w, v) {
		t.Fatal("old alert revived on fresh sample")
	}
}

func TestS64DriveRestart(t *testing.T) {
	dir := privateDir(t)
	items := []location{demoDisks[0]}
	a := identityApp(t, dir, items)
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	id := a.dashboard().Volumes[0].ID
	a.Close()
	// Same path, mount reference, root proof and instance. Loss of the
	// additional evidence during an upgrade must not silently downgrade.
	b := driveAppWithEvidence(t, dir, items, "")
	waitForDrive(t, func() bool { return b.dashboard().Management.Rows[0].Mode == "review" })
	d := b.dashboard()
	if len(d.History) > 0 || d.Volumes[0].Total != 0 || len(d.Scans) > 0 || d.Protection != nil {
		t.Fatal("evidence downgrade")
	}
	settingsCall(b, drivesURL, driveBody(d, "resume", id), 409, t)
	b.Close()
	// A matching original on the original evidence can be observed again.
	c := identityApp(t, dir, items)
	waitForDrive(t, func() bool { return len(c.dashboard().History[id]) == 1 })
	if v := c.dashboard().Volumes[0]; v.ID != id || v.Total == 0 {
		t.Fatal("returning original unavailable")
	}
	driveAction(t, c, "stop", id)
	c.drives.mu.Lock()
	book := c.drives.book
	book.Choices = append([]driveChoice(nil), book.Choices...)
	c.drives.mu.Unlock()
	book.Choices[0].Seal = "damaged"
	if e := c.state.save(c.drives.key, book); e != nil {
		t.Fatal(e)
	}
	c.Close()
	broken, err := NewWithDiscovery(Config{Server: "Lab"}, dir, "", "dev", "/storage")
	if err == nil {
		broken.Close()
		t.Fatal("damaged proof accepted")
	}
}
