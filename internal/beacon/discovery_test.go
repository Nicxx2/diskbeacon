package beacon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const namespace = "1 0 0:1 / / rw - overlay overlay rw\n2 1 0:2 / /storage ro - tmpfs tmpfs ro\n"

func mountLine(id, parent int, dev, root, point, kind string) string {
	return fmt.Sprintf("%d %d %s %s %s ro,nosuid master:1 - %s source-private rw,token=private\n", id, parent, dev, root, point, kind)
}
func TestS18DiscoveryScope(t *testing.T) {
	table := namespace +
		mountLine(3, 2, "8:1", "/", "/storage/Media\\040A", "ext4") +
		mountLine(4, 2, "8:1", "/", "/storage/second", "ext4") +
		mountLine(5, 2, "8:1", "/private", "/storage/another", "ext4") +
		mountLine(6, 2, "8:2", "/", "/storage/USB", "exfat") +
		mountLine(7, 2, "0:17", "/", "/storage/NAS", "nfs4") +
		mountLine(8, 2, "0:18", "/", "/storage/share", "cifs") +
		mountLine(9, 2, "0:22", "/", "/storage/pool", "zfs") +
		mountLine(10, 9, "0:23", "/", "/storage/pool/photos", "zfs") +
		mountLine(11, 2, "0:24", "/", "/storage/empty", "tmpfs") +
		mountLine(12, 1, "8:7", "/", "/storage2/disk", "xfs") +
		mountLine(13, 2, "0:4", "/", "/storage/system", "overlay") +
		mountLine(14, 2, "8:4", "/single-file", "/storage/file", "xfs") +
		mountLine(15, 2, "0:8", "/", "/storage/not-ready", "autofs") +
		mountLine(16, 2, "0:9", "/", "/storage/unknown", "fuse.unknown") +
		mountLine(17, 2, "0:10", "/", "/storage/Old", "btrfs") +
		mountLine(18, 2, "0:11", "/", "/storage/duplicate", "xfs") +
		mountLine(19, 2, "0:11", "/", "/storage/alias", "xfs")
	items, limited, err := discoverMounts(strings.NewReader(table), "/storage", []Volume{{Path: "/storage/Media A/offline", RequireMount: true}, {Path: "/storage/alias/subfolder"}, {Path: "/storage/Old"}})
	expected := []location{{"Media A", "ext4", "8:1/3"}, {"NAS", "nfs4", "0:17/7"}, {"USB", "exfat", "8:2/6"}, {"pool", "zfs", "0:22/9"}, {"pool/photos", "zfs", "0:23/10"}, {"share", "cifs", "0:18/8"}}
	if err != nil || limited || !reflect.DeepEqual(items, expected) {
		t.Fatalf("scope: %#v %v %v", items, limited, err)
	}
	for _, s := range []string{namespace, namespace + mountLine(3, 2, "0:9", "/", "/storage/scratch", "tmpfs")} {
		if items, cut, err := discoverMounts(strings.NewReader(s), "/storage", nil); err != nil || cut || items == nil || len(items) != 0 {
			t.Fatal("valid empty table")
		}
	}
}
func TestS19DiscoveryBoundaries(t *testing.T) {
	good := mountLine(3, 2, "8:1", "/", "/storage/ok", "ext4")
	for _, s := range []string{"", namespace + "broken\n", namespace + strings.TrimSuffix(good, "\n"), namespace + good + good, namespace + strings.Replace(good, "8:1", "invalid", 1), namespace + strings.Repeat("x", 70000) + "\n", namespace + strings.Replace(good, "/storage/ok", "/storage/../outside", 1), namespace + strings.Repeat(good, 90000)} {
		if items, _, err := discoverMounts(strings.NewReader(s), "/storage", nil); err == nil || len(items) > 0 {
			t.Fatal("malformed mount table returned evidence")
		}
	}
	table := namespace + good +
		mountLine(4, 2, "8:2", "/", "/storage/covered", "ext4") +
		mountLine(5, 4, "8:3", "/", "/storage/covered/stale", "ext4") +
		mountLine(6, 4, "8:4", "/", "/storage/covered", "tmpfs") +
		mountLine(7, 2, "8:7", "/", "/storage/line\\012break", "ext4") +
		mountLine(8, 2, "8:8", "/", "/storage/x\u202egpj", "ext4") +
		mountLine(9, 2, "8:9", "/", "/storage/\xff", "ext4") +
		mountLine(10, 1, "8:6", "/", "/storage/hidden", "ext4") +
		mountLine(11, 2, "8:5", "/", "/storage/"+strings.Repeat("v", 400), "ext4")
	items, cut, err := discoverMounts(strings.NewReader(table), "/storage", nil)
	if err != nil || !cut || !reflect.DeepEqual(items, []location{{"ok", "ext4", "8:1/3"}}) {
		t.Fatalf("unsafe names or mounts: %#v %v %v", items, cut, err)
	}
	var large strings.Builder
	large.WriteString(namespace)
	for i := 200; i > 0; i-- {
		large.WriteString(mountLine(i+2, 2, fmt.Sprintf("8:%d", i), "/", fmt.Sprintf("/storage/a-%03d", i), "xfs"))
	}
	items, cut, err = discoverMounts(strings.NewReader(large.String()), "/storage", nil)
	if err != nil || !cut || len(items) != 64 || cap(items) > 64 || items[0].Name != "a-001" || items[63].Name != "a-064" {
		t.Fatal("unbounded or unstable inventory")
	}
}

