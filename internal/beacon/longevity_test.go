package beacon

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// F08. A stored result can be in the future after correcting the NAS clock.
// It cannot block a fresh scan or become the basis of a backwards comparison.
func TestF08ClockCorrection(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	if err := os.Mkdir(filepath.Join(v.Path, "photos"), 0700); err != nil {
		t.Fatal(err)
	}
	r := scanFixtureReading(t, v)
	dir := privateDir(t)
	cfg := Config{Server: "fixture", Volumes: []Volume{v}}
	a, err := New(cfg, dir, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	future := Scan{ID: v.ID, Identity: r.Identity, At: time.Now().UTC().Add(24 * time.Hour), Folders: []Folder{{Name: "photos/", Bytes: 100}}}
	err = a.state.save("scan/"+v.ID, future)
	a.Close()
	if err != nil {
		t.Fatal(err)
	}
	a, err = New(cfg, dir, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	x := a.targets[0]
	x.record(time.Now(), r, "")
	if _, ok := a.dashboard().Scans[v.ID]; ok {
		t.Error("future result shown after restart")
	}
	if err := a.scan(x); err != nil {
		t.Fatal("clock correction blocked a fresh scan", err)
	}
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		current, results := a.scans.snapshot()
		if current != "" {
			time.Sleep(time.Millisecond)
			continue
		}
		got := results[v.ID]
		if got.Partial || got.At.IsZero() || got.At.After(time.Now()) || !got.Compared.IsZero() || len(got.Folders) != 1 || got.Folders[0].Previous != nil {
			t.Fatal("invalid baseline after correction", got)
		}
		if a.scan(x) == nil {
			t.Fatal("fresh cooldown lost")
		}
		var stored Scan
		if e := a.state.get("scan/"+v.ID, &stored); e != nil || !stored.At.Equal(got.At) {
			t.Fatal("fresh baseline not saved", e)
		}
		return
	}
	t.Fatal("fresh scan stalled")
}

func TestF08ComparisonOrder(t *testing.T) {
	instant := time.Unix(1750000000, 0).UTC()
	for _, delta := range []time.Duration{-time.Hour, -time.Nanosecond, 0, time.Nanosecond, time.Hour} {
		last := Scan{At: instant, Identity: "same", Folders: []Folder{{Name: "folder/", Bytes: 123}}}
		current := Scan{At: instant.Add(delta), Identity: "same", Folders: []Folder{{Name: "folder/", Bytes: 124}}}
		compareScan(&current, last)
		if (current.Folders[0].Previous != nil) != (delta > 0) || (!current.Compared.IsZero()) != (delta > 0) {
			t.Errorf("wrong comparison at %v", delta)
		}
	}
}

func seedExclusions(t *testing.T, a *App, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		a.guard.excluded[fmt.Sprintf("%064x", i)] = true
	}
	if err := a.state.save("protection/exclusions", a.guard.excluded); err != nil {
		t.Fatal(err)
	}
	a.guard.publish(nil, "")
}

func TestA28ExclusionLimit(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, dir := fakeApp(t, f)
	cfg := a.cfg
	seedExclusions(t, a, 4095)
	if e := a.control(a.ctx, controlInput{Kind: "qb", Action: "preview"}); e != nil {
		t.Fatal(e)
	}
	if e := a.tick(a.ctx, ""); e != nil {
		t.Fatal(e)
	}
	rows := a.guard.current.Load().Rows
	if len(rows) != 1 || !rows[0].CanExclude {
		t.Fatal("last slot unavailable")
	}
	token := rows[0].Token
	if e := a.control(a.ctx, controlInput{Action: "exclude", Token: token}); e != nil {
		t.Fatal(e)
	}
	if err := a.control(a.ctx, controlInput{Action: "prune"}); err == nil {
		t.Fatal("cleanup while armed")
	}
	a.Close()
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	g := a.guard
	if len(g.excluded) != 4096 || !g.excluded[token] {
		t.Fatal("lost last exclusion on restart")
	}
	now := time.Now()
	v := newTarget(testDrive()).record(now, fixtureReading(5), "")
	q := controlSource{Mode: "automatic", Kind: "qb", Drive: v, Queue: clientView{Jobs: []remoteJob{
		{ID: "active", Name: "fixture", Stamp: "item", Active: true, Eligible: true, Bytes: GB},
		{ID: "held", Name: "held", Stamp: "item", Paused: true, Eligible: true, Bytes: GB},
	}}}
	id := remoteToken(q, q.Queue.Jobs[1])
	g.held[id] = "qb"
	rows = g.decide([]controlSource{q}, now)
	if len(rows) != 2 {
		t.Fatal("lost decisions at capacity")
	}
	for _, row := range rows {
		if row.CanExclude {
			t.Error("offered unavailable exclusion", row.Decision)
		}
		if row.Token != id && row.Decision != "Hold" {
			t.Error("capacity limit changed planning", row.Decision)
		}
	}
	g.publish(rows, "")
	if err := a.control(a.ctx, controlInput{Action: "exclude", Token: id}); err == nil || !strings.Contains(err.Error(), "4,096") || g.held[id] != "qb" {
		t.Error("stale click lost hold or gave no limit explanation", err)
	}
	if e := a.control(a.ctx, controlInput{Action: "prune"}); e != nil {
		t.Fatal("failed to free missing entries", e)
	}
	if !g.excluded[token] || len(g.excluded) != 1 || len(g.mode) != 0 || f.writes.Load() != 0 {
		t.Fatal("unexpected exclusion, mode or remote mutation")
	}
	var saved map[string]bool
	if err := a.state.get("protection/exclusions", &saved); err != nil || len(saved) != 1 || !saved[token] {
		t.Fatal("cleanup not durable", err)
	}
	if e := a.control(a.ctx, controlInput{Action: "prune"}); e == nil {
		t.Error("stale repeat accepted")
	}
}

