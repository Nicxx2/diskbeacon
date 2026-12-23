package beacon

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Exercise the real directory and mount identity without making scan admission
// depend on how much space or how many inodes the test runner has left.
func scanFixtureReading(t *testing.T, v Volume) Reading {
	t.Helper()
	r, why := Sample(v)
	if why != "" {
		t.Fatal(why)
	}
	r.Capacity = Capacity{Total: 100 * GB, Available: 90 * GB, Used: 10 * GB, Inodes: 100, FreeInodes: 90}
	return r
}

func TestF09CriticalScanAdmission(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	a, err := New(Config{Server: "fixture", Volumes: []Volume{v}}, privateDir(t), "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	x := a.targets[0]
	for _, tc := range []struct {
		free, inodes uint64
	}{{5, 90}, {90, 2}, {0, 0}} {
		r := scanFixtureReading(t, v)
		r.Available, r.FreeInodes = tc.free*GB, tc.inodes
		r.Used = r.Total - r.Available
		if x.record(a.now(), r, "").State != "Critical" || a.scan(x) == nil {
			t.Fatalf("scan gate missed %d GB, %d inodes", tc.free, tc.inodes)
		}
		if active, results := a.scans.snapshot(); active != "" || len(results) != 0 {
			t.Fatal("critical reading started a scan or changed the baseline")
		}
	}
}

func TestF01F02F03(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	dir := filepath.Join(v.Path, "folder")
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.Mkdir(dir, 0700))
	f := filepath.Join(dir, "one")
	must(os.WriteFile(f, make([]byte, 8192), 0600))
	must(os.Link(f, filepath.Join(dir, "two")))
	must(os.Truncate(f, 1<<30))
	r, e := Sample(v)
	if e != "" {
		t.Fatal(e)
	}
	run := func() Scan { return scanTree(context.Background(), v, r.Identity, 100) }
	a := run()
	if a.Partial || a.Entries != 3 || len(a.Folders) != 1 || a.Folders[0].Bytes == 0 || a.Folders[0].Bytes > 65536 {
		t.Fatal(a)
	}
	must(os.Symlink(t.TempDir(), filepath.Join(dir, "escape")))
	b := run()
	if !b.Partial || b.Skipped != 1 || b.Folders[0].Bytes != a.Folders[0].Bytes {
		t.Fatal(b)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := scanTree(ctx, v, r.Identity, 100); !got.Partial || got.Entries > 0 {
		t.Fatal(got)
	}
	if got := scanTree(context.Background(), v, r.Identity, 1); !got.Partial || got.Entries != 1 {
		t.Fatal(got)
	}
}
func TestF04Comparable(t *testing.T) {
	p := Scan{At: time.Now(), Folders: []Folder{{Name: "photos", Bytes: 100}}}
	s := Scan{At: p.At.Add(time.Minute), Folders: []Folder{{Name: "photos", Bytes: 10}}}
	p.Partial = true
	compareScan(&s, p)
	if s.Folders[0].Previous != nil {
		t.Fatal("partial delta")
	}
	p.Partial = false
	compareScan(&s, p)
	if *s.Folders[0].Previous != 100 {
		t.Fatal(s)
	}
}

func TestR02LargeDirectory(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	for i := range 10_000 {
		if e := os.WriteFile(filepath.Join(v.Path, strconv.Itoa(i)), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	r, e := Sample(v)
	if e != "" {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	started := time.Now()
	result := scanTree(ctx, v, r.Identity, 20_000)
	if result.Partial || result.Entries != 10_000 {
		t.Fatal(result)
	}
	t.Log("10,000 files", time.Since(started))
}
