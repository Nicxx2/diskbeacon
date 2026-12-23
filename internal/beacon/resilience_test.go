package beacon

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// Simulate a slow check of the old mount finishing after a preflight
// request. The next actual check is blocked on the detached device.
func TestA26InFlightPreflight(t *testing.T) {
	x := newTarget(testDrive())
	v := x.record(time.Now(), fixtureReading(90), "")
	a := App{targets: []*target{x}, now: time.Now}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var calls atomic.Int32
	reading, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	go x.loop(ctx, func(Volume) (Reading, string) {
		if calls.Add(1) == 1 {
			close(reading)
			// Wait until refreshPool has queued a new observation.
			for len(x.wake) == 0 && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}
			return fixtureReading(90), ""
		}
		<-release
		return Reading{}, "Path missing"
	}, time.Now, time.Second, func(View) {})
	select {
	case <-reading:
	case <-ctx.Done():
		t.Fatal("worker never started")
	}
	limit, stop := context.WithTimeout(ctx, 350*time.Millisecond)
	defer stop()
	if a.refreshPool(limit, []controlSource{{Drive: v}}, v.Pool) {
		t.Fatal("accepted sample started before preflight")
	}
	if calls.Load() != 2 {
		t.Fatal("needed exactly one fresh check", calls.Load())
	}
}

func TestS13LateReader(t *testing.T) {
	x := newTarget(testDrive())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	now := time.Now()
	x.record(now, fixtureReading(90), "")
	seen := make(chan View, 1)
	// Simulate suspend while blocked in the kernel without waiting for a real timer.
	go x.loop(ctx, func(Volume) (Reading, string) {
		now = now.Add(time.Hour)
		return fixtureReading(100), ""
	}, func() time.Time { return now }, 4*time.Second, func(v View) { seen <- v })
	select {
	case v := <-seen:
		if v.State != "Unavailable" || v.Available != 90*GB || v.Good == v.Checked {
			t.Fatal("late sample replaced previous evidence", v.State, v.Available)
		}
	case <-time.After(time.Second):
		t.Fatal("no timeout published")
	}
}

func TestS14MissedRecovery(t *testing.T) {
	now := time.Now()
	for _, gap := range []time.Duration{11 * time.Second, -3 * time.Second} {
		x := newTarget(testDrive())
		x.record(now, fixtureReading(90), "")
		at := now.Add(gap)
		if x.view(at).State != "Stale" {
			t.Fatal("fixture not stale")
		}
		if v := x.record(at, fixtureReading(90), ""); v.State != "Recovering" {
			t.Errorf("first sample after %s cleared stale state immediately", gap)
		}
		if x.record(at.Add(time.Second), fixtureReading(90), "").State != "Recovering" || x.record(at.Add(2*time.Second), fixtureReading(90), "").State != "Normal" {
			t.Error("wrong dwell")
		}
	}
}

