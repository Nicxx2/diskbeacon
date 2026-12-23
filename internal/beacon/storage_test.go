package beacon

import (
	"context"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func volume() Volume { return Volume{ID: "test", Name: "Test disk", Path: "/example"} }
func readGB(free uint64) Reading {
	return Reading{Capacity: Capacity{Available: free * GB, Total: 100 * GB}, Identity: "original", Pool: "test"}
}
func TestS01Config(t *testing.T) {
	v := volume()
	c := Config{Server: "Test"}
	if c.Validate() != nil {
		t.Fatal("empty installation")
	}
	c.Volumes = []Volume{v, v}
	if c.Validate() == nil {
		t.Fatal("duplicate ID")
	}
	for _, p := range []string{"", "relative", "/a/../b", "/", "/x/"} {
		v.Path = p
		c.Volumes = []Volume{v}
		if c.Validate() == nil {
			t.Fatal(p)
		}
	}
	for _, r := range []Rules{{"%", 1, 1, 1, 30, 30}, {"%", 1, 3, 101, 30, 30}, {"GB", 1, 2, 4, 0, 30}, {"GB", 1, 2, 4, 30, 1}, {"GB", 1, 2, ^uint64(0), 30, 30}} {
		if r.Validate(0) == nil {
			t.Fatal(r)
		}
	}
}
func TestS02Capacity(t *testing.T) {
	s := unix.Statfs_t{Blocks: 100, Bfree: 20, Bavail: 14, Frsize: 4096, Files: 100, Ffree: 0}
	c, msg := capacity(s)
	if msg != "" || c.Used != 80*4096 || c.Reserved != 6*4096 || c.Available != 14*4096 {
		t.Fatal(c, msg)
	}
	s.Blocks = ^uint64(0)
	if _, msg = capacity(s); msg == "" {
		t.Fatal("overflow")
	}
	if _, msg = capacity(unix.Statfs_t{}); msg == "" {
		t.Fatal("zero total")
	}
	if percentCmp(^uint64(0)-1, ^uint64(0), 100) >= 0 {
		t.Fatal("large percentage rounded")
	}
}
func TestS03Boundaries(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		free uint64
		want string
	}{{0, "Critical"}, {5 * GB, "Critical"}, {5*GB + 1, "Warning"}, {10 * GB, "Warning"}, {10*GB + 1, "Normal"}} {
		r := readGB(0)
		r.Available = tc.free
		if got := newTarget(volume()).record(now, r, ""); got.State != tc.want {
			t.Fatal(got)
		}
	}
	r := readGB(90)
	r.Inodes = 100
	if got := newTarget(volume()).record(now, r, ""); got.State != "Critical" {
		t.Fatal(got)
	}
}
func TestS04Blocked(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	block, done := make(chan struct{}), make(chan struct{})
	defer close(block)
	calls := make(chan int, 5)
	seen := make(chan View, 3)
	a, b := newTarget(volume()), newTarget(volume())
	go func() {
		defer close(done)
		a.loop(ctx, func(v Volume) (Reading, string) { calls <- 1; <-block; return readGB(80), "" }, time.Now, 10*time.Millisecond, func(v View) { seen <- v })
	}()
	go b.loop(ctx, func(v Volume) (Reading, string) { return readGB(80), "" }, time.Now, time.Second, func(v View) { seen <- v })
	states := map[string]bool{}
	for range 2 {
		select {
		case v := <-seen:
			states[v.State] = true
		case <-time.After(time.Second):
			t.Fatal("other target starved")
		}
	}
	if !states["Normal"] || !states["Unavailable"] || len(calls) != 1 {
		t.Fatal(states)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("blocked shutdown")
	}
	if b.view(time.Now().Add(time.Hour)).State != "Stale" {
		t.Fatal("stale")
	}
}
func TestS06Identity(t *testing.T) {
	dir := t.TempDir()
	v := volume()
	v.Path = filepath.Join(dir, "disk")
	if _, e := Sample(v); e != "Path missing" {
		t.Fatal(e)
	}
	if err := os.Mkdir(v.Path, 0700); err != nil {
		t.Fatal(err)
	}
	a, e := Sample(v)
	if e != "" || a.Total == 0 {
		t.Fatal(e)
	}
	v.RequireMount = true
	if _, e = Sample(v); e == "" {
		t.Fatal("fallback path")
	}
	v.RequireMount = false
	v.Marker = "marker"
	if _, e = Sample(v); e == "" {
		t.Fatal("missing marker")
	}
	if err := os.Symlink(dir, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	v.Path = filepath.Join(dir, "link")
	v.Marker = ""
	if _, e = Sample(v); e != "Symlink refused" {
		t.Fatal(e)
	}
	x := newTarget(v)
	now := time.Now()
	x.record(now, a, "")
	b := a
	b.Identity = "other"
	got := x.record(now.Add(time.Second), b, "")
	if got.State != "Unavailable" || got.Good != now {
		t.Fatal(got)
	}
}
func TestS07Dwell(t *testing.T) {
	now := time.Now()
	x := newTarget(volume())
	x.rules.Dwell = 60
	for i, s := range []struct {
		n              uint64
		problem, state string
	}{{4, "", "Critical"}, {12, "", "Recovering"}, {15, "", "Recovering"}, {0, "missing", "Unavailable"}, {12, "", "Recovering"}, {12, "", "Recovering"}, {12, "", "Normal"}} {
		if got := x.record(now.Add(time.Duration(i)*30*time.Second), readGB(s.n), s.problem); got.State != s.state {
			t.Fatal(i, got)
		}
	}
}
