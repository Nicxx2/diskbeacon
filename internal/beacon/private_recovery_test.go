package beacon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Ordinary connections, including those with a confirmed stop, must never
// acquire private recovery authority just by polling.
func TestA33RecoveryOptIn(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, _ := fakeApp(t, f)
	defer a.Close()
	if a.control(a.ctx, controlInput{Kind: "qb", Action: "managed"}) == nil {
		t.Fatal("ordinary endpoint armed")
	}
	if err := a.control(a.ctx, controlInput{Kind: "qb", Action: "automatic"}); err != nil {
		t.Fatal(err)
	}
	if err := a.tick(a.ctx, ""); err != nil {
		t.Fatal(err)
	}
	if f.writes.Load() != 1 || len(a.guard.held) != 1 {
		t.Fatal("did not pause")
	}
	now := a.now()
	a.now = func() time.Time { return now }
	for range 6 {
		now = now.Add(3 * time.Second)
		a.targets[0].record(now, fixtureReading(90), "")
		if err := a.tick(a.ctx, ""); err != nil {
			t.Fatal(err)
		}
	}
	if f.writes.Load() != 1 || !a.guard.current.Load().Rows[0].CanResume {
		t.Fatal("manual only")
	}
}

func TestA34PrivateCycle(t *testing.T) {
	for _, tc := range []string{"unchanged", "keep", "keep-write-failure", "second", "gap", "clock", "restart", "lost", "revoked", "mode", "external-at-preflight", "dashboard", "untracked", "force"} {
		t.Run(tc, func(t *testing.T) {
			var paused, changed atomic.Bool
			var starts, stops atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/torrents/start", "/api/v2/torrents/stop":
					if r.FormValue("hashes") != strings.Repeat("a", 40) {
						t.Error("wrong target")
						http.Error(w, "bad", 400)
						return
					}
					if strings.HasSuffix(r.URL.Path, "/stop") {
						stops.Add(1)
						paused.Store(true)
						return
					}
					starts.Add(1)
					paused.Store(false)
					if tc == "lost" {
						http.Error(w, "lost", 503)
					}
				default:
					f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
					if paused.Load() {
						f.state = "stoppedDL"
					}
					if changed.Load() {
						f.force = true
					}
					f.serve(w, r)
				}
			}))
			defer srv.Close()
			path := filepath.Join(t.TempDir(), "credential")
			if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
				t.Fatal(err)
			}
			p := Provider{Kind: "qb", Username: "test", URL: srv.URL, Volume: "pool", Prefix: "/data", SecretFile: path, BufferGB: 1, PrivateRecovery: true}
			cfg := Config{Server: "test", Volumes: []Volume{testDrive()}, Providers: []Provider{p}}
			dir := privateDir(t)
			a, err := New(cfg, dir, "", "test")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { a.Close() }()
			now := time.Now()
			a.now = func() time.Time { return now }
			fixturePreflight(a)
			for _, op := range []string{"test", "save"} {
				if e := a.links[0].action(a.ctx, a.state, "test", op); e != nil {
					t.Fatal(e)
				}
			}
			if err := a.control(a.ctx, controlInput{Kind: "qb", Action: "managed"}); err != nil {
				t.Fatal("arm", err)
			}
			cycle := func(free uint64) error {
				now = now.Add(3 * time.Second)
				a.targets[0].record(now, fixtureReading(free), "")
				return a.tick(a.ctx, "")
			}
			if err := cycle(5); err != nil || len(a.guard.recovery) != 1 || !paused.Load() {
				t.Fatal("missing lease", err)
			}
			if err := cycle(5); err != nil {
				t.Fatal(err)
			}
			token := a.guard.current.Load().Rows[0].Token
			manual := func() {
				l := newLink(p)
				defer l.client.CloseIdleConnections()
				if err := l.toggle(a.ctx, "", strings.Repeat("a", 40), false); err != nil {
					t.Fatal(err)
				}
			}
			switch tc {
			case "keep":
				if err := a.control(a.ctx, controlInput{Action: "exclude", Token: token}); err != nil {
					t.Fatal(err)
				}
			case "keep-write-failure":
				if _, e := a.state.db.Exec("PRAGMA query_only=ON"); e != nil {
					t.Fatal(e)
				}
				if e := a.control(a.ctx, controlInput{Action: "exclude", Token: token}); e == nil {
					t.Fatal("acknowledged an unsaved exclusion")
				}
				if len(a.guard.recovery) != 0 || len(a.guard.mode) != 0 || !paused.Load() || starts.Load() != 0 {
					t.Fatal("failed veto retained live authority")
				}
				if _, e := a.state.db.Exec("PRAGMA query_only=OFF"); e != nil {
					t.Fatal(e)
				}
				if e := cycle(95); e == nil || starts.Load() != 0 || !paused.Load() {
					t.Fatal("degraded state permitted a restart")
				}
				return
			case "second":
				manual()
			case "gap":
				now = now.Add(16 * time.Second)
			case "clock":
				now = now.Add(-8 * time.Second)
			case "mode":
				if err := a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}); err != nil {
					t.Fatal(err)
				}
			case "revoked":
				if err := os.WriteFile(path, []byte("rotated"), 0600); err != nil {
					t.Fatal(err)
				}
			case "dashboard", "untracked":
				dash := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
				// Only the tracked dashboard can account for an extra TCP accept.
				// An unrelated service inside the private network must veto recovery.
				if tc == "dashboard" {
					a.TrackPrivateAccess(dash.Config)
				}
				dash.Start()
				defer dash.Close()
				resp, e := dash.Client().Get(dash.URL)
				if e != nil {
					t.Fatal(e)
				}
				resp.Body.Close()
			case "external-at-preflight":
				original := a.preflight
				a.preflight = func(ctx context.Context, s []controlSource, pool string) bool {
					manual()
					return original(ctx, s, pool)
				}
			case "force":
				changed.Store(true)
			case "restart":
				a.Close()
				a, err = New(cfg, dir, "", "test")
				if err != nil {
					t.Fatal(err)
				}
				if len(a.guard.mode) != 0 || len(a.guard.recovery) != 0 || !paused.Load() {
					t.Fatal("restored authority")
				}
				return
			}
			for i := range 6 {
				e := cycle(95)
				if e != nil && tc != "revoked" && tc != "lost" && tc != "external-at-preflight" {
					t.Fatal(e)
				}
				if i == 0 && starts.Load() != 0 {
					t.Fatal("skipped recovery")
				}
			}
			if tc == "dashboard" || tc == "unchanged" || tc == "lost" {
				if starts.Load() != 1 || stops.Load() != 1 || paused.Load() || len(a.guard.recovery) != 0 || a.guard.locked() != (tc == "lost") {
					t.Fatal("automatic cycle", starts.Load(), stops.Load(), a.guard.current.Load().Rows)
				}
			} else if starts.Load() != 0 || !paused.Load() || len(a.guard.recovery) != 0 {
				t.Fatal("overrode a pause")
			}
		})
	}
}

