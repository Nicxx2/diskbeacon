package beacon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const drivesURL = "/api/settings/drives"

var demoDisks = []location{{"Media", "ext4", "8:1/3"}, {"Archive", "xfs", "8:2/4"}}

func driveApp(t *testing.T, dir string) *App {
	t.Helper()
	a, err := NewWithDiscovery(Config{Server: "Lab"}, dir, "", "dev", "/storage")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	a.discovery.read = func() ([]location, bool, error) { return demoDisks, false, nil }
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		for _, item := range demoDisks {
			if "/storage/"+item.Name == v.Path {
				return fixtureDisk(item), "session", ""
			}
		}
		return Reading{}, "", "missing"
	}
	a.Start()
	waitForDrive(t, func() bool { return !a.discovery.snapshot(time.Now).Checking })
	return a
}
func fixtureDisk(item location) Reading {
	r := readGB(85)
	r.rootProof = digest(item.Name)
	r.Identity = item.ref + "/42"
	r.Pool = strings.Split(item.ref, "/")[0]
	return r
}
func waitForDrive(t *testing.T, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatal("drive state timeout")
		}
		time.Sleep(2 * time.Millisecond)
	}
}
func driveBody(d dashboard, action string, ids ...string) string {
	b, _ := json.Marshal(map[string]any{"Revision": d.Management.Revision, "Action": action, "IDs": ids})
	return string(b)
}
func driveAction(t *testing.T, a *App, action string, ids ...string) {
	t.Helper()
	settingsCall(a, drivesURL, driveBody(a.dashboard(), action, ids...), 200, t)
}
func TestS26DriveSelection(t *testing.T) {
	dir := privateDir(t)
	a := driveApp(t, dir)
	d := a.dashboard()
	if len(d.Management.Rows) != 2 || len(d.Volumes) != 0 {
		t.Fatal("enrolled without consent")
	}
	ids := []string{d.Management.Rows[0].ID, d.Management.Rows[1].ID}
	body := driveBody(d, "monitor", ids...)
	settingsCall(a, drivesURL, body, 200, t)
	settingsCall(a, drivesURL, body, 409, t)
	waitForDrive(t, func() bool {
		d = a.dashboard()
		return len(d.Volumes) == 2 && d.Volumes[1].Total != 0 && len(d.History[d.Volumes[0].ID]) == 1
	})
	id := d.Volumes[0].ID
	if !d.Volumes[0].Managed || a.target(id) != nil || len(a.targets) != 0 || len(d.Discovery.Items) != 0 {
		t.Fatal("managed drive acquired extra permissions")
	}
	settingsCall(a, "/api/scan", fmt.Sprintf("{\"ID\":%q}", id), 404, t)
	epoch := a.guard.epoch.Load()
	settingsCall(a, "/api/rules", fmt.Sprintf("{\"ID\":%q,\"Rules\":{\"Unit\":\"GB\",\"Warning\":15,\"Critical\":5,\"Recovery\":20,\"Interval\":30,\"Dwell\":300}}", id), 200, t)
	if a.guard.epoch.Load() != epoch {
		t.Fatal("web rules interrupted protection")
	}
	name := strings.TrimSuffix(driveBody(d, "rename", id), "}") + ",\"Name\":\" Library \"}"
	settingsCall(a, drivesURL, name, 200, t)
	if a.dashboard().Volumes[0].Name != "Library" {
		t.Fatal("rename")
	}
	driveAction(t, a, "stop", id)
	d = a.dashboard()
	if len(d.Volumes) != 1 || len(d.History[id]) != 0 || d.Management.Rows[0].Mode != "paused" {
		t.Fatal("stopped monitor remained visible")
	}
	a.Close()
	b := driveApp(t, dir)
	if len(b.dashboard().Volumes) != 1 {
		t.Fatal("stop lost on restart")
	}
	driveAction(t, b, "resume", id)
	waitForDrive(t, func() bool { d = b.dashboard(); return len(d.Volumes) == 2 && d.Volumes[0].Total != 0 })
	if d.Volumes[0].ID != id || d.Volumes[0].Name != "Library" || d.Volumes[0].Rules.Warning != 15 || len(d.History[id]) != 1 {
		t.Fatal("lost rules, name or history")
	}
	b.Close()
	c := driveApp(t, dir)
	waitForDrive(t, func() bool { return c.dashboard().Volumes[0].Total != 0 })
	if c.dashboard().Volumes[0].ID != id {
		t.Fatal("active selection not restored")
	}
}
func TestS27DriveRequests(t *testing.T) {
	a := driveApp(t, privateDir(t))
	d := a.dashboard()
	id := d.Management.Rows[0].ID
	body := driveBody(d, "monitor", id)
	for _, s := range []string{"null", "{}", driveBody(d, "monitor", id, id), driveBody(d, "monitor", "/etc"), driveBody(d, "erase", id), strings.TrimSuffix(body, "}") + ",\"Path\":\"/\"}", strings.TrimSuffix(body, "}") + ",\"Name\":null}", strings.TrimSuffix(body, "}") + ",\"action\":\"ignore\"}"} {
		settingsCall(a, drivesURL, s, 400, t)
	}
	settingsCall(a, drivesURL, body, 401, t, func(r *http.Request) { r.Header.Del("Cookie") })
	settingsCall(a, drivesURL, body, 403, t, func(r *http.Request) { r.Header.Set("Origin", "https://other.invalid") })
	settingsCall(a, drivesURL+"?path=x", body, 400, t)
	settingsCall(a, drivesURL, "", 404, t)
	if len(a.dashboard().Volumes) != 0 {
		t.Fatal("invalid selection accepted")
	}
	var n atomic.Int32
	a.drives.inspect = func(Volume) (Reading, string, string) { n.Add(1); return Reading{}, "", "unexpected" }
	driveAction(t, a, "ignore", id)
	d = a.dashboard()
	if len(d.Discovery.Items) != 1 || d.Management.Rows[0].Mode != "ignored" {
		t.Fatal("ignore")
	}
	driveAction(t, a, "restore", d.Management.Rows[0].ID)
	if len(a.dashboard().Discovery.Items) != 2 || n.Load() != 0 {
		t.Fatal("unapproved storage read")
	}
}
func TestS28DriveMismatch(t *testing.T) {
	a := driveApp(t, privateDir(t))
	d := a.dashboard()
	first, second := d.Management.Rows[0].ID, d.Management.Rows[1].ID
	body := driveBody(d, "monitor", first, second)
	a.discovery.read = func() ([]location, bool, error) { return nil, false, errors.New("source-private") }
	if strings.Contains(settingsCall(a, drivesURL, body, 409, t), "source-private") {
		t.Fatal("source disclosed")
	}
	a.discovery.read = func() ([]location, bool, error) { return demoDisks, false, nil }
	good := a.drives.inspect
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		r, key, msg := good(v)
		if strings.HasSuffix(v.Path, "Archive") {
			r.Identity = "8:3/6/42"
		}
		return r, key, msg
	}
	settingsCall(a, drivesURL, body, 409, t)
	if len(a.dashboard().Volumes) != 0 {
		t.Fatal("batch partially enrolled")
	}
	a.drives.inspect = good
	driveAction(t, a, "monitor", first)
	waitForDrive(t, func() bool { return a.dashboard().Volumes[0].Total != 0 })
	id := a.dashboard().Volumes[0].ID
	driveAction(t, a, "stop", id)
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		r, key, msg := good(v)
		r.rootProof = digest("replacement")
		return r, key, msg
	}
	settingsCall(a, drivesURL, driveBody(a.dashboard(), "resume", id), 409, t)
	if len(a.dashboard().Volumes) != 0 {
		t.Fatal("replacement inherited monitor")
	}
	driveAction(t, a, "new", id)
	d = a.dashboard()
	if len(d.Volumes) != 1 || d.Volumes[0].ID == id || len(d.History[id]) != 0 {
		t.Fatal("new disk reused records")
	}
}
func TestS29DriveCancellation(t *testing.T) {
	a := driveApp(t, privateDir(t))
	d := a.dashboard()
	body := driveBody(d, "monitor", d.Management.Rows[0].ID)
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	good := a.drives.inspect
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		if v.Path == "/storage/Media" {
			close(entered)
			<-release
		}
		return good(v)
	}
	go func() {
		defer close(done)
		settingsCall(a, drivesURL, body, 408, t, func(r *http.Request) { *r = *r.WithContext(ctx) })
	}()
	<-entered
	cancel()
	<-done
	settingsCall(a, drivesURL, body, 429, t)
	driveAction(t, a, "monitor", d.Management.Rows[1].ID)
	close(release)
	waitForDrive(t, func() bool { return len(a.drives.verifying) == 0 })
	if len(a.dashboard().Volumes) != 1 || a.dashboard().Volumes[0].Name != "Archive" {
		t.Fatal("cancelled request committed or blocked a healthy drive")
	}
	settingsCall(a, drivesURL, body, 409, t)
}
func TestS30DrivePersistence(t *testing.T) {
	dir := privateDir(t)
	a := driveApp(t, dir)
	d := a.dashboard()
	if err := os.Rename(dir, dir+"-offline"); err != nil {
		t.Fatal(err)
	}
	settingsCall(a, drivesURL, driveBody(d, "monitor", d.Management.Rows[0].ID), 503, t)
	if err := os.Rename(dir+"-offline", dir); err != nil {
		t.Fatal(err)
	}
	if a.dashboard().Management.Revision != d.Management.Revision || len(a.dashboard().Volumes) != 0 {
		t.Fatal("failed save became visible")
	}
	// A detached state directory remains locked down until restart.
	settingsCall(a, drivesURL, driveBody(d, "ignore", d.Management.Rows[0].ID), 503, t)
	a.Close()
	a = driveApp(t, dir)
	d = a.dashboard()
	driveAction(t, a, "monitor", d.Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	driveAction(t, a, "ignore", a.dashboard().Management.Rows[1].ID)
	a.Close()
	b := driveApp(t, dir)
	if b.dashboard().Management.Rows[1].Mode != "ignored" {
		t.Fatal("ignore lost on restart")
	}
	b.Close()
	// Deployment choices win, and a disabled scope must expose no private records.
	cfg := Config{Server: "Lab", Volumes: []Volume{{ID: "explicit", Name: "Original", Path: "/storage/Media"}}}
	c, err := NewWithDiscovery(cfg, dir, "", "dev", "/storage")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.drives.live) != 0 || len(c.dashboard().Volumes) != 1 || c.dashboard().Volumes[0].ID != "explicit" {
		t.Fatal("duplicate monitoring")
	}
	c.Close()
	x, err := New(Config{Server: "Lab"}, dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	x.sessions.tokens["test"] = time.Now().Add(time.Hour)
	settingsCall(x, drivesURL, "{}", 404, t)
	if view := x.dashboard(); view.Management != nil || len(view.History) != 0 || len(view.Events) != 0 {
		t.Fatal("disabled scope leaked records")
	}
	key := b.drives.key
	book := b.drives.book
	book.Choices[0].Relative = "../escape"
	if err := x.state.save(key, book); err != nil {
		t.Fatal(err)
	}
	x.Close()
	if y, err := NewWithDiscovery(Config{Server: "Lab"}, dir, "", "dev", "/storage"); err == nil {
		y.Close()
		t.Fatal("invalid persisted path accepted")
	}
}
func TestS31DriveRaces(t *testing.T) {
	a := driveApp(t, privateDir(t))
	d := a.dashboard()
	body := driveBody(d, "monitor", d.Management.Rows[0].ID)
	good := a.drives.inspect
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		a.sessions.Lock()
		delete(a.sessions.tokens, "test")
		a.sessions.Unlock()
		return good(v)
	}
	settingsCall(a, drivesURL, body, 401, t)
	a.sessions.Lock()
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	a.sessions.Unlock()
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		driveAction(t, a, "ignore", d.Management.Rows[1].ID)
		return good(v)
	}
	settingsCall(a, drivesURL, body, 409, t)
	if len(a.dashboard().Volumes) > 0 {
		t.Fatal("revision changed while verifying")
	}
	a.drives.inspect = good
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				_ = a.dashboard()
			}
		})
	}
	driveAction(t, a, "monitor", d.Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	id := a.dashboard().Volumes[0].ID
	a.discovery.mu.Lock()
	a.discovery.view.Items = []location{{"Media", "ext4", "8:9/55"}, demoDisks[1]}
	a.discovery.mu.Unlock()
	wg.Wait()
	d = a.dashboard()
	if d.Volumes[0].Total != 0 || len(d.History[id]) != 0 || d.Volumes[0].State != "Unavailable" {
		t.Fatal("old readings visible after inventory changed")
	}
	settingsCall(a, "/api/rules", fmt.Sprintf("{\"ID\":%q,\"Rules\":{}}", id), 409, t)
	driveAction(t, a, "stop", id)
	a.discovery.mu.Lock()
	a.discovery.view.Unavailable = true
	a.discovery.mu.Unlock()
	settingsCall(a, drivesURL, driveBody(a.dashboard(), "resume", id), 409, t)
}
func TestS33DriveBoundaries(t *testing.T) {
	a := driveApp(t, privateDir(t))
	d := a.dashboard()
	id := d.Management.Rows[0].ID
	body := driveBody(d, "monitor", id)
	a.discovery.read = func() ([]location, bool, error) { return demoDisks, false, nil }
	good := a.drives.inspect
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		a.discovery.read = func() ([]location, bool, error) { return nil, false, nil }
		return good(v)
	}
	settingsCall(a, drivesURL, body, 409, t)
	a.drives.inspect = good
	var disks []location
	for i := range 64 {
		disks = append(disks, location{fmt.Sprint(i), "ext4", fmt.Sprintf("8:%d/%d", i, i+1)})
	}
	a.discovery.mu.Lock()
	a.discovery.view.Items = disks
	a.discovery.mu.Unlock()
	a.discovery.read = func() ([]location, bool, error) { return disks, true, nil }
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		for _, item := range disks {
			if v.Path == "/storage/"+item.Name {
				return fixtureDisk(item), "session", ""
			}
		}
		return Reading{}, "", "missing"
	}
	d = a.dashboard()
	var ids []string
	for _, row := range d.Management.Rows {
		ids = append(ids, row.ID)
	}
	settingsCall(a, drivesURL, driveBody(d, "monitor", append(ids, "extra")...), 400, t)
	driveAction(t, a, "monitor", ids...)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 64 })
	d = a.dashboard()
	if len(d.Volumes) != 64 || len(d.Discovery.Items) != 0 {
		t.Fatal("batch not atomic")
	}
	for _, bad := range []string{"", " ", "ab\u202Ecd", strings.Repeat("x", 121), "a\nb"} {
		label, _ := json.Marshal(bad)
		settingsCall(a, drivesURL, strings.TrimSuffix(driveBody(d, "rename", d.Volumes[0].ID), "}")+",\"Name\":"+string(label)+"}", 400, t)
	}
	raw, _ := json.Marshal(d)
	for _, secret := range []string{"8:0/1", a.drives.boot, a.drives.nonce, "/storage/", digest("session")} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("private evidence exposed")
		}
	}
}
func TestS34DriveReview(t *testing.T) {
	a := driveApp(t, privateDir(t))
	var remounted atomic.Bool
	good := a.drives.inspect
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		r, instance, why := good(v)
		if remounted.Load() {
			instance = "later"
		}
		return r, instance, why
	}
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	id := a.dashboard().Volumes[0].ID
	remounted.Store(true)
	a.drives.mu.Lock()
	w := a.drives.live[id]
	a.drives.mu.Unlock()
	w.t.wake <- struct{}{}
	waitForDrive(t, func() bool { return a.dashboard().Volumes[0].State == "Unavailable" })
	d := a.dashboard()
	if d.Management.Rows[0].Mode != "review" || d.Volumes[0].Total != 0 || len(d.History[id]) != 0 {
		t.Fatal("unconfirmed mount exposed records")
	}
	driveAction(t, a, "resume", id)
	waitForDrive(t, func() bool { return a.dashboard().Volumes[0].Total != 0 })
	d = a.dashboard()
	if d.Volumes[0].ID != id || d.Management.Rows[0].Mode != "watch" || len(d.History[id]) != 1 {
		t.Fatal("verified drive lost history")
	}
}
