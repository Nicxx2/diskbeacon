package beacon

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func scratchDrive() Volume {
	v := testDrive()
	v.ID, v.Name, v.Path, v.Marker = "work", "Staging", "/pool/work", "stage"
	return v
}

func TestA15ProjectionKeepsEveryDrive(t *testing.T) {
	a, _ := fakeApp(t, &fakeTorrent{version: "v5.0.4", state: "stalledDL"})
	defer a.Close()
	a.targets[0] = newTarget(testDrive())
	a.targets[0].record(a.now(), fixtureReading(100), "")
	x := newTarget(scratchDrive())
	a.targets = append(a.targets, x)
	l := a.links[0]
	l.status, l.last = "Monitor only", a.now()
	l.jobs = []Job{{Client: "qb", Active: true, Need: map[string]uint64{"pool": 60 * GB, "work": 35 * GB}}}
	for _, pool := range []string{"device", "separate"} {
		x = newTarget(scratchDrive())
		a.targets[1] = x
		reading := fixtureReading(100)
		reading.Pool = pool
		if pool == "separate" {
			reading.Available = 30 * GB
		}
		x.record(a.now(), reading, "")
		if p := a.dashboard().Projection; p == nil || p.Jobs[0].Decision != "hold" {
			t.Fatalf("lost staging demand on %s: %+v", pool, p)
		}
	}
	l.last = a.now().Add(-2 * time.Minute)
	if a.dashboard().Projection != nil {
		t.Fatal("projected stale queue")
	}
}

func TestA16SplitConfig(t *testing.T) {
	b, e := os.ReadFile("../../protection.split.example.json")
	if e != nil {
		t.Fatal(e)
	}
	load := func() Config {
		var c Config
		if e := json.Unmarshal(b, &c); e != nil {
			t.Fatal(e)
		}
		return c
	}
	c := load()
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
	c.Providers[1].RepairGB, c.Providers[1].UnpackGB = 1, 2
	c.Providers[0].TempVolume = c.Providers[0].Volume
	if e := c.Validate(); e != nil {
		t.Fatal("same pool with distinct paths", e)
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.Providers[0].TempVolume = "" },
		func(c *Config) { c.Providers[0].TempVolume = "other" },
		func(c *Config) { c.Providers[0].TempPrefix = "" },
		func(c *Config) { c.Providers[0].TempPrefix = "/downloads/tmp" },
		func(c *Config) { c.Providers[0].TempPrefix = "/" },
		func(c *Config) { c.Providers[0].TempPrefix = "/stage/../tmp" },
		func(c *Config) { c.Providers[0].TempPrefix = "/stage\n" },
		func(c *Config) { c.Providers[0].BufferGB = 0 },
		func(c *Config) { c.Volumes[1].Marker = "" },
		func(c *Config) { c.Volumes[1].RequireMount = false },
		func(c *Config) { c.Providers[0].RepairGB = 1 },
		func(c *Config) { c.Providers[1].UnpackGB = 2 },
		func(c *Config) { c.Providers[1].RepairGB = 1_000_001 },
	} {
		c = load()
		change(&c)
		if c.Validate() == nil {
			t.Fatal("unsafe configuration", c.Providers)
		}
	}
}

func splitSource(now time.Time, kind string, freeTemp, freeFinal uint64) controlSource {
	temp := newTarget(scratchDrive()).record(now, fixtureReading(freeTemp), "")
	temp.Pool = "stage"
	return controlSource{Kind: kind, Client: kind, Drive: newTarget(testDrive()).record(now, fixtureReading(freeFinal), ""), Temp: &temp, Buffer: 2 * GB, Mode: "automatic"}
}

func queued(kind, name string, n uint64) *submission {
	return &submission{Kind: kind, Client: kind, Name: name, Bytes: n, Token: digest(kind, name)}
}