func TestA35AccessEvidence(t *testing.T) {
	for _, test := range []struct {
		data  string
		valid bool
	}{
		{"Tcp: ActiveOpens PassiveOpens\nTcp: 1 77\n", true},
		{"Tcp: ActiveOpens\nTcp: 1\n", false}, {"Tcp: PassiveOpens\nTcp: -2", false},
		{"Tcp: PassiveOpens\nUdp: 77", false}, {"Tcp: PassiveOpens", false}, {"", false},
	} {
		n, ok := passiveCount(strings.NewReader(test.data))
		if ok != test.valid || ok && n != 77 {
			t.Fatal("counter validation")
		}
	}
	const header = "  sl local_address rem_address st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode\n"
	const listener = "0: 0100007F:23E7 00000000:0000 0A 0 0 0 0 0 731\n"
	const outside = "1: 0100007F:23E7 0100007F:23FF 01 0 0 0 0 0 345\n"
	var a privateAccess
	for _, input := range []string{"broken", listener + listener, strings.Replace(listener, "0100007F", "00000000", 1), listener + outside, strings.Replace(listener, "731", "0", 1)} {
		if _, ok := a.socketTable(strings.NewReader(header+input), "9191", false); ok {
			t.Fatal("untrusted listener accepted")
		}
	}
	if id, ok := a.socketTable(strings.NewReader(header+listener), "9191", false); !ok || id != "731" {
		t.Fatal("isolated listener rejected")
	}
	if _, ok := a.socketTable(strings.NewReader(header+listener), "9191", true); ok {
		t.Fatal("second listener")
	}
	p := Provider{Kind: "qb", Username: "test", URL: "http://127.0.0.1:9191", SecretFile: "/credential", Prefix: "/data", Volume: "pool", BufferGB: 1, PrivateRecovery: true}
	cfg := Config{Server: "test", Volumes: []Volume{testDrive()}, Providers: []Provider{p}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"http://127.0.0.1", "http://127.0.0.1:9191/path", "http://127.0.0.1:0", "http://127.0.0.1:80", "http://127.0.0.1:9191/", "http://192.0.2.1:9191", "https://example.invalid", "http://localhost:9191", "http://127.0.0.1:09191"} {
		cfg.Providers[0].URL = bad
		if cfg.Validate() == nil {
			t.Fatal("invalid private configuration")
		}
	}
}

