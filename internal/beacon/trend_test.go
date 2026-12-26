package beacon

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"
)

// A clock correction can land in the gap between two saved points.
// Repeating the earlier value must still retire the invalid future tail.
func TestR11HistoryRollback(t *testing.T) {
	dir := privateDir(t)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s, err := openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	x := newTarget(volume())
	for _, i := range []int{0, 1, 0} {
		s.observe(x.record(start.Add(time.Duration(i)*time.Hour), readGB(50+uint64(i)), ""))
	}
	s.Close()
	s, err = openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.load(newTarget(volume())); err != nil {
		t.Fatal(err)
	}
	_, _, h := s.snapshot()
	if len(h["test"]) != 1 || !h["test"][0].Time.Equal(start) {
		t.Fatal("obsolete reading survived correction and restart", h["test"])
	}
}

func TestR12HistoryDays(t *testing.T) {
	start := time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC)
	var recent []Point
	for i, n := range []uint64{50, 90, 3, 44, 5, 20, 99, 47, 45} {
		recent = append(recent, Point{start.Add(time.Duration(i) * 6 * time.Hour), n, 100})
	}
	saved := dailyPoints(nil, recent, start.Add(2*day), true)
	if !slices.Equal(saved, []Point{recent[1], recent[2], recent[4], recent[6]}) {
		t.Fatal(saved)
	}
	// A restored week may only contain part of the oldest day.
	for i := 0; i <= 8; i++ {
		got := dailyPoints(saved, recent[i:], start.Add(2*day), false)
		if !slices.Equal(got, append(slices.Clone(saved), recent[8])) {
			t.Fatal(i, got)
		}
	}
	if got := dailyPoints(nil, recent, start.Add(365*day), false); !slices.Equal(got, []Point{recent[4], recent[6], recent[8]}) {
		t.Fatal(got)
	}
	if got := dailyPoints(saved, recent, start.Add(7*time.Hour), false); !slices.Equal(got, recent[:2]) {
		t.Fatal(got)
	}
	if got := dailyPoints(saved, nil, start.Add(367*day), false); len(got) != 0 {
		t.Fatal(got)
	}
	// The same old total after a resize is no reason to join separate periods.
	recent[7].Total = 120
	if got := dailyPoints(saved, recent, start.Add(2*day), false); !slices.Equal(got, recent[8:]) {
		t.Fatal(got)
	}
}

func TestR13HistoryPersistence(t *testing.T) {
	dir := privateDir(t)
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	x := newTarget(volume())
	s, err := openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Upgrade an old detailed week with no archive. Exercise rollover after a long gap.
	for i := range 5 {
		s.observe(x.record(start.Add(time.Duration(i)*day), readGB(uint64(70+i)), ""))
	}
	if _, err = s.db.Exec("DELETE FROM settings WHERE k='daily/test'"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.load(x); err != nil {
		t.Fatal(err)
	}
	for i := 10; i < 400; i++ {
		for j := range 2 {
			s.observe(x.record(start.Add(time.Duration(2*i+j)*12*time.Hour), readGB(75+uint64(j)), ""))
		}
		if i == 10 && len(s.daily["test"]) != 5 {
			t.Fatal("old samples lost on upgrade")
		}
	}
	s.Close()
	s, err = openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.load(x); err != nil {
		t.Fatal(err)
	}
	at := start.Add(399*day + 12*time.Hour)
	points := dailyPoints(s.daily["test"], s.history["test"], at, false)
	if len(points) != 730 || !points[0].Time.Equal(start.Add(35*day)) || !points[729].Time.Equal(at) {
		t.Fatal(len(points))
	}
	changes := func() int {
		var n int
		if err := s.db.QueryRow("SELECT total_changes()").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := changes()
	for i := range 500 {
		s.observe(x.record(at.Add(time.Duration(i)*day), readGB(76), ""))
	}
	if changes() != before {
		t.Fatal("wrote history while idle")
	}
	// A new reading after clock rollback must discard the future across both tiers.
	s.observe(x.record(start.Add(8*day), readGB(4), ""))
	if len(s.daily["test"]) != 0 || len(s.history["test"]) != 1 {
		t.Fatal("future archive retained")
	}
}

func TestR14HistoryTransaction(t *testing.T) {
	s, err := openState(privateDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	x := newTarget(volume())
	at := time.Now().UTC()
	s.observe(x.record(at, readGB(80), ""))
	if _, err = s.db.Exec("CREATE TRIGGER broken BEFORE INSERT ON settings WHEN new.k='history/test' BEGIN SELECT RAISE(ABORT,'disk offline'); END"); err != nil {
		t.Fatal(err)
	}
	if s.observe(x.record(at.Add(day), readGB(1), "")) != nil {
		t.Fatal("sent alert after failed write")
	}
	var saved []Point
	if s.get("daily/test", &saved) != nil || !s.degraded || len(saved) != 0 || len(s.daily["test"]) != 0 || len(s.history["test"]) != 1 {
		t.Fatal("partial history commit")
	}
	for _, bad := range [][]Point{{{at, 2, 1}}, {{at, 1, 10}, {at, 1, 10}}, make([]Point, 731)} {
		if put(s.db, "daily/test", bad) != nil || s.load(x) == nil {
			t.Fatal("invalid daily series accepted")
		}
	}
}

func TestR15HistoryPrivacy(t *testing.T) {
	a := driveApp(t, privateDir(t))
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	// The live gauge can update before the first history transaction commits.
	waitForDrive(t, func() bool {
		d := a.dashboard()
		return len(d.Volumes) == 1 && d.Volumes[0].Total != 0 && len(d.History[d.Volumes[0].ID]) == 1
	})
	id := a.dashboard().Volumes[0].ID
	get := func(ids ...string) *trend {
		var d dashboard
		raw := settingsCall(a, "/api/dashboard", "", 200, t, func(r *http.Request) {
			for _, id := range ids {
				r.Header.Add("X-DiskBeacon-History", id)
			}
		})
		if json.Unmarshal([]byte(raw), &d) != nil || d.AsOf.IsZero() {
			t.Fatal("invalid dashboard")
		}
		return d.Trend
	}
	if p := get(id); p == nil || p.ID != id || len(p.Points) != 1 {
		t.Fatal(p)
	}
	if get() != nil || get("constructor") != nil || get(id, id) != nil || get("../../") != nil {
		t.Fatal("unexpected trend")
	}
	settingsCall(a, "/api/dashboard", "", 401, t, func(r *http.Request) { r.Header.Del("Cookie"); r.Header.Set("X-DiskBeacon-History", id) })
	settingsCall(a, "/api/dashboard", "", 403, t, func(r *http.Request) {
		r.Header.Set("Origin", "https://example.invalid")
		r.Header.Set("X-DiskBeacon-History", id)
	})
	driveAction(t, a, "stop", id)
	if get(id) != nil {
		t.Fatal("stopped monitor disclosed daily history")
	}
}
