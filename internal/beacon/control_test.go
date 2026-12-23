package beacon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeTorrent struct {
	version, state, second string
	force, lost, offline   bool
	observations, writes   atomic.Int32
}

func (f *fakeTorrent) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/v2/auth/login":
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "temporary", Path: "/"})
	case "/api/v2/app/version":
		fmt.Fprint(w, f.version)
	case "/api/v2/app/webapiVersion":
		fmt.Fprint(w, "2.11.2")
	case "/api/v2/app/preferences":
		fmt.Fprint(w, `{"temp_path_enabled":false,"scheduler_enabled":false}`)
	case "/api/v2/torrents/info":
		if f.offline {
			http.Error(w, "unavailable", 503)
			return
		}
		state := f.state
		if f.observations.Add(1) >= 2 && f.second != "" {
			state = f.second
		}
		if f.writes.Load() > 0 {
			state = "stoppedDL"
		}
		fmt.Fprintf(w, `[{"name":"test","hash":"%s","state":%q,"added_on":123,"has_metadata":true,"force_start":%t,"amount_left":123456789,"size":123456789,"completed":0,"dlspeed":0,"auto_tmm":false,"save_path":"/data","download_path":""}]`, strings.Repeat("a", 40), state, f.force)
	case "/api/v2/torrents/stop":
		if r.FormValue("hashes") != strings.Repeat("a", 40) {
			panic("unsafe torrent target")
		}
		f.writes.Add(1)
		if f.lost {
			http.Error(w, "ambiguous", 503)
		}
	default:
		f.writes.Add(500)
		http.Error(w, "unexpected", 400)
	}
}

// Synthetic clients run with a manual clock and no sampler goroutines.
// Repeat the supplied fixture reading synchronously for each preflight.
func fixturePreflight(a *App) {
	a.preflight = func(ctx context.Context, sources []controlSource, pool string) bool {
		if ctx.Err() != nil {
			return false
		}
		for _, s := range sources {
			if s.Drive.Pool != pool {
				continue
			}
			t := a.target(s.Drive.ID)
			t.mu.Lock()
			observation := t.obs
			t.mu.Unlock()
			if observation.Problem != "" || observation.Pool != pool || a.now().Sub(observation.Good) > 4*time.Second {
				return false
			}
			t.record(a.now(), observation.Reading, "")
		}
		return true
	}
}
func fakeApp(t *testing.T, f *fakeTorrent) (*App, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	secret := filepath.Join(t.TempDir(), "token")
	if e := os.WriteFile(secret, []byte("synthetic"), 0600); e != nil {
		t.Fatal(e)
	}
	dir := privateDir(t)
	p := Provider{Kind: "qb", Username: "test", URL: srv.URL, Volume: "pool", Prefix: "/data", SecretFile: secret, BufferGB: 1}
	cfg := Config{Server: "test", Volumes: []Volume{testDrive()}, Providers: []Provider{p}}
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	for _, op := range []string{"test", "save"} {
		if e = a.links[0].action(a.ctx, a.state, "test", op); e != nil {
			t.Fatal(e)
		}
	}
	fixturePreflight(a)
	f.observations.Store(0)
	a.targets[0].record(a.now(), fixtureReading(5), "")
	return a, dir
}
func TestA02AmbiguousRestart(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL", lost: true}
	a, dir := fakeApp(t, f)
	cfg := a.cfg
	if a.control(a.ctx, controlInput{Kind: "qb", Action: "automatic"}) != nil {
		t.Fatal("arm")
	}
	if a.tick(a.ctx, "") != reviewRequired || !a.guard.locked() || f.writes.Load() != 1 {
		t.Fatal("ambiguous response did not latch")
	}
	a.Close()
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if !a.guard.current.Load().Locked || len(a.guard.mode) != 0 || a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}) != reviewRequired {
		t.Fatal("replayed after restart")
	}
	if a.control(a.ctx, controlInput{Action: "review", Token: "not-current"}) == nil {
		t.Fatal("stale review cleared latch")
	}
	if e = a.control(a.ctx, controlInput{Action: "review", Token: a.guard.history[0].ID}); e != nil {
		t.Fatal(e)
	}
	if a.guard.locked() || len(a.guard.mode) > 0 || f.writes.Load() != 1 {
		t.Fatal("review automatically rearmed")
	}
}