func TestF05InterruptedScan(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	r, why := Sample(v)
	if why != "" {
		t.Fatal(why)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if x := scanTree(ctx, v, r.Identity, 10); !x.Partial || x.At.IsZero() {
		t.Error("cancelled empty scan reported success")
	}
	if x := scanTree(context.Background(), v, "different", 10); !x.Partial || x.At.IsZero() {
		t.Error("failed open bypasses scan cooldown")
	}
}

func TestF06ScanBaseline(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	if err := os.Mkdir(filepath.Join(v.Path, "photos"), 0700); err != nil {
		t.Fatal(err)
	}
	dir := privateDir(t)
	cfg := Config{Server: "fixture", Volumes: []Volume{v}}
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	r := scanFixtureReading(t, v)
	prev := Scan{ID: v.ID, Identity: r.Identity, At: time.Now().Add(-time.Hour), Folders: []Folder{{Name: "photos/", Bytes: 234}}}
	e = a.state.save("scan/"+v.ID, prev)
	a.Close()
	if e != nil {
		t.Fatal(e)
	}
	a, e = New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	x := a.targets[0]
	x.record(time.Now(), r, "")
	scan := func() Scan {
		t.Helper()
		if err := a.scan(x); err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
			if id, scans := a.scans.snapshot(); id == "" {
				return scans[v.ID]
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("stalled scan")
		return Scan{}
	}
	link := filepath.Join(v.Path, "skip")
	if e = os.Symlink("photos", link); e != nil {
		t.Fatal(e)
	}
	if s := scan(); !s.Partial || !s.Compared.IsZero() {
		t.Fatal("partial result used as comparison")
	}
	if a.scan(x) == nil {
		t.Fatal("missing cooldown")
	}
	if e = os.Remove(link); e != nil {
		t.Fatal(e)
	}
	a.scans.mu.Lock()
	last := a.scans.results[v.ID]
	last.At = last.At.Add(-10 * time.Second)
	a.scans.results[v.ID] = last
	a.scans.mu.Unlock()
	if s := scan(); s.Partial || !s.Compared.Equal(prev.At) || len(s.Folders) != 1 || s.Folders[0].Previous == nil || *s.Folders[0].Previous != 234 {
		t.Fatal("interruption lost completed baseline", s.Compared)
	}
}

func BenchmarkMountInfo(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if propagatedChild("/synthetic/absent", 9999999) {
			b.Fatal("unexpected mount")
		}
	}
}

// A descriptor for an already open directory can keep enumerating it
// after another directory replaces it at the configured path.
type swapOnWalk struct {
	context.Context
	checks int
	swap   func()
}

func (c *swapOnWalk) Err() error {
	c.checks++
	if c.checks == 2 && c.swap != nil {
		c.swap()
		c.swap = nil
	}
	return c.Context.Err()
}

func TestF07RootReplacement(t *testing.T) {
	v := volume()
	v.Path = filepath.Join(t.TempDir(), "tree")
	if e := os.Mkdir(v.Path, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(v.Path, "file"), []byte{1}, 0600); e != nil {
		t.Fatal(e)
	}
	r, why := Sample(v)
	if why != "" {
		t.Fatal(why)
	}
	if e := os.WriteFile(filepath.Join(v.Path, "another"), []byte{2}, 0600); e != nil {
		t.Fatal(e)
	}
	// Request the swap on a per-entry context check, after opening
	// the old root. Never rely on scheduling the rename at a fixed time.
	moved := false
	ctx := &swapOnWalk{Context: context.Background()}
	ctx.swap = func() {
		if e := os.Rename(v.Path, v.Path+".old"); e != nil {
			t.Fatal(e)
		}
		if e := os.Mkdir(v.Path, 0700); e != nil {
			t.Fatal(e)
		}
		moved = true
	}
	got := scanTree(ctx, v, r.Identity, 100)
	if !moved || got.Entries == 0 || !got.Partial || got.Message != "Storage changed or unavailable" {
		t.Fatal("scan accepted an obsolete directory", got)
	}
}

func TestR05Retention(t *testing.T) {
	dir := privateDir(t)
	cfg := Config{Server: "fixture", Volumes: []Volume{volume()}}
	a, err := New(cfg, dir, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	now := time.Now().UTC()
	a.now = func() time.Time { return now }
	o := newTarget(volume())
	a.state.observe(o.record(now, readGB(70), ""))
	now = now.Add(8 * 24 * time.Hour)
	if len(a.dashboard().History["test"]) != 0 {
		t.Error("expired point still sent on idle dashboard")
	}
	now = now.Add(-9 * 24 * time.Hour)
	if len(a.dashboard().History["test"]) != 0 {
		t.Error("future point after a clock correction")
	}
	a.state.observe(o.record(now, readGB(55), ""))
	points := a.dashboard().History["test"]
	if len(points) != 1 || !points[0].Time.Equal(now) || points[0].Available != 55*GB {
		t.Fatal("clock rollback froze capacity history")
	}
}

func busyQueues(n int) (*controller, []controlSource) {
	now := time.Now()
	sources := []controlSource{splitSource(now, "qb", 80, 80), splitSource(now, "sab", 80, 80)}
	g := &controller{}
	for i := range sources {
		s := &sources[i]
		for j := range n {
			id := strconv.Itoa(j)
			s.Queue.Jobs = append(s.Queue.Jobs, remoteJob{ID: id, Name: id, Active: true, Eligible: true, TempBytes: 1 << 20, FinalBytes: 2 << 20, Bytes: 3 << 20, Priority: j})
		}
		for j := range 16 {
			g.waiting = append(g.waiting, queued(s.Kind, "waiting-"+strconv.Itoa(j), 2<<20))
		}
	}
	return g, sources
}

// The same two clients share both pools. Rotate through stable fits,
// processing, outage, recovery and pressure without issuing any commands.
func TestR07QueueChurn(t *testing.T) {
	g, src := busyQueues(64)
	now := time.Now()
	for cycle := range 240 {
		phase := cycle % 6
		now = now.Add(5 * time.Second)
		for i := range src {
			s := &src[i]
			s.Drive.Good, s.Temp.Good = now, now
			s.Temp.State = "Normal"
			s.Queue.Processing = s.Kind == "sab" && phase == 2
			switch phase {
			case 3:
				s.Temp.State = "Unavailable"
			case 4:
				s.Temp.State = "Recovering"
			case 5:
				s.Temp.State = "Critical"
			}
		}
		rows := g.decide(src, now)
		g.publish(rows, "")
		if len(rows) != 160 || len(g.current.Load().Rows) != 160 || len(g.held) != 0 || len(g.deferred) != 0 {
			t.Fatal("unbounded or missing state", cycle)
		}
		expected := map[int]string{1: "Submit", 5: "Pause"}[phase]
		first, op := chooseAction(rows, "")
		if op != expected || op == "Submit" && first.Token != g.waiting[0].Token {
			t.Fatal(cycle, op)
		}
		if phase < 2 && len(g.stable) != 32 || phase >= 2 && len(g.stable) != 0 {
			t.Fatal("wrong number of recovery timers", cycle)
		}
		for _, r := range rows {
			if len(r.Parts) != 2 || (r.Waiting && phase != 1 && r.Decision != "Waiting") || (!r.Waiting && phase == 5 && r.Decision != "Hold") {
				t.Fatal("wrong action under load", cycle)
			}
		}
	}
}

func BenchmarkBusyPlan(b *testing.B) {
	g, src := busyQueues(1000)
	now := time.Now()
	b.ReportAllocs()
	for b.Loop() {
		now = now.Add(5 * time.Second)
		for i := range src {
			src[i].Drive.Good, src[i].Temp.Good = now, now
		}
		rows := g.decide(src, now)
		g.publish(rows, "")
		if len(rows) != 2032 {
			b.Fatal("incomplete plan")
		}
	}
}

// A completed check between starting a dashboard request and collecting
// its volume must not look like a clock rollback.
func TestS15ConcurrentDashboard(t *testing.T) {
	a, err := New(Config{Server: "fixture", Volumes: []Volume{volume()}}, privateDir(t), "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	x := a.targets[0]
	now := time.Now()
	x.record(now, readGB(75), "")
	captured := make(chan struct{})
	var first atomic.Bool
	a.now = func() time.Time {
		if !first.Swap(true) {
			close(captured)
			return now
		}
		return now.Add(time.Millisecond * 2)
	}
	a.state.mu.Lock()
	result := make(chan dashboard, 1)
	go func() { result <- a.dashboard() }()
	select {
	case <-captured:
	case <-time.After(time.Second):
		a.state.mu.Unlock()
		t.Fatal("no dashboard timestamp")
	}
	x.record(now.Add(time.Millisecond), readGB(76), "")
	a.state.mu.Unlock()
	select {
	case d := <-result:
		v := d.Volumes[0]
		if v.State != "Normal" || v.Available != 76*GB || v.Age != 0 {
			t.Fatal("fresh reading presented as a rollback", v.State, v.Age)
		}
	case <-time.After(time.Second):
		t.Fatal("dashboard stalled")
	}
}

// A preallocated empty plan must keep the same cancellation controls
// as an absent plan when no client can currently verify the descriptor.
func TestA27EmptyPlan(t *testing.T) {
	f := queued("qb", "waiting", GB)
	g := controller{waiting: []*submission{f}}
	rows := g.decide(nil, time.Now())
	g.publish(rows, "")
	shown := g.current.Load().Rows
	if len(shown) != 1 || !shown[0].Waiting || shown[0].Token != f.Token || shown[0].Decision != "Waiting" || shown[0].file != nil {
		t.Fatal("waiting item lost with an empty plan")
	}
}
