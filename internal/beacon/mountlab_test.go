//go:build mountlab

package beacon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestS10DetachedBind(t *testing.T) {
	ns, err := os.Readlink("/proc/self/ns/mnt")
	orig := os.Getenv("ORIGINAL_NAMESPACE")
	if err != nil || orig == "" || ns == orig || os.Getenv("DISKBEACON_CONTAINER") != "1" {
		t.Fatal("run with scripts/mounts.py")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	dir := t.TempDir()
	host, slave, pinned := filepath.Join(dir, "host"), filepath.Join(dir, "reader"), filepath.Join(dir, "pinned")
	for _, p := range []string{host, slave, pinned} {
		check(os.Mkdir(p, 0700))
	}
	// A dedicated parent and a removable child. Only these temporary paths
	// are touched, with no propagation out of the private namespace.
	check(unix.Mount("tmpfs", host, "tmpfs", 0, "size=8m"))
	defer unix.Unmount(host, unix.MNT_DETACH)
	child := filepath.Join(host, "disk")
	check(os.Mkdir(child, 0700))
	check(unix.Mount("", host, "", unix.MS_SHARED, ""))
	check(unix.Mount(host, slave, "", unix.MS_BIND|unix.MS_REC, ""))
	defer unix.Unmount(slave, unix.MNT_DETACH)
	check(unix.Mount("", slave, "", unix.MS_SLAVE|unix.MS_REC, ""))
	check(unix.Mount("tmpfs", child, "tmpfs", 0, "size=8m,nr_inodes=64"))
	check(os.WriteFile(filepath.Join(child, "proof"), nil, 0600))
	t.Run("F23NestedRoots", testNestedRoots)
	t.Run("S46SystemFile", func(t *testing.T) {
		file := filepath.Join(dir, "os-release")
		check(os.WriteFile(file, nil, 0600))
		check(unix.Mount(filepath.Join(child, "proof"), file, "", unix.MS_BIND, ""))
		defer unix.Unmount(file, unix.MNT_DETACH)
		table, err := readTable("/proc/self/mountinfo")
		check(err)
		row := table[file]
		e := hostEntry{hostItem: hostItem{"System drive", row.kind, randomID(), false}, path: file, device: row.device, mount: row.id}
		probe := func(entry hostEntry, allowed bool) {
			t.Helper()
			out, err := probeAt("guest", entry, dir+"/")
			if (err == nil) != allowed || allowed && (out.Sample == nil || out.Sample.Total != 8<<20) {
				t.Fatalf("system read allowed=%v: %v, %v", allowed, err, out.Sample)
			}
		}
		probe(e, false)
		check(unix.Mount("", file, "", unix.MS_REMOUNT|unix.MS_BIND|unix.MS_RDONLY, ""))
		probe(e, true)
		changed := e
		changed.mount = "0"
		probe(changed, false)
		changed = e
		changed.device = "0:0"
		probe(changed, false)
		changed = e
		changed.path = file + ".link"
		check(os.Symlink(file, changed.path))
		probe(changed, false)
	})
	check(unix.Mount(child, pinned, "", unix.MS_BIND, ""))
	defer unix.Unmount(pinned, unix.MNT_DETACH)
	check(unix.Mount("", pinned, "", unix.MS_PRIVATE, ""))
	v := Volume{ID: "test", Name: "fixture", Path: filepath.Join(slave, "disk"), Marker: "proof", RequireMount: true}
	x := newTarget(v)
	sample := func(x *target) (View, bool) {
		t.Helper()
		r, e := Sample(x.v)
		now := time.Now()
		view := x.record(now, r, e)
		pool := protectedPool{ready: true, free: ^uint64(0)}
		makePool(&pool, view, 0, now)
		return view, pool.ready && !pool.unknown
	}
	// Exercise the real metadata reader and filtering, then replay
	// only this fixture as an eligible type to test its changing topology.
	// No real disk, filesystem driver or simulated capacity is involved.
	fixture := func() ([]location, bool, error) {
		buf, err := os.ReadFile("/proc/self/mountinfo")
		if err != nil {
			return nil, false, err
		}
		lines := strings.Split(string(buf), "\n")
		for i, s := range lines {
			if strings.Contains(s, " "+filepath.Join(slave, "disk")+" ") {
				lines[i] = strings.Replace(s, " - tmpfs ", " - ext4 ", 1)
			}
		}
		return discoverMounts(strings.NewReader(strings.Join(lines, "\n")), slave, nil)
	}
	checkDiscovery := func(present bool) {
		t.Helper()
		items, limited, err := newDiscovery(slave, nil).read()
		if err != nil || limited || len(items) != 0 {
			t.Fatal("temporary mounts escaped discovery filtering")
		}
		items, limited, err = fixture()
		if err != nil || limited || present != (len(items) == 1) || present && items[0].Name != "disk" || !present && len(items) != 0 {
			t.Fatal("discovery topology mismatch")
		}
	}
	checkDiscovery(true)
	settings := privateDir(t)
	openManager := func() *App {
		a, err := NewWithDiscovery(Config{Server: "Lab"}, settings, "", "dev", slave)
		check(err)
		a.sessions.tokens["test"] = time.Now().Add(time.Hour)
		a.discovery.read = fixture
		a.Start()
		waitForDrive(t, func() bool { return !a.discovery.snapshot(time.Now).Checking })
		return a
	}
	a := openManager()
	alias := filepath.Join(slave, "alias")
	check(os.Symlink(v.Path, alias))
	if _, _, why := a.drives.probe(Volume{Path: alias, RequireMount: true}); why == "" {
		t.Fatal("symlink accepted")
	}
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	id := a.dashboard().Volumes[0].ID
	driveAction(t, a, "stop", id)
	a.Close()
	b := openManager()
	defer b.Close()
	driveAction(t, b, "resume", id)
	waitForDrive(t, func() bool { return b.dashboard().Volumes[0].Total != 0 })
	driveAction(t, b, "stop", id)
	before, ok := sample(x)
	if !ok {
		t.Fatal("propagated child not usable", before.State, before.Reason)
	}
	t.Run("S12CapacityExhaustion", func(t *testing.T) { exerciseExhaustion(t, child, v) })
	t.Run("R06Retention", exerciseRetention)
	t.Run("R08AnnualRetention", exerciseAnnualRetention)
	t.Run("R09RepeatedRecovery", exerciseRepeatedRecovery)
	check(unix.Unmount(child, unix.MNT_DETACH))
	checkDiscovery(false)
	settingsCall(b, drivesURL, driveBody(b.dashboard(), "resume", id), 409, t)
	after, ok := sample(x)
	if ok || after.State != "Unavailable" || !after.Good.Equal(before.Good) {
		t.Fatal("parent fallback after real unmount")
	}
	v.Path = pinned
	stale, ok := sample(newTarget(v))
	if stale.Total == 0 {
		t.Fatal("fixture did not reproduce a pinned reading")
	}
	if ok {
		t.Error("private direct bind can still approve jobs after host unmount")
	}
	check(unix.Mount("tmpfs", child, "tmpfs", 0, "size=8m,nr_inodes=64"))
	check(os.WriteFile(filepath.Join(child, "proof"), nil, 0600))
	v.Path = filepath.Join(slave, "disk")
	checkDiscovery(true)
	t.Log("S22 private mount discovery, removal and replacement passed")
	b.discovery.mu.Lock()
	b.discovery.started = time.Time{}
	b.discovery.mu.Unlock()
	settingsCall(b, "/api/discovery/refresh", "{}", 202, t)
	waitForDrive(t, func() bool { return !b.discovery.snapshot(time.Now).Checking })
	settingsCall(b, drivesURL, driveBody(b.dashboard(), "resume", id), 409, t)
	driveAction(t, b, "new", id)
	waitForDrive(t, func() bool { return b.dashboard().Volumes[0].Total != 0 })
	if b.dashboard().Volumes[0].ID == id {
		t.Fatal("same path replacement retained identity")
	}
	t.Log("S32 private mount selection, restart and replacement passed")
	if changed, ok := sample(x); ok || changed.State != "Unavailable" {
		t.Fatal("replacement approved")
	}
	t.Log("verified live propagation, detached bind and replacement with same marker name")
}

// Exercise ENOSPC separately for blocks and inodes on an 8 MiB RAM
// filesystem, never the outer filesystem. The sampling side is a slave bind.
func exerciseExhaustion(t *testing.T, child string, v Volume) {
	var fs unix.Statfs_t
	if unix.Statfs(child, &fs) != nil || fs.Type != unix.TMPFS_MAGIC || fs.Blocks*uint64(fs.Bsize) != 8<<20 || fs.Files != 64 {
		t.Fatal("refusing to exercise an unbounded or unexpected mount")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	rules := Defaults()
	rules.Dwell = 2
	v.Rules = &rules
	now := time.Now()
	x := newTarget(v)
	sample := func() View {
		r, problem := Sample(v)
		if problem != "" || r.Pinned || r.Total != 8<<20 || r.Inodes != 64 {
			t.Fatal("invalid fixture", problem)
		}
		return x.record(now, r, "")
	}
	if sample().State != "Normal" {
		t.Fatal("expected healthy fixture")
	}
	for _, inodes := range []bool{false, true} {
		var created []string
		if inodes {
			// Limit the attempt count even if the kernel reports unexpected capacity.
			for i := 0; i <= 64; i++ {
				f, err := os.CreateTemp(child, "inode-")
				if errors.Is(err, unix.ENOSPC) {
					break
				}
				check(err)
				created = append(created, f.Name())
				check(f.Close())
			}
		} else {
			f, err := os.CreateTemp(child, "allocation-")
			check(err)
			created = append(created, f.Name())
			check(unix.Fallocate(int(f.Fd()), 0, 0, 8<<20))
			if _, err = f.WriteAt([]byte{1}, 8<<20); !errors.Is(err, unix.ENOSPC) {
				t.Fatal("expected byte exhaustion", err)
			}
			check(f.Close())
		}
		full := sample()
		if full.State != "Critical" || (full.FreeInodes == 0) != inodes || (full.Available == 0) == inodes {
			t.Fatal("missed exhaustion", full.State, full.Available, full.FreeInodes)
		}
		g := controller{}
		sources := []controlSource{}
		for _, kind := range []string{"qb", "sab"} {
			s := controlSource{Client: kind, Kind: kind, Mode: "automatic", Drive: full}
			s.Queue.Jobs = []remoteJob{{ID: kind, Active: true, Eligible: true, Bytes: 1 << 20}}
			sources = append(sources, s)
			g.waiting = append(g.waiting, queued(kind, kind, 1<<20))
		}
		rows := g.decide(sources, now)
		if len(rows) != 4 || rows[0].Decision != "Hold" || rows[1].Decision != "Hold" || rows[2].Decision != "Waiting" || rows[3].Decision != "Waiting" || len(g.stable) != 0 {
			t.Fatal("unsafe exhaustion plan", rows)
		}
		for _, name := range created {
			check(os.Remove(name))
		}
		if sample().State != "Recovering" {
			t.Fatal("bypassed recovery")
		}
		now = now.Add(3 * time.Second)
		if sample().State != "Normal" {
			t.Fatal("failed to recover")
		}
		t.Log(full.Reason, "blocked both queues, then recovered")
	}
}

// Ten days on a simulated five-second clock, with a critical incident
// and lost drive each hour. Keep the write-heavy fixture on its own
// bounded RAM filesystem, completely separate from monitored trees.
func exerciseRetention(t *testing.T) {
	dir := privateStateDisk(t)
	now := time.Unix(1700000000, 0).UTC()
	const samples = 10 * 24 * 720
	alerts := 0
	for day := range 11 {
		s, e := openState(dir)
		if e != nil {
			t.Fatal(e)
		}
		func() {
			defer s.Close()
			x := newTarget(testDrive())
			if err := s.load(x); err != nil {
				t.Fatal(err)
			}
			if day < 10 {
				for i := range 24 * 720 {
					r, why := fixtureReading(70+uint64(i/180%2)), ""
					switch i % 720 {
					case 3:
						r = fixtureReading(1)
					case 4:
						r, why = Reading{}, "Path missing"
					}
					if s.observe(x.record(now, r, why)) != nil {
						alerts++
					}
					now = now.Add(5 * time.Second)
				}
			}
			bad, recent, series := s.snapshot()
			days := min(10, day+1)
			h := series["pool"]
			if bad || len(h) != min(days*96, 672) || len(recent) != min(days*96, 200) || recent[0].State != "Normal" {
				t.Fatal("retention mismatch", day, bad, len(h), len(recent))
			}
			if h[0].Time.Before(now.Add(-7*24*time.Hour)) || !h[len(h)-1].Time.Equal(now.Add(-15*time.Minute)) {
				t.Fatal("wrong history window")
			}
			for i := 1; i < len(h); i++ {
				if h[i].Time.Sub(h[i-1].Time) != 15*time.Minute {
					t.Fatal("history gap")
				}
			}
			var count int
			if s.db.QueryRow("SELECT count(*) FROM events").Scan(&count) != nil || count != len(recent) {
				t.Fatal("SQLite incident count", count)
			}
			var status string
			if s.db.QueryRow("PRAGMA integrity_check").Scan(&status) != nil || status != "ok" {
				t.Fatal("damaged state")
			}
		}()
	}
	file, err := os.Stat(filepath.Join(dir, "diskbeacon.db"))
	if err != nil || file.Size() > 1<<20 || alerts != 10*24*3 {
		t.Fatal("unexpected state growth or alerts", err, alerts)
	}
	t.Log(samples, "samples", alerts, "alerts, 672 points and 200 incidents after restart, bytes", file.Size())
}

func privateStateDisk(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := unix.Mount("tmpfs", dir, "tmpfs", 0, "size=8m,nr_inodes=64,mode=0700"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := unix.Unmount(dir, unix.MNT_DETACH); e != nil {
			t.Error(e)
		}
	})
	var fs unix.Statfs_t
	if unix.Statfs(dir, &fs) != nil || fs.Type != unix.TMPFS_MAGIC || fs.Blocks*uint64(fs.Bsize) != 8<<20 {
		t.Fatal("unexpected state filesystem")
	}
	return dir
}

// R08 replays a year of hourly changes. Only the timestamps advance.
func exerciseAnnualRetention(t *testing.T) {
	dir := privateStateDisk(t)
	cfg := Config{Server: "fixture", Volumes: []Volume{volume()}}
	a, err := New(cfg, dir, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if a != nil {
			a.Close()
		}
	}()
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	var peak int64
	reopens := 0
	for h := range 365 * 24 {
		at := start.Add(time.Duration(h) * time.Hour)
		v := View{ID: "test", State: "Normal", Good: at, Checked: at, Capacity: Capacity{Available: uint64(45+h%7) * GB, Total: 100 * GB}}
		if h%24 == 0 {
			v.State = "Critical"
			v.Available = GB
		}
		a.state.observe(v)
		if (h+1)%(30*24) != 0 && h != 365*24-1 {
			continue
		}
		a.Close()
		a, err = New(cfg, dir, "", "test")
		if err != nil {
			t.Fatal(err)
		}
		reopens++
		bad, events, hist := a.state.snapshot()
		points := hist["test"]
		if bad || len(points) != 168 || len(events) != min(200, 2*((h+1)/24)) || !points[0].Time.Equal(at.Add(-167*time.Hour)) || !points[167].Time.Equal(at) || len(a.guard.mode) != 0 {
			t.Fatal("wrong state after reopen", h, bad, len(events), len(points))
		}
		info, err := os.Stat(filepath.Join(dir, "diskbeacon.db"))
		if err != nil {
			t.Fatal(err)
		}
		peak = max(peak, info.Size())
	}
	var result string
	if reopens != 13 || peak > 1<<20 || a.state.db.QueryRow("PRAGMA integrity_check").Scan(&result) != nil || result != "ok" {
		t.Fatal("annual retention failed", reopens, peak, result)
	}
	t.Log("8,760 observations, 13 reopens, 200 incidents, 168 hourly points, peak sampled bytes", peak)
}

// R09. Three calendar years including leap day. Reopen during pressure
// each month, then repeat the critical sample before recording recovery.
func exerciseRepeatedRecovery(t *testing.T) {
	dir := privateStateDisk(t)
	cfg := Config{Server: "fixture", Volumes: []Volume{volume()}}
	a, err := New(cfg, dir, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if a != nil {
			a.Close()
		}
	}()
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	days, opens := 0, 0
	for at := start; at.Before(start.AddDate(3, 0, 0)); at = at.AddDate(0, 0, 1) {
		days++
		view := View{ID: "test", State: "Critical", Good: at, Checked: at, Capacity: Capacity{Available: GB, Total: 100 * GB}}
		if a.state.observe(view) == nil {
			t.Fatal("missing pressure alert", days)
		}
		if at.Day() == 1 {
			a.Close()
			a, err = New(cfg, dir, "", "test")
			if err != nil {
				t.Fatal(err)
			}
			opens++
			if len(a.guard.mode) != 0 {
				t.Fatal("restart rearmed protection")
			}
		}
		if a.state.observe(view) != nil {
			t.Fatal("duplicate pressure alert", days)
		}
		view.State, view.Available = "Normal", 60*GB
		view.Good = at.Add(12 * time.Hour)
		view.Checked = view.Good
		if a.state.observe(view) == nil || a.state.observe(view) != nil {
			t.Fatal("recovery deduplication", days)
		}
		bad, events, hist := a.state.snapshot()
		if bad || len(events) != min(200, 2*days) || len(hist["test"]) != min(14, 2*days) {
			t.Fatal("incorrect retention", days)
		}
	}
	file, err := os.Stat(filepath.Join(dir, "diskbeacon.db"))
	var result string
	if err != nil || file.Size() > 1<<20 || days != 1096 || opens != 36 ||
		a.state.db.QueryRow("PRAGMA integrity_check").Scan(&result) != nil || result != "ok" {
		t.Fatal("long recovery", days, opens, err, result)
	}
	t.Log(days, "days,", opens, "reopens, 2,192 deduplicated alerts, SQLite bytes", file.Size())
}

// Exercise the actual descriptor chain on a read-only bind. The writable
// alias is confined to this private test and simulates a host path swap.
func testNestedRoots(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	src, view := t.TempDir(), t.TempDir()
	check(unix.Mount("tmpfs", src, "tmpfs", 0, "size=4m"))
	defer unix.Unmount(src, unix.MNT_DETACH)
	for _, name := range []string{"One/A", "One/B", "Two/A", "One/Hidden"} {
		check(os.MkdirAll(filepath.Join(src, name), 0700))
	}
	check(os.WriteFile(src+"/One/A/sample", make([]byte, 4096), 0600))
	check(os.Link(src+"/One/A/sample", src+"/Two/A/alias"))
	check(os.WriteFile(src+"/One/B/second", make([]byte, 8192), 0600))
	check(os.WriteFile(src+"/One/Hidden/outside", make([]byte, 16384), 0600))
	for i := range 300 {
		check(os.WriteFile(fmt.Sprintf("%s/One/A/%d", src, i), nil, 0600))
	}
	check(unix.Mount(src, view, "", unix.MS_BIND, ""))
	defer unix.Unmount(view, unix.MNT_DETACH)
	check(unix.Mount("", view, "", unix.MS_REMOUNT|unix.MS_BIND|unix.MS_RDONLY, ""))
	fd, err := unix.Open(view, unix.O_PATH|unix.O_DIRECTORY, 0)
	check(err)
	defer unix.Close(fd)
	var fs unix.Statfs_t
	check(unix.Fstatfs(fd, &fs))
	table, err := readTable("/proc/self/mountinfo")
	check(err)
	e := hostEntry{mount: table[view].id, device: table[view].device}
	t.Run("S80ShareBinds", func(t *testing.T) {
		req := folderRequest{System: randomID(), List: true, Review: true}
		verify := func(areas ...systemArea) bool {
			return verifiedShareBinds(areas, req, fd, e, fs)
		}
		good := systemArea{Path: view, Mount: e.mount}
		link := t.TempDir() + "/link"
		if err := os.Symlink(view, link); err != nil {
			t.Fatal(err)
		}
		if !verify(good) || verify() || verify(good, systemArea{Path: src, Mount: table[src].id}) ||
			verify(systemArea{Path: link, Mount: e.mount}) {
			t.Fatal("require a nonempty set of read-only binds without links")
		}
		// Even a read-only alias of the same directory has a different mount ID.
		alias := t.TempDir()
		if err := unix.Mount(view, alias, "", unix.MS_BIND, ""); err != nil {
			t.Fatal(err)
		}
		defer unix.Unmount(alias, unix.MNT_DETACH)
		fresh, err := readTable("/proc/self/mountinfo")
		if err != nil || verify(systemArea{Path: alias, Mount: e.mount}) ||
			!verify(good, systemArea{Path: alias, Mount: fresh[alias].id}) {
			t.Fatal("verify every current mount ID", err)
		}
	})
	r := &hostReader{}
	q := folderRequest{Token: randomID(), Instance: randomID(), Boundary: randomID()}
	current := func() bool { return true }
	list := func(parent string) map[string]string {
		t.Helper()
		sub := q
		sub.List, sub.Parent = true, parent
		out, ok := r.scope(t.Context(), sub, e, fd, fs, current)
		if !ok || out.Partial {
			t.Fatal("folder level")
		}
		ids := map[string]string{}
		for _, o := range out.Options {
			ids[o.Name] = o.ID
		}
		return ids
	}
	top := list("")
	one, two := list(top["One"]), list(top["Two"])
	q.Pick = []string{one["B"], two["A"], one["A"]}
	seen := 0
	ctx := withProgress(t.Context(), func(count int) bool { seen = count; return true })
	out, ok := r.scope(ctx, q, e, fd, fs, current)
	if !ok || out.Partial || len(out.Folders) != 3 || len(out.Files) != 2 || out.Entries != 303 || seen != 256 {
		t.Fatal("nested branches, link accounting or progress")
	}
	for _, f := range out.Files {
		if strings.Contains(f.Name, "outside") {
			t.Fatal("sibling included")
		}
	}
	// Swap an ancestor while a walk owns its descriptors. The result must
	// disappear even if the old open descriptors are still readable.
	ctx = withProgress(t.Context(), func(int) bool {
		check(os.Rename(src+"/One", src+"/Old"))
		check(os.Symlink("Old", src+"/One"))
		return true
	})
	if s, ok := r.scope(ctx, q, e, fd, fs, current); ok || len(s.Files)+len(s.Folders) != 0 {
		t.Fatal("swapped ancestor returned old names")
	}
	if _, ok := r.scope(t.Context(), q, e, fd, fs, current); ok {
		t.Fatal("stale choice accepted")
	}
}