// Test the planner independently of the real-client controls. Two holds on
// aliases of one pool must never reserve the same space or fund new jobs.
func TestA36RecoveryBudget(t *testing.T) {
	for _, tc := range []string{"shared", "split", "processing", "old", "manual", "manual-qb", "manual-sab", "preexisting-qb", "preexisting-sab", "unknown", "blocked", "replaced", "unverified", "incomplete-qb", "incomplete-sab", "expiry", "misroute", "binding", "limit"} {
		t.Run(tc, func(t *testing.T) {
			now := time.Now()
			view := newTarget(testDrive()).record(now, fixtureReading(65), "")
			g := controller{held: map[string]string{}, recovery: map[string]recoveryLease{}, clients: map[string]*link{}, excluded: map[string]bool{}}
			sources := []controlSource{}
			for i, k := range []string{"qb", "sab"} {
				s := controlSource{Mode: "managed", Client: k, Kind: k, Drive: view, Buffer: 5 * GB}
				if i == 1 && tc == "split" {
					s.Drive.Pool = "other"
				}
				j := remoteJob{ID: k, Stamp: k, Name: k, Bytes: 35 * GB, Eligible: true, Paused: true}
				token := remoteToken(s, j)
				g.clients[k] = newLink(Provider{Kind: k, PrivateRecovery: true})
				g.held[token] = k
				lease := recoveryLease{mark: accessStamp{listener: "private"}, kind: k, route: s.route(), revision: s.recoveryRevision(g.clients[k].p), paused: j}
				g.recovery[token] = lease
				// With two jobs on a shared pool, protect an earlier native
				// pause or an explicit veto without blocking the other job.
				if tc == "manual-"+k {
					g.excluded[token] = true
				}
				if tc == "preexisting-"+k {
					delete(g.held, token)
					delete(g.recovery, token)
				}
				switch tc {
				case "old":
					delete(g.recovery, token)
				case "manual":
					g.excluded[token] = true
				case "unknown":
					j.Unknown = true
				case "processing":
					if i == 1 {
						s.Queue.Processing = true
					}
				case "blocked":
					s.Queue.Blocked = true
				case "replaced":
					j.Stamp = "changed"
				case "unverified":
					s.Queue.IncompleteIdentity = true
				case "incomplete-qb", "incomplete-sab":
					s.Queue.IncompleteIdentity = tc == "incomplete-"+k
				case "expiry":
					s.Drive.Good = now.Add(-time.Minute)
				case "binding":
					s.Drive.binding.Identity = "replacement"
				case "misroute":
					s.Drive.Pool = "other"
				case "limit":
					for n := range exclusionLimit {
						g.excluded[strconv.Itoa(n)] = true
					}
				}
				s.Queue.Jobs = []remoteJob{j}
				sources = append(sources, s)
			}
			g.decide(sources, now)
			now = now.Add(3 * time.Second)
			if tc != "expiry" {
				for i := range sources {
					sources[i].Drive.Good = now
				}
			}
			rows := g.decide(sources, now)
			n := 0
			for _, row := range rows {
				if strings.HasPrefix(tc, "incomplete-") && row.CanResume {
					t.Fatal("offered a restart with incomplete shared queue evidence", row.Kind)
				}
				if row.ready {
					if tc == "manual-"+row.Kind || tc == "preexisting-"+row.Kind {
						t.Fatal("selected a user-paused job", row.Kind)
					}
					n++
				}
			}
			want := 0
			if tc == "shared" || strings.HasPrefix(tc, "manual-") || strings.HasPrefix(tc, "preexisting-") {
				want = 1
			}
			if tc == "split" {
				want = 2
			}
			if n != want {
				t.Fatal("wrong number eligible", n, rows)
			}
			_, op := chooseAction(rows, "")
			if (op == "Auto resume") != (want > 0) {
				t.Fatal("unsafe dispatch", op)
			}
		})
	}
}