func TestA38IncompleteQueue(t *testing.T) {
	for _, kind := range []string{"qb", "sab"} {
		for _, placement := range []string{"same", "shared", "independent"} {
			t.Run(kind+"/"+placement, func(t *testing.T) {
				now := time.Now()
				target := kind
				if placement != "same" {
					target = map[string]string{"qb": "sab", "sab": "qb"}[kind]
				}
				g := controller{waiting: []*submission{queued(target, "incoming", 2*GB)}}
				s := splitSource(now, kind, 50, 50)
				s.Queue.Jobs = []remoteJob{{ID: "other", Name: "another", Paused: true}}
				sources := []controlSource{s}
				readyAt := 4
				if placement != "same" {
					peer := splitSource(now, target, 50, 50)
					if placement == "independent" {
						peer.Drive.Pool, peer.Temp.Pool = "other", "other-temp"
						readyAt = 1
					}
					sources = append(sources, peer)
				}
				// Start a good window, interrupt it twice, then require a fresh window.
				for i := 0; i <= readyAt; i++ {
					q := &sources[0].Queue
					q.IncompleteIdentity = i == 1 || i == 2
					q.Jobs[0].Name = "another"
					if q.IncompleteIdentity {
						q.Jobs[0].Name = ""
					}
					for n := range sources {
						sources[n].Drive.Good, sources[n].Temp.Good = now, now
					}
					rows := g.decide(sources, now)
					if action, op := chooseAction(rows, ""); i < readyAt && op != "" || i == readyAt && (op != "Submit" || action.Kind != target) {
						t.Fatalf("unexpected action at observation %d: %q for %q", i, op, action.Kind)
					}
					now = now.Add(3 * time.Second)
				}
			})
		}
	}
}

func TestA17SplitReservations(t *testing.T) {
	now := time.Now()
	for _, tc := range []string{"exact", "final", "temp", "shared", "alias", "preview", "excluded", "manual", "blocked", "stale", "pinned", "recovery", "processing", "unknown", "oversize", "dwell", "missing", "disjoint", "critical", "same drive", "different finals"} {
		t.Run(tc, func(t *testing.T) {
			q := splitSource(now, "qb", 42, 72)
			s := splitSource(now, "sab", 42, 72)
			g := controller{held: map[string]string{}, excluded: map[string]bool{}}
			other := remoteJob{ID: "first", Name: "first", Eligible: true, Active: true, TempBytes: 10 * GB, FinalBytes: 40 * GB, Bytes: 50 * GB}
			q.Queue.Jobs = []remoteJob{other}
			next := queued("sab", "second", 40*GB)
			g.waiting = []*submission{next}
			want := "Submit"
			switch tc {
			case "final":
				q.Drive.Available--
				want = ""
			case "temp":
				s.Temp.Available--
				want = ""
			case "shared":
				s.Buffer++
				want = ""
			case "alias":
				q.Temp.Pool = q.Drive.Pool
				s.Temp.Pool = s.Drive.Pool
				want = "Pause"
			case "same drive":
				q.Temp.Pool = q.Drive.Pool
				s.Temp.Pool = s.Drive.Pool
				q.Temp.Available = 102 * GB
				s.Temp.Available = 102 * GB
				q.Drive.Available = 102 * GB
				s.Drive.Available = 102 * GB
			case "preview":
				q.Mode = "preview"
				q.Drive.Available = 30 * GB
				want = ""
			case "excluded":
				g.excluded[remoteToken(q, other)] = true
				s.Temp.Available--
				want = ""
			case "manual":
				q.Queue.Jobs[0].Paused = true
				q.Queue.Jobs[0].Active = false
			case "blocked":
				q.Queue.Blocked = true
				want = ""
			case "stale":
				s.Temp.State = "Stale"
				want = ""
			case "pinned":
				s.Temp.Pinned = true
				want = ""
			case "recovery":
				s.Temp.State = "Recovering"
				want = ""
			case "processing":
				q.Queue.Processing = true
				want = ""
			case "unknown":
				q.Queue.Jobs[0].Unknown = true
				want = ""
			case "oversize":
				g.waiting = append([]*submission{queued("qb", "oversized", 31*GB)}, next)
			case "dwell":
				s.Temp.Rules.Dwell = 10
				want = ""
			case "missing":
				s.Temp.Pool = ""
				want = ""
			case "critical":
				q.Temp.State = "Critical"
				want = "Pause"
			case "disjoint":
				q.Temp.Pool = "other"
				q.Drive.Pool = "separate"
				q.Temp.State = "Stale"
			case "different finals":
				s.Drive.Pool = "separate"
				q.Temp.Available--
				want = ""
			}
			sources := []controlSource{q, s}
			g.decide(sources, now)
			later := now.Add(3 * time.Second)
			for i := range sources {
				sources[i].Drive.Good = later
				sources[i].Temp.Good = later
			}
			rows := g.decide(sources, later)
			action, op := chooseAction(rows, "")
			if op != want || op == "Submit" && action.Token != next.Token {
				t.Fatalf("expected %q got %q: %+v", want, op, rows)
			}
			if tc == "exact" && (len(action.Parts) != 2 || action.Parts[0].Available != 20*GB || action.Parts[1].Available != 20*GB) {
				t.Fatal("wrong per-drive budgets", action)
			}
			if tc == "same drive" && (len(action.Parts) != 1 || action.Parts[0].Need != 40*GB || action.Available != 40*GB) {
				t.Fatal("alias accounting", action)
			}
			if tc == "manual" && len(rows) != 1 {
				t.Fatal("native pause managed", rows)
			}
			if tc == "preview" && rows[0].Decision != "Would hold" {
				t.Fatal(rows)
			}
		})
	}
}