func TestS20DiscoveryCache(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := newDiscovery("/storage", nil)
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	d.read = func() ([]location, bool, error) {
		switch calls.Add(1) {
		case 1:
			close(started)
			<-release
			return []location{{"Media", "ext4", "8:1/3"}}, false, nil
		case 2:
			return nil, false, errors.New("source-private")
		default:
			return []location{}, false, nil
		}
	}
	now := time.Now()
	go d.run(ctx)
	d.request(now)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("worker never started")
	}
	var group sync.WaitGroup
	for i := 0; i < 50; i++ {
		group.Go(func() {
			if d.request(now.Add(time.Minute)) || !d.snapshot(func() time.Time { return now }).Checking {
				t.Error("parallel refresh accepted")
			}
		})
	}
	group.Wait()
	if !d.snapshot(func() time.Time { return now.Add(time.Minute) }).Unavailable {
		t.Fatal("blocked reader still current")
	}
	close(release)
	wait := func() discoveryView {
		t.Helper()
		until := time.Now().Add(2 * time.Second)
		for time.Now().Before(until) {
			if v := d.snapshot(time.Now); !v.Checking {
				return v
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("no snapshot")
		return discoveryView{}
	}
	first := wait()
	if first.Unavailable || len(first.Items) != 1 || calls.Load() != 1 || d.request(now.Add(time.Second)) || !d.snapshot(func() time.Time { return now.Add(time.Hour) }).Unavailable {
		t.Fatalf("freshness or cooldown: unavailable=%t, items=%d, calls=%d, checked after start=%s", first.Unavailable, len(first.Items), calls.Load(), first.Checked.Sub(now))
	}
	now = now.Add(time.Minute)
	if !d.request(now) {
		t.Fatal("retry refused")
	}
	if v := wait(); !v.Unavailable || !reflect.DeepEqual(v.Items, first.Items) || v.Checked != first.Checked {
		t.Fatal("failure lost last good snapshot")
	}
	now = now.Add(time.Minute)
	if !d.request(now) {
		t.Fatal("recovery refused")
	}
	if v := wait(); v.Unavailable || v.Items == nil || len(v.Items) != 0 || calls.Load() != 3 {
		t.Fatal("confirmed empty not recovered")
	}
}
func TestS21DiscoveryAccess(t *testing.T) {
	dir := privateDir(t)
	cfg := Config{Server: "Lab"}
	for _, root := range []string{"", "/", "/storage/", "/proc", "/sys/disk", "/dev/fd", "relative", "/storage/../disk", dir, dir + "/disk", "/space\nname"} {
		if app, err := NewWithDiscovery(cfg, dir, "", "dev", root); err == nil {
			app.Close()
			t.Fatal("unsafe scope allowed")
		}
	}
	if app, err := NewWithDiscovery(cfg, "", "", "dev", "/storage"); err == nil {
		app.Close()
		t.Fatal("unauthenticated discovery")
	}
	a := settingsApp(t, dir, "Lab")
	if strings.Contains(settingsCall(a, "/api/dashboard", "", 200, t), "Discovery") {
		t.Fatal("enabled by default")
	}
	const action = "/api/discovery/refresh"
	settingsCall(a, action, "{}", 404, t)
	a.Close()
	a, err := NewWithDiscovery(cfg, dir, "", "dev", "/storage")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	var calls atomic.Int32
	a.discovery.read = func() ([]location, bool, error) {
		calls.Add(1)
		return discoverMounts(strings.NewReader(namespace+mountLine(3, 2, "8:1", "/", "/storage/Media", "ext4")), "/storage", nil)
	}
	a.Start()
	deadline := time.Now().Add(time.Second)
	for a.discovery.snapshot(time.Now).Checking && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	for _, body := range []string{"{\"Path\":\"/etc\"}", "{\"Action\":\"scan\"}", "null", "[]", "{}{}"} {
		settingsCall(a, action, body, 400, t)
	}
	settingsCall(a, action, "", 404, t)
	settingsCall(a, action, "{}", 401, t, func(r *http.Request) { r.Header.Del("Cookie") })
	settingsCall(a, action, "{}", 403, t, func(r *http.Request) { r.Header.Set("Origin", "https://other.invalid") })
	settingsCall(a, "/api/dashboard", "", 401, t, func(r *http.Request) { r.Header.Del("Cookie") })
	for i := 0; i < 20; i++ {
		s := settingsCall(a, "/api/dashboard", "", 200, t)
		var result dashboard
		if json.Unmarshal([]byte(s), &result) != nil || result.Discovery == nil || len(result.Discovery.Items) != 1 || !strings.Contains(s, "Media") || strings.Contains(s, "private") || strings.Contains(s, "/storage") || len(result.Volumes) > 0 || len(result.Scans) > 0 || len(result.Events) > 0 || result.Protection != nil || len(a.targets) > 0 {
			t.Fatal("unexpected dashboard change or disclosure")
		}
	}
	settingsCall(a, action, "{}", 429, t)
	if calls.Load() != 1 {
		t.Fatal("dashboard or denied requests polled mountinfo")
	}
	a.discovery.mu.Lock()
	a.discovery.started = time.Now().Add(-time.Minute)
	a.discovery.mu.Unlock()
	settingsCall(a, action, "{}", 202, t)
}
func BenchmarkDiscovery(b *testing.B) {
	var table strings.Builder
	table.WriteString(namespace)
	for i := 1; i <= 128; i++ {
		table.WriteString(mountLine(i+2, 2, fmt.Sprintf("8:%d", i), "/", fmt.Sprintf("/storage/a-%03d", i), "xfs"))
	}
	input := table.String()
	for b.Loop() {
		if items, cut, err := discoverMounts(strings.NewReader(input), "/storage", nil); err != nil || !cut || len(items) != 64 {
			b.Fatal("incomplete benchmark")
		}
	}
}

func TestS23DiscoveryReconcile(t *testing.T) {
	// Inject ticks so the same loop covers a closed dashboard and a restart.
	d := newDiscovery("/storage", nil)
	ticks := make(chan time.Time, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	d.read = func() ([]location, bool, error) {
		table := namespace
		switch calls.Add(1) {
		case 1:
			return []location{}, false, nil
		case 2:
			table += mountLine(3, 2, "8:1", "/", "/storage/First", "ext4")
		case 3:
			table += mountLine(4, 2, "8:1", "/", "/storage/Second", "xfs")
		case 4:
			table += mountLine(5, 2, "8:1", "/", "/storage/Second", "xfs")
		}
		return discoverMounts(strings.NewReader(table), "/storage", nil)
	}
	done := make(chan struct{})
	go func() { d.loop(ctx, ticks); close(done) }()
	for i, want := range []string{"", "First", "Second", "Second", ""} {
		ticks <- time.Now().Add(time.Duration(i) * discoveryInterval)
		end := time.Now().Add(2 * time.Second)
		for {
			view := d.snapshot(time.Now)
			if calls.Load() == int32(i+1) && !view.Checking {
				if view.Unavailable || want == "" && len(view.Items) != 0 || want != "" && (len(view.Items) != 1 || view.Items[0].Name != want) {
					t.Fatalf("tick %d returned stale evidence", i)
				}
				break
			}
			if time.Now().After(end) {
				t.Fatal("missing background discovery")
			}
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker survived shutdown")
	}
}

func TestS24DiscoveryTableLimits(t *testing.T) {
	for _, test := range []struct {
		count, pad int
		ok         bool
	}{
		{8190, 0, true}, {8191, 0, false}, {90, 50000, false},
	} {
		var buf strings.Builder
		buf.WriteString(namespace)
		for i := 0; i < test.count; i++ {
			s := mountLine(i+3, 2, "8:1", "/", "/storage/a", "ext4")
			buf.WriteString(strings.TrimSuffix(s, "\n") + strings.Repeat("x", test.pad) + "\n")
		}
		if _, _, err := discoverMounts(strings.NewReader(buf.String()), "/storage", nil); (err == nil) != test.ok {
			t.Fatal("table size boundary")
		}
	}
	// Stacking over the scope itself must never look like a confirmed removal.
	if _, _, err := discoverMounts(strings.NewReader(namespace+mountLine(3, 2, "8:2", "/", "/storage", "tmpfs")), "/storage", nil); err == nil {
		t.Fatal("shadowed discovery scope accepted")
	}
}

func FuzzDiscovery(f *testing.F) {
	f.Add(namespace + mountLine(3, 2, "8:1", "/", "/storage/disk", "xfs"))
	f.Add(namespace + "3 2 0:42 / /storage/a\\040b ro - nfs4 host:/path ro\n")
	f.Fuzz(func(t *testing.T, s string) {
		items, _, err := discoverMounts(strings.NewReader(s), "/storage", nil)
		if len(items) > 64 || err != nil && len(items) > 0 {
			t.Fatal("unbounded or partial snapshot")
		}
		for i, v := range items {
			if !safeMountName(v.Name) || !filepath.IsLocal(v.Name) || filepath.Clean(v.Name) != v.Name || i > 0 && items[i-1].Name >= v.Name {
				t.Fatal("invalid inventory")
			}
		}
	})
}

func TestA41DiscoveryIsolation(t *testing.T) {
	var requests atomic.Int32
	client := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { requests.Add(1); w.WriteHeader(http.StatusForbidden) }))
	defer client.Close()
	key := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(key, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	q := Provider{Kind: "qb", Username: "review", URL: client.URL, Volume: "pool", Prefix: "/data", SecretFile: key, BufferGB: 1}
	sab := q
	sab.Kind = "sab"
	for _, providers := range [][]Provider{{q}, {sab}, {q, sab}} {
		cfg := Config{Server: "Lab", Volumes: []Volume{testDrive()}, Providers: providers}
		a, err := NewWithDiscovery(cfg, privateDir(t), "", "dev", "/pool")
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		a.sessions.tokens["test"] = time.Now().Add(time.Hour)
		g := a.guard
		for _, l := range a.links {
			_, fp, err := l.secret()
			if err != nil {
				t.Fatal(err)
			}
			l.saved = fp
			g.mode[l.p.Kind] = "automatic"
			g.clients[l.p.Kind] = l
		}
		g.held["owned"] = providers[0].Kind
		g.waiting = []*submission{{Kind: providers[0].Kind, Body: []byte("staged")}}
		g.publish(nil, "")
		epoch, old := g.epoch.Load(), g.current.Load()
		// Run discovery in isolation. No ordinary client polls or telemetry.
		a.discovery.read = func() ([]location, bool, error) {
			table := namespace + mountLine(3, 1, "8:1", "/", "/pool/data", "ext4") + mountLine(4, 1, "8:1", "/", "/pool/alias", "ext4") + mountLine(5, 1, "8:2", "/", "/pool/new", "ext4")
			return discoverMounts(strings.NewReader(table), "/pool", cfg.Volumes)
		}
		go a.discovery.run(a.ctx)
		settingsCall(a, "/api/discovery/refresh", "{}", 202, t)
		deadline := time.Now().Add(2 * time.Second)
		for a.discovery.snapshot(time.Now).Checking && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		d := a.dashboard()
		if !reflect.DeepEqual(d.Discovery.Items, []location{{"new", "ext4", "8:2/5"}}) || len(d.Volumes) != 1 || d.Volumes[0].ID != "pool" || d.Scanning != "" || len(d.Scans) != 0 || len(d.Events) != 0 {
			t.Fatal("inventory affected configured drives")
		}
		a.drives.inspect = func(v Volume) (Reading, string, string) { return fixtureDisk(d.Discovery.Items[0]), "isolated", "" }
		a.drives.start()
		driveAction(t, a, "monitor", d.Management.Rows[0].ID)
		waitForDrive(t, func() bool { return a.dashboard().Volumes[1].Total != 0 })
		driveAction(t, a, "stop", a.dashboard().Volumes[1].ID)
		// Neither preference should invalidate control, touch a client or
		// change the safety state of the configured pool.
		target := a.targets[0]
		v := target.record(time.Now(), readGB(2), "")
		settingsCall(a, warningPath, preference(v, false), 200, t)
		muted := target.view(time.Now())
		if !muted.WarningsOff || muted.State != "Critical" || muted.Rules != v.Rules || a.scan(target) == nil {
			t.Fatal("muting bypassed protection")
		}
		settingsCall(a, warningPath, preference(muted, true), 200, t)
		if requests.Load() != 0 || g.epoch.Load() != epoch || g.current.Load() != old || g.held["owned"] != providers[0].Kind || len(g.waiting) != 1 || string(g.waiting[0].Body) != "staged" {
			t.Fatal("discovery triggered download activity")
		}
	}
}

// Simulate a result arriving just after clock capture. If the read is not
// serialized with publication, the new result appears to be in the future.
func TestS25DiscoveryPublication(t *testing.T) {
	d := newDiscovery("/storage", nil)
	at := time.Now()
	d.view.Checked = at
	view := d.snapshot(func() time.Time {
		if d.mu.TryLock() {
			d.view.Checked = at.Add(time.Millisecond)
			d.mu.Unlock()
		}
		return at
	})
	if view.Unavailable {
		t.Fatal("fresh result looked stale during publication")
	}
	if !d.snapshot(func() time.Time { return at.Add(-time.Millisecond) }).Unavailable {
		t.Fatal("backward clock accepted")
	}
}