func TestA01A05Reconcile(t *testing.T) {
	for _, tc := range []string{"monitor", "preview", "manual", "seed", "force", "completing", "second-read", "old-version", "offline", "missing", "revoked", "db", "cancelled", "exclude", "concurrent"} {
		t.Run(tc, func(t *testing.T) {
			f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
			switch tc {
			case "manual":
				f.state = "stoppedDL"
			case "force":
				f.force = true
			case "seed":
				f.state = "uploading"
			case "completing":
				f.state = "checkingDL"
			case "second-read":
				f.second = "stalledUP"
			case "old-version":
				f.version = "v4.6.1"
			}
			a, _ := fakeApp(t, f)
			defer a.Close()
			ctx := a.ctx
			mode := "automatic"
			if tc == "preview" || tc == "monitor" {
				mode = tc
			}
			if e := a.control(ctx, controlInput{Kind: "qb", Action: mode}); e != nil {
				t.Fatal(e)
			}
			switch tc {
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "offline":
				f.offline = true
			case "missing":
				a.targets[0].record(a.now(), Reading{}, "Expected mount missing")
			case "db":
				if _, e := a.state.db.Exec("PRAGMA query_only=ON"); e != nil {
					t.Fatal(e)
				}
			case "revoked":
				if e := os.WriteFile(a.links[0].p.SecretFile, []byte("other"), 0600); e != nil {
					t.Fatal(e)
				}
			case "exclude":
				if e := a.control(ctx, controlInput{Kind: "qb", Action: "preview"}); e != nil {
					t.Fatal(e)
				}
				if e := a.tick(ctx, ""); e != nil {
					t.Fatal(e)
				}
				if e := a.control(ctx, controlInput{Action: "exclude", Token: a.guard.current.Load().Rows[0].Token}); e != nil {
					t.Fatal(e)
				}
				if e := a.control(ctx, controlInput{Kind: "qb", Action: "automatic"}); e != nil {
					t.Fatal(e)
				}
			case "concurrent":
				var wg sync.WaitGroup
				for range 4 {
					wg.Go(func() { a.guard.lane.Lock(); defer a.guard.lane.Unlock(); a.tick(ctx, "") })
				}
				wg.Wait()
				if f.writes.Load() != 1 || len(a.guard.history) != 1 || a.guard.history[0].Result != "Confirmed" {
					t.Fatal("duplicate or unconfirmed pause")
				}
				return
			}
			a.tick(ctx, "")
			if tc == "preview" && a.guard.current.Load().Rows[0].Decision != "Would hold" {
				t.Fatal("no preview")
			}
			if f.writes.Load() != 0 {
				t.Fatal("unsafe mutation", f.writes.Load())
			}
		})
	}
}

