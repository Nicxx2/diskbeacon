package beacon

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func testDrive() Volume {
	r := Rules{Unit: "GB", Critical: 10, Warning: 15, Recovery: 20, Interval: 5, Dwell: 2}
	return Volume{ID: "pool", Name: "Fixture", Path: "/pool/data", RequireMount: true, Marker: "test", Rules: &r}
}
func fixtureReading(free uint64) Reading {
	return Reading{Pool: "device", Identity: "test", Capacity: Capacity{Available: free * GB, Total: 200 * GB}}
}
func syntheticTorrent(name string, size int) []byte {
	pieces := 20 * ((size-1)/(1<<20) + 1)
	return []byte(fmt.Sprintf("d4:infod6:lengthi%de4:name%d:%s12:piece lengthi1048576e6:pieces%d:%see", size, len(name), name, pieces, strings.Repeat("x", pieces)))
}
func syntheticNZB(name string, size int) []byte {
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"><file poster="test" date="1234567890" subject="&quot;%s.bin&quot; yEnc (1/1)"><groups><group>alt.test</group></groups><segments><segment bytes="%d" number="1">%s@local.invalid</segment></segments></file></nzb>`, name, size, name))
}

func TestA01A03A05Shared(t *testing.T) {
	now := time.Now()
	target := newTarget(testDrive())
	v := target.record(now, fixtureReading(100), "")
	g := controller{held: map[string]string{}, excluded: map[string]bool{}}
	job := func(name string, n uint64) remoteJob {
		return remoteJob{ID: name, Name: name, Status: "downloading", Bytes: n * GB, Active: true, Eligible: true}
	}
	q := controlSource{Kind: "qb", Mode: "automatic", Buffer: 10 * GB, Drive: v, Queue: clientView{Jobs: []remoteJob{job("big", 150), job("small", 30)}}}
	s := controlSource{Kind: "sab", Mode: "pause", Buffer: 10 * GB, Drive: v, Queue: clientView{Jobs: []remoteJob{job("third", 15), job("arrival", 40), job("tiny", 5)}}}
	verify := func(count int, expected ...string) {
		t.Helper()
		rows := g.decide([]controlSource{q, s}, now)
		var names []string
		for _, r := range rows {
			if r.Decision == "Hold" {
				names = append(names, r.Name)
			}
		}
		if len(names) != count {
			t.Fatal(names, rows)
		}
		for _, want := range expected {
			if !strings.Contains(strings.Join(names, " "), want) {
				t.Fatal(want, names)
			}
		}
	}
	q.Queue.Jobs[0].Priority = 1
	q.Queue.Jobs[1].Priority = 2
	for i := range s.Queue.Jobs {
		s.Queue.Jobs[i].Priority = i + 3
	}
	verify(2, "big", "arrival")
	s.Drive.Pool = "other"
	verify(1, "big")
	s.Drive = v
	g.excluded[remoteToken(q, q.Queue.Jobs[1])] = true
	q.Drive.State = "Critical"
	verify(4, "big", "tiny", "third", "arrival")
	s.Queue.Blocked = true
	verify(1, "big")
	q.Drive.State = "Stale"
	verify(0)
	q.Drive = v
	q.Mode = "preview"
	verify(0)
}