func TestA28UnavailableQueue(t *testing.T) {
	t.Run("failed exclusion write preserves hold", func(t *testing.T) {
		f := &fakeTorrent{version: "v5.0.4", state: "stoppedDL"}
		a, _ := fakeApp(t, f)
		defer a.Close()
		token := strings.Repeat("a", 64)
		g := a.guard
		g.held[token] = "qb"
		g.publish([]protectionRow{{Token: token, Decision: "Held", CanExclude: true}}, "")
		if _, err := a.state.db.Exec("PRAGMA query_only=ON"); err != nil {
			t.Fatal(err)
		}
		if err := a.control(a.ctx, controlInput{Action: "exclude", Token: token}); err != noSnapshot ||
			g.held[token] != "qb" || g.excluded[token] || f.writes.Load() != 0 {
			t.Fatal("failed write changed authority", err)
		}
	})
	for _, name := range []string{"offline", "unsupported", "cancelled", "uncertain", "missing credential", "disconnected", "failed save"} {
		t.Run(name, func(t *testing.T) {
			f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
			a, _ := fakeApp(t, f)
			defer a.Close()
			seedExclusions(t, a, 4096)
			ctx, cancel := context.WithCancel(a.ctx)
			defer cancel()
			switch name {
			case "offline":
				f.offline = true
			case "unsupported":
				f.version = "unsupported"
			case "cancelled":
				cancel()
			case "uncertain":
				a.guard.history = []actionEntry{{Result: "Uncertain"}}
			case "missing credential":
				a.links[0].p.SecretFile = filepath.Join(t.TempDir(), "absent")
			case "disconnected":
				a.links[0].saved = ""
			case "failed save":
				if e := os.Chmod(a.state.directory.Name(), 0755); e != nil {
					t.Fatal(e)
				}
			}
			if err := a.control(ctx, controlInput{Action: "prune"}); err == nil {
				t.Fatal("unverified cleanup accepted")
			}
			if len(a.guard.excluded) != 4096 || f.writes.Load() != 0 {
				t.Fatal("exclusions or client changed")
			}
			var saved map[string]bool
			if err := a.state.get("protection/exclusions", &saved); err != nil || len(saved) != 4096 {
				t.Fatal("changed stored exclusions", err)
			}
		})
	}
}