func TestA18ProcessingLimits(t *testing.T) {
	p := Provider{RepairGB: 3, UnpackGB: 12}
	for _, tc := range []struct {
		mode      string
		work, out uint64
		ok        bool
	}{
		{"0", 1, 15, true}, {"1", 4, 15, true}, {"2", 4, 27, true}, {"3", 0, 0, false}, {"", 0, 0, false}, {"99", 0, 0, false},
	} {
		a, b, ok := p.sabDemand(tc.mode, GB, 15*GB)
		if a != tc.work*GB || b != tc.out*GB || ok != tc.ok {
			t.Fatal(tc, a, b, ok)
		}
	}
	for _, n := range []uint64{math.MaxUint64, math.MaxUint64 / 2} {
		if _, _, ok := p.sabDemand("2", n, n); ok {
			t.Fatal("overflow accepted")
		}
	}
	p.UnpackGB = 0
	if _, _, ok := p.sabDemand("2", 1, 1); ok {
		t.Fatal("unspecified expansion treated as zero")
	}
}

func TestA19FairAdmissions(t *testing.T) {
	now := time.Now()
	q := splitSource(now, "qb", 52, 62)
	s := splitSource(now, "sab", 52, 62)
	q.Queue.Jobs = []remoteJob{{ID: "a", Active: true, TempBytes: 20 * GB, FinalBytes: 20 * GB, Bytes: 40 * GB}}
	old := queued("qb", "large", 30*GB)
	small := queued("sab", "small", 4*GB)
	g := controller{waiting: []*submission{old, small}}
	step := func(elapsed time.Duration) []protectionRow {
		now = now.Add(elapsed)
		q.Drive.Good, q.Temp.Good, s.Drive.Good, s.Temp.Good = now, now, now, now
		return g.decide([]controlSource{q, s}, now)
	}
	for range 20 {
		step(3 * time.Second)
	}
	if len(g.deferred) != 0 {
		t.Fatal("counted polls as admissions")
	}
	for i := range 3 {
		r, op := chooseAction(step(3*time.Second), "")
		if op != "Submit" || r.Token != small.Token || len(r.passed) != 1 {
			t.Fatal(op, r)
		}
		g.admitted(r, now)
		small = queued("sab", fmt.Sprint("new", i), 4*GB)
		g.waiting[1] = small
		if i < 2 {
			step(time.Second)
		}
	}
	rows := step(3 * time.Second)
	if r, op := chooseAction(rows, ""); op != "" || !strings.Contains(rows[2].Reason, "older") {
		t.Fatal("younger work overtook older job", r, op, rows)
	}
	s.Temp.Pool = "different"
	step(3 * time.Second)
	if r, op := chooseAction(step(3*time.Second), ""); op != "Submit" || r.Token != small.Token {
		t.Fatal("unrelated pool stalled", r, op)
	}
	s.Temp.Pool = "stage"
	step(time.Second)
	step(2 * time.Minute)
	if r, op := chooseAction(step(3*time.Second), ""); op != "Submit" || r.Token != small.Token {
		t.Fatal("starvation guard did not expire", r, op)
	}
	q.Queue.Jobs = nil
	step(time.Second)
	if r, op := chooseAction(step(3*time.Second), ""); op != "Submit" || r.Token != old.Token {
		t.Fatal("older fit lost priority", r, op)
	}
}