func TestA04StableAdmissions(t *testing.T) {
	now := time.Now()
	x := newTarget(testDrive())
	q := controlSource{Client: "a", Kind: "qb", Buffer: 10 * GB, Mode: "automatic"}
	s := controlSource{Client: "b", Kind: "sab", Buffer: 5 * GB, Mode: "automatic"}
	g := controller{waiting: []*submission{
		{Kind: "qb", Name: "large", Token: "1", Bytes: 150 * GB, Client: "a"},
		{Kind: "sab", Name: "smaller", Token: "2", Bytes: 80 * GB, Client: "b"},
		{Kind: "qb", Name: "extra", Token: "3", Bytes: 1, Client: "a"},
	}}
	step := func(want string) {
		t.Helper()
		q.Drive = x.record(now, fixtureReading(100), "")
		s.Drive = q.Drive
		rows := g.decide([]controlSource{q, s}, now)
		row, _ := chooseAction(rows, "")
		if row.Token != want {
			t.Fatal("want", want, rows)
		}
		now = now.Add(time.Second)
	}
	step("")
	step("")
	s.Queue.Blocked = true
	step("")
	s.Queue.Blocked = false
	step("")
	step("")
	step("2")
	s.Queue.Processing = true
	step("")
	s.Queue.Processing = false
	q.Queue.Jobs = []remoteJob{{Name: "unknown", ID: "remote", Unknown: true, Active: true}}
	step("")
	step("")
	step("")
	q.Queue.Jobs[0].Active = false
	q.Queue.Jobs[0].Paused = true
	step("")
	step("")
	step("2")
	s.Queue.Jobs = []remoteJob{{Name: "smaller", ID: "duplicate", Paused: true}}
	step("")
	step("")
	step("3")
}

func TestQ02ProtectionSizes(t *testing.T) {
	for _, s := range []string{"1e3", "0.00", "0.009", "-1.10", "Infinity", "999999999999999999.99"} {
		if _, ok := sabPeak(s); ok {
			t.Fatal(s)
		}
	}
	if n, ok := sabPeak("1.91"); !ok || n < 4000000 {
		t.Fatal("rounded down", n)
	}
	if f, e := parseSubmission("qb", "linux.torrent", syntheticTorrent("linux", 1234567)); e != nil || f.Bytes != 1234567 || len(f.Hash) != 40 {
		t.Fatal(e)
	}
	if f, e := parseSubmission("sab", "test.nzb", syntheticNZB("test", 1000000)); e != nil || f.Bytes != 2000000 {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{nil, syntheticTorrent("../escape", 2000), []byte("d4:infoi1ee"), []byte("d4:info"), []byte(strings.Repeat("d1:a", 200)), append(syntheticTorrent("ok", 2), 'x')} {
		if _, e := parseSubmission("qb", "x.torrent", bad); e == nil {
			t.Fatal("bad torrent accepted")
		}
	}
	for _, bad := range []string{"<nzb/>", "<nzb><segment bytes='23'/></nzb>", "<nzb><file><segments><segment bytes='18446744073709551615'/></segments></file></nzb>"} {
		if _, e := parseSubmission("sab", "x.nzb", []byte(bad)); e == nil {
			t.Fatal("bad NZB accepted")
		}
	}
}
func FuzzDescriptors(f *testing.F) {
	f.Add(syntheticTorrent("disk", 25))
	f.Add(syntheticNZB("test", 1800000))
	f.Fuzz(func(t *testing.T, b []byte) {
		parseSubmission("qb", "x.torrent", b)
		parseSubmission("sab", "x.nzb", b)
	})
}

func TestA08DryRunStillSpendsBytes(t *testing.T) {
	now := time.Now()
	v := newTarget(testDrive()).record(now, fixtureReading(100), "")
	q := controlSource{Mode: "automatic", Kind: "qb", Buffer: 10 * GB, Drive: v, Queue: clientView{Jobs: []remoteJob{
		{Name: "q", Active: true, Eligible: true, Bytes: 70 * GB, Priority: 1},
	}}}
	s := controlSource{Mode: "preview", Kind: "sab", Buffer: 10 * GB, Drive: v, Queue: clientView{Jobs: []remoteJob{
		{Name: "s", Active: true, Eligible: true, Bytes: 30 * GB, Priority: 2},
	}}}
	g := controller{}
	rows := g.decide([]controlSource{q, s}, now)
	r, op := chooseAction(rows, "")
	if r.Kind != "qb" || op != "Pause" || r.Available != 50*GB {
		t.Fatal("counted an imaginary pause as savings", rows)
	}
}