func TestA07SABBoundaries(t *testing.T) {
	for _, tc := range []string{"truncated", "direct", "invalid-path", "pause", "global", "schedule", "unpack", "repair", "force", "post", "processing-count", "missing-count", "invalid-count", "missing-version", "partial", "partial-identity", "malformed", "missing-dir", "null-dir", "duplicate-root", "ok"} {
		t.Run(tc, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RawQuery != "" || r.Method != "POST" || r.FormValue("apikey") != "synthetic" {
					t.Error("wrong credential handling")
				}
				switch r.FormValue("mode") {
				case "queue":
					slot := map[string]any{"nzo_id": "SABnzbd_nzo_test", "time_added": 111, "filename": "test", "status": "Downloading", "priority": "Normal", "unpackopts": "0", "script": "None", "cat": "*", "direct_unpack": nil, "mbleft": "3.50", "mb": "10.00"}
					q := map[string]any{"noofslots": 1, "noofslots_total": 1, "version": "4.5.3", "paused": false, "slots": []any{slot}}
					switch tc {
					case "truncated":
						q["noofslots_total"] = 2
					case "global":
						q["paused"] = true
					case "pause":
						slot["status"] = "Paused"
						q["noofslots_total"] = 0
					case "missing-version":
						delete(q, "version")
					case "unpack":
						slot["direct_unpack"] = "Unpacking"
					case "repair":
						slot["unpackopts"] = "3"
					case "force":
						slot["priority"] = "Force"
					case "malformed":
						slot["nzo_id"] = "all"
					case "partial":
						delete(q, "paused")
					case "partial-identity":
						delete(slot, "filename")
					}
					json.NewEncoder(w).Encode(map[string]any{"queue": q})
				case "history":
					if tc == "processing-count" {
						fmt.Fprint(w, `{"history":{"ppslots":1,"slots":[{"status":"Completed"}]}}`)
					} else if tc == "invalid-count" {
						fmt.Fprint(w, `{"history":{"ppslots":-1,"slots":[]}}`)
					} else if tc == "missing-count" {
						fmt.Fprint(w, `{"history":{"slots":[]}}`)
					} else if tc == "post" {
						fmt.Fprint(w, `{"history":{"ppslots":0,"slots":[{"status":"Extracting"}]}}`)
					} else {
						fmt.Fprint(w, `{"history":{"ppslots":0,"slots":[]}}`)
					}
				case "get_config":
					if r.FormValue("section") == "categories" {
						switch tc {
						case "missing-dir":
							fmt.Fprint(w, `{"config":{"categories":[{"name":"*"}]}}`)
						case "null-dir":
							fmt.Fprint(w, `{"config":{"categories":[{"name":"*","dir":null}]}}`)
						case "duplicate-root":
							fmt.Fprint(w, `{"config":{"categories":[{"name":"*","dir":""},{"name":"*","dir":"other"}]}}`)
						default:
							fmt.Fprint(w, `{"config":{"categories":[{"name":"*","dir":""}]}}`)
						}
						return
					}
					var v any = "/data/test"
					k := r.FormValue("keyword")
					if tc == "invalid-path" {
						v = "/data-other/test"
					}
					if k == "direct_unpack" {
						v = 0
						if tc == "direct" {
							v = 1
						}
					}
					if k == "schedlines" {
						v = []string{}
						if tc == "schedule" {
							v = []string{"paused"}
						}
					}
					json.NewEncoder(w).Encode(map[string]any{"config": map[string]any{"misc": map[string]any{k: v}}})
				default:
					t.Error("unexpected SAB operation")
				}
			}))
			defer srv.Close()
			l := newLink(Provider{Kind: "sab", URL: srv.URL, Prefix: "/data"})
			v, e := l.sabControl(context.Background(), "synthetic")
			switch tc {
			case "direct", "truncated", "invalid-count", "missing-count", "schedule", "missing-version", "invalid-path", "partial", "malformed", "missing-dir", "null-dir", "duplicate-root":
				if e == nil {
					t.Fatal("untrusted snapshot accepted")
				}
			default:
				if e != nil || len(v.Jobs) != 1 {
					t.Fatal(e)
				}
				j := v.Jobs[0]
				if v.IncompleteIdentity != (tc == "partial-identity") {
					t.Fatal("incomplete SAB identity classified incorrectly")
				}
				if tc == "partial-identity" && (j.Eligible || !j.Active || j.Bytes == 0) {
					t.Fatal("an unnamed writer must consume space without granting control")
				}
				if tc == "global" && !v.Blocked || tc == "pause" && !j.Paused || (tc == "post" || tc == "processing-count") && !v.Processing || tc == "force" && j.Eligible || tc == "repair" && !j.Unknown || tc == "unpack" && j.Eligible || tc == "ok" && (!j.Eligible || j.Unknown || j.Bytes < 13500000) {
					t.Fatal(v)
				}
			}
		})
	}
}

func TestA02IntentOnly(t *testing.T) {
	s, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.save(journalKey, []actionEntry{{At: time.Now(), ID: "a", Token: "t", Result: "Pending"}}); e != nil {
		t.Fatal(e)
	}
	g, e := newController(s)
	if e != nil || !g.locked() || len(g.mode) != 0 {
		t.Fatal("pending command restored unsafely")
	}
}