func TestA20SplitTorrent(t *testing.T) {
	for _, tc := range []string{"partial", "fast", "missing", "wrong", "automatic", "version", "prefs", "total", "overflow", "force", "stopped", "seed", "missing-name", "understated"} {
		t.Run(tc, func(t *testing.T) {
			f := fakeTorrent{version: "v5.1.4"}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/app/webapiVersion":
					if tc == "version" {
						fmt.Fprint(w, "2.11.2")
					} else {
						fmt.Fprint(w, "2.11.4")
					}
				case "/api/v2/app/preferences":
					json.NewEncoder(w).Encode(map[string]any{"temp_path_enabled": tc != "prefs", "temp_path": "/stage", "scheduler_enabled": false})
				case "/api/v2/torrents/info":
					job := map[string]any{"hash": strings.Repeat("a", 40), "added_on": 123, "name": "fixture", "save_path": "/data", "download_path": "/stage/tmp", "auto_tmm": tc == "automatic", "has_metadata": true, "force_start": tc == "force", "amount_left": GB, "size": 8 * GB, "total_size": 12 * GB, "completed": 7 * GB, "dlspeed": 0, "state": "downloading"}
					switch tc {
					case "fast":
						job["dlspeed"] = 100_000_000
					case "missing":
						delete(job, "download_path")
					case "missing-name":
						delete(job, "name")
					case "understated":
						job["completed"] = GB
					case "wrong":
						job["download_path"] = "/stage-two"
					case "total":
						job["total_size"] = 5 * GB
					case "overflow":
						job["total_size"] = uint64(math.MaxUint64)
					case "stopped":
						job["state"] = "stoppedDL"
					case "seed":
						job["state"] = "uploading"
					}
					json.NewEncoder(w).Encode([]any{job})
				default:
					f.serve(w, r)
				}
			}))
			defer srv.Close()
			l := newLink(Provider{Kind: "qb", URL: srv.URL, Username: "test", Volume: "pool", TempVolume: "work", Prefix: "/data", TempPrefix: "/stage"})
			v, e := l.qbControl(context.Background(), "synthetic")
			if tc == "version" || tc == "prefs" {
				if e != unsupported {
					t.Fatal("unverified client", e)
				}
				return
			}
			if e != nil || len(v.Jobs) != 1 {
				t.Fatal(e)
			}
			j := v.Jobs[0]
			switch tc {
			case "missing-name":
				if !v.IncompleteIdentity || !j.Active || j.Eligible || j.Bytes != 13*GB {
					t.Fatal("incomplete identity must retain reservations without granting control")
				}
			case "seed":
				if j.Eligible || j.Active || j.Paused {
					t.Fatal(j)
				}
			case "stopped":
				if j.Active || !j.Paused {
					t.Fatal(j)
				}
			case "fast", "force":
				if j.Eligible || j.Unknown {
					t.Fatal(j)
				}
			case "partial":
				if j.Unknown || !j.Eligible || j.TempBytes != GB || j.FinalBytes != 12*GB || j.Bytes != 13*GB {
					t.Fatal(j)
				}
			default:
				if !j.Unknown || j.Eligible {
					t.Fatal(j)
				}
			}
		})
	}
}

func TestA21EveryMountRequired(t *testing.T) {
	now := time.Now()
	s := splitSource(now, "sab", 30, 5)
	s.Temp.State = "Stale"
	s.Queue.Jobs = []remoteJob{{ID: "processing", Active: true, Eligible: true, Unknown: true}}
	g := controller{}
	rows := g.decide([]controlSource{s}, now)
	if _, op := chooseAction(rows, ""); op != "" || len(rows) != 1 || rows[0].Decision != "Review" {
		t.Fatal("unverified staging still permitted a command", op, rows)
	}
	a := App{now: func() time.Time { return now }, targets: []*target{newTarget(testDrive()), newTarget(scratchDrive())}}
	s.Drive = a.targets[0].record(now, fixtureReading(90), "")
	temp := fixtureReading(60)
	temp.Pool = "other"
	*s.Temp = a.targets[1].record(now, temp, "")
	item := queued("sab", "test", 12*GB)
	r := protectionRow{Need: item.Bytes, Waiting: true, file: item}
	r.assign(s)
	if !a.routeCurrent([]controlSource{s}, r) {
		t.Fatal("valid route rejected")
	}
	a.targets[1].record(now.Add(time.Millisecond), Reading{}, "mount gone")
	if a.routeCurrent([]controlSource{s}, r) {
		t.Fatal("temporary mount vanished during commit")
	}
	peer := splitSource(now, "qb", 30, 50)
	peer.Drive.Pool = "independent"
	peer.Temp.Pool = s.Temp.Pool
	if !s.shares(peer) {
		t.Fatal("shared staging lost outage protection")
	}
	peer.Temp.Pool = s.Drive.Pool
	if !s.shares(peer) {
		t.Fatal("another client's final drive misclassified")
	}
	peer.Temp.Pool = "separate"
	if s.shares(peer) {
		t.Fatal("separate routes overlap")
	}
}