func TestA29ManualOverflow(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, _ := fakeApp(t, f)
	defer a.Close()
	seedExclusions(t, a, 4096)
	if err := a.control(a.ctx, controlInput{Kind: "qb", Action: "automatic"}); err != nil {
		t.Fatal(err)
	}
	sources, err := a.observeAll(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	token := remoteToken(sources[0], sources[0].Queue.Jobs[0])
	a.guard.held[token] = "qb"
	err = a.tick(a.ctx, "")
	if err == nil || !strings.Contains(err.Error(), "manual restart") || len(a.guard.mode) != 0 || len(a.guard.excluded) != 4096 || f.writes.Load() != 0 {
		t.Fatal("overflow did not disarm without a command", err)
	}
}

func TestA29RetainInactive(t *testing.T) {
	t.Run("every entry still matches", func(t *testing.T) {
		f := &fakeTorrent{version: "v5.0.4", state: "uploading"}
		a, _ := fakeApp(t, f)
		defer a.Close()
		// 4,096 compact seeding rows fit inside the client response limit.
		var body strings.Builder
		body.WriteByte('[')
		for i := 1; i <= 4096; i++ {
			if i != 1 {
				body.WriteByte(',')
			}
			fmt.Fprintf(&body, `{"hash":"%040x","state":"uploading","name":"seed","size":1,"save_path":"/data","download_path":"","auto_tmm":false,"added_on":123}`, i)
		}
		body.WriteByte(']')
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v2/torrents/info" {
				fmt.Fprint(w, body.String())
				return
			}
			f.serve(w, r)
		}))
		defer srv.Close()
		l := a.links[0]
		l.p.URL = srv.URL
		_, fp, err := l.secret()
		if err != nil {
			t.Fatal(err)
		}
		l.saved = fp
		sources, err := a.observeAll(a.ctx)
		if err != nil || len(sources) != 1 || len(sources[0].Queue.Jobs) != 4096 {
			t.Fatal("incomplete test queue", err)
		}
		for _, job := range sources[0].Queue.Jobs {
			a.guard.excluded[remoteToken(sources[0], job)] = true
		}
		seedExclusions(t, a, 0)
		err = a.control(a.ctx, controlInput{Action: "prune"})
		if err == nil || !strings.Contains(err.Error(), "Every exclusion") ||
			len(a.guard.excluded) != 4096 || f.writes.Load() != 0 {
			t.Fatal("cleanup failed to preserve full queue", err)
		}
	})
	for _, status := range []string{"stoppedDL", "uploading"} {
		t.Run(status, func(t *testing.T) {
			f := &fakeTorrent{version: "v5.0.4", state: status}
			a, _ := fakeApp(t, f)
			defer a.Close()
			sources, err := a.observeAll(a.ctx)
			if err != nil {
				t.Fatal(err)
			}
			token := remoteToken(sources[0], sources[0].Queue.Jobs[0])
			a.guard.excluded[token] = true
			seedExclusions(t, a, 4095)
			f.observations.Store(0)
			if err = a.control(a.ctx, controlInput{Action: "prune"}); err != nil {
				t.Fatal(err)
			}
			if !a.guard.excluded[token] || len(a.guard.excluded) != 1 || f.observations.Load() != 2 || f.writes.Load() != 0 {
				t.Fatal("lost paused or seeding exclusion")
			}
		})
	}
}

// A29. A transient disappearance cannot retire a live exclusion. Any
// incomplete view or revoked approval aborts the whole operation.
func TestA29CleanupEvidence(t *testing.T) {
	for _, tc := range []string{"missing first", "missing second", "second read fails", "partial identity", "rotated", "interrupted"} {
		t.Run(tc, func(t *testing.T) {
			f := &fakeTorrent{version: "v5.0.4", state: "stoppedDL"}
			a, _ := fakeApp(t, f)
			defer a.Close()
			l := a.links[0]
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v2/torrents/info" {
					n := calls.Add(1)
					if n == 1 && tc == "missing first" || n == 2 && tc == "missing second" {
						fmt.Fprint(w, "[]")
						return
					}
					if n == 2 {
						switch tc {
						case "partial identity":
							fmt.Fprintf(w, `[{"hash":"%s","state":"uploading","added_on":123}]`, strings.Repeat("a", 40))
							return
						case "second read fails":
							http.Error(w, "unavailable", 503)
							return
						case "rotated":
							if err := os.WriteFile(l.p.SecretFile, []byte("rotated"), 0600); err != nil {
								t.Error(err)
							}
						case "interrupted":
							a.guard.invalidate()
						}
					}
				}
				f.serve(w, r)
			}))
			defer srv.Close()
			sources, err := a.observeAll(a.ctx)
			if err != nil {
				t.Fatal(err)
			}
			l.p.URL = srv.URL
			_, fp, err := l.secret()
			if err != nil {
				t.Fatal(err)
			}
			l.saved = fp
			sources[0].Client = fp
			token := remoteToken(sources[0], sources[0].Queue.Jobs[0])
			a.guard.excluded[token] = true
			seedExclusions(t, a, 4095)
			err = a.control(a.ctx, controlInput{Action: "prune"})
			want := 4096
			if strings.HasPrefix(tc, "missing") {
				want = 1
			}
			var saved map[string]bool
			if e := a.state.get(exclusionKey, &saved); e != nil {
				t.Fatal(e)
			}
			if (err == nil) != (want == 1) || len(saved) != want || !saved[token] || !a.guard.excluded[token] || len(a.guard.excluded) != want || calls.Load() != 2 || f.writes.Load() != 0 {
				t.Fatalf("cleanup result %v, retained %d of %d expected", err, len(saved), want)
			}
		})
	}
}