func TestA22ChangedRouteRestartsDwell(t *testing.T) {
	now := time.Now()
	s := splitSource(now, "qb", 80, 80)
	f := queued("qb", "pending", 20*GB)
	g := controller{waiting: []*submission{f}}
	step := func(want string) {
		t.Helper()
		s.Temp.Good, s.Drive.Good = now, now
		rows := g.decide([]controlSource{s}, now)
		if _, op := chooseAction(rows, ""); op != want {
			t.Fatalf("expected %q, got %q", want, op)
		}
		now = now.Add(3 * time.Second)
	}
	step("")
	s.Temp.Pool = "rebound"
	step("")
	step("Submit")
	s.Drive.Pool = "rebound"
	step("")
	step("Submit")
}

func TestA24ProcessingRecovery(t *testing.T) {
	now := time.Now()
	for _, shared := range []bool{false, true} {
		q := splitSource(now, "qb", 80, 80)
		s := splitSource(now, "sab", 80, 80)
		if !shared {
			s.Drive.Pool = "final-other"
			s.Temp.Pool = "work-other"
		}
		paused := remoteJob{ID: "prior", Paused: true, Eligible: true, Bytes: 2 * GB, TempBytes: GB, FinalBytes: GB}
		q.Queue.Jobs = []remoteJob{paused}
		token := remoteToken(q, paused)
		g := controller{held: map[string]string{token: q.Kind}, waiting: []*submission{
			queued("qb", "next", GB), queued("sab", "more", 2*GB),
		}}
		step := func(processing, ready bool) {
			t.Helper()
			now = now.Add(3 * time.Second)
			s.Queue.Processing = processing
			q.Temp.Good, q.Drive.Good, s.Temp.Good, s.Drive.Good = now, now, now, now
			rows := g.decide([]controlSource{q, s}, now)
			if len(rows) != 3 {
				t.Fatal("missing job", rows)
			}
			for _, r := range rows {
				if processing && !strings.Contains(r.Reason, "SABnzbd") {
					t.Fatal("missing processing explanation", r.Reason)
				}
				if r.Waiting && (r.Decision == "Admit") != ready || !r.Waiting && r.CanResume != ready {
					t.Fatal("unexpected recovery", r)
				}
			}
			if processing && len(g.stable) != 0 {
				t.Fatal("carried recovery through processing")
			}
			if _, op := chooseAction(rows, token); (op == "Resume") != ready {
				t.Fatal("manual eligibility", op)
			}
		}
		step(false, false)
		step(false, true)
		step(true, false)
		step(true, false)
		step(false, false)
		step(false, true)
	}
}

func TestA25DelayedInitialCheck(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/torrents/info" && f.observations.Load() < 5 {
			f.observations.Add(1)
			fmt.Fprintf(w, "[{\"hash\":%q,\"name\":\"test\",\"state\":\"checkingDL\",\"added_on\":123}]", strings.Repeat("a", 40))
			return
		}
		f.serve(w, r)
	}))
	defer server.Close()
	l := newLink(Provider{Kind: "qb", Username: "test", URL: server.URL, Prefix: "/data"})
	j, err := l.confirm(context.Background(), "synthetic", strings.Repeat("a", 40), "", true)
	if err != nil || j.Unknown || !j.Active || f.observations.Load() != 6 || f.writes.Load() != 0 {
		t.Fatal("did not confirm after initial file check", err, f.observations.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = l.confirm(ctx, "synthetic", j.ID, "", true); err == nil || f.writes.Load() != 0 {
		t.Fatal("cancelled verification escaped")
	}
	// The longer window is never granted to transitions on existing jobs,
	// other hashes, or submissions already observed as seeders.
	for _, tc := range []struct{ state, id, stamp string }{
		{"checkingDL", j.ID, j.Stamp},
		{"checkingResumeData", strings.Repeat("b", 40), ""},
		{"stalledUP", j.ID, ""},
	} {
		t.Run(tc.state, func(t *testing.T) {
			peer := &fakeTorrent{version: "v5.0.4", state: tc.state}
			server := httptest.NewServer(http.HandlerFunc(peer.serve))
			defer server.Close()
			client := newLink(Provider{Kind: "qb", Username: "test", URL: server.URL, Prefix: "/data"})
			if _, err := client.confirm(context.Background(), "synthetic", tc.id, tc.stamp, true); err == nil || peer.observations.Load() != 5 || peer.writes.Load() != 0 {
				t.Fatal("unsafe extension", tc.state, peer.observations.Load())
			}
		})
	}
}
