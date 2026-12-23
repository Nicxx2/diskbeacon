package beacon

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestN04DriveReturnsFull(t *testing.T) {
	for _, seq := range [][]string{
		{"Unavailable", "Critical", "Critical", "Recovering", "Normal"},
		{"Unavailable", "Recovering", "Warning", "Warning", "Critical", "Recovering", "Critical", "Normal"},
		{"Unavailable", "Recovering", "Unavailable", "Recovering", "Normal"},
	} {
		dir := privateDir(t)
		s, e := openState(dir)
		if e != nil {
			t.Fatal(e)
		}
		x := newTarget(volume())
		var got string
		for i, state := range seq {
			if i == 1 {
				s.Close()
				s, e = openState(dir)
				if e != nil || s.load(x) != nil {
					t.Fatal("reload")
				}
			}
			now := time.Now().Add(time.Duration(i) * time.Minute)
			if s.observe(View{ID: x.v.ID, State: state, Good: now, Checked: now}) != nil {
				got += state + " "
			}
		}
		s.Close()
		want := "Unavailable Critical Normal "
		if len(seq) == 8 {
			want = "Unavailable Warning Critical Normal "
		} else if seq[2] == "Unavailable" {
			want = "Unavailable Normal "
		}
		if got != want {
			t.Errorf("%v alerts %q want %q", seq, got, want)
		}
	}
}

func TestA09ClientDisarmDropsHold(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, _ := fakeApp(t, f)
	defer a.Close()
	if a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}) != nil || a.tick(a.ctx, "") != nil || len(a.guard.held) != 1 {
		t.Fatal("missing initial hold")
	}
	if a.control(a.ctx, controlInput{Kind: "qb", Action: "monitor"}) != nil || len(a.guard.held) != 0 {
		t.Fatal("retained permission for previous session")
	}
}

func TestA09MissingJobDropsHold(t *testing.T) {
	now := time.Now()
	j := remoteJob{ID: "first", Stamp: "one", Paused: true, Eligible: true, Bytes: GB}
	q := controlSource{Mode: "automatic", Kind: "qb", Drive: newTarget(testDrive()).record(now, fixtureReading(90), "")}
	token := remoteToken(q, j)
	g := controller{held: map[string]string{token: q.Kind}}
	q.Queue.Jobs = []remoteJob{j}
	g.decide([]controlSource{q}, now)
	q.Queue.Jobs = nil
	g.decide([]controlSource{q}, now)
	if g.held[token] != "" {
		t.Fatal("a removed job can still claim its old hold")
	}
}

func TestA10MissingCredentialOnStartup(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, dir := fakeApp(t, f)
	cfg := a.cfg
	a.Close()
	if e := os.Rename(cfg.Providers[0].SecretFile, cfg.Providers[0].SecretFile+"-offline"); e != nil {
		t.Fatal(e)
	}
	b, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	if b.links[0].saved == "" {
		t.Fatal("a previously saved writer vanished from the shared budget")
	}
	if b.control(b.ctx, controlInput{Kind: "qb", Action: "automatic"}) == nil {
		t.Fatal("armed without credential")
	}
}

func TestA10SeparatePools(t *testing.T) {
	for _, tc := range []string{"separate", "alias", "unattested", "lost-mapping", "unseen"} {
		t.Run(tc, func(t *testing.T) {
			f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
			a, _ := fakeApp(t, f)
			defer a.Close()
			d := testDrive()
			d.Name = "Second"
			d.ID = "second"
			d.Path = "/test/other"
			d.Marker = "other"
			x := newTarget(d)
			a.targets = append(a.targets, x)
			r := fixtureReading(50)
			if tc != "alias" {
				r.Pool = "different"
			}
			x.record(a.now(), r, "")
			var down atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if down.Load() {
					w.WriteHeader(503)
					return
				}
				switch r.FormValue("mode") {
				case "queue":
					fmt.Fprint(w, `{"queue":{"version":"4.5.3","paused":false,"noofslots_total":0,"noofslots":0,"slots":[]}}`)
				case "get_config":
					if r.FormValue("section") == "categories" {
						fmt.Fprint(w, `{"config":{"categories":[{"name":"*","dir":""}]}}`)
						return
					}
					fmt.Fprint(w, `{"config":{"misc":{"download_dir":"/other/tmp","complete_dir":"/other/done","direct_unpack":0,"schedlines":[]}}}`)
				case "history":
					fmt.Fprint(w, `{"history":{"ppslots":0,"slots":[]}}`)
				default:
					t.Error("unexpected request")
				}
			}))
			defer srv.Close()
			peer := newLink(Provider{Kind: "sab", URL: srv.URL, Prefix: "/other", Volume: "second", BufferGB: 1, SecretFile: a.links[0].p.SecretFile})
			a.links = append(a.links, peer)
			for _, l := range a.links {
				l.p.Independent = tc != "unattested"
				_, fp, e := l.secret()
				if e != nil {
					t.Fatal(e)
				}
				l.saved = fp
			}
			if e := a.control(a.ctx, controlInput{Kind: "qb", Action: "preview"}); e != nil {
				t.Fatal(e)
			}
			if tc != "unseen" {
				if e := a.tick(a.ctx, ""); e != nil {
					t.Fatal(e)
				}
			}
			down.Store(true)
			if tc == "lost-mapping" {
				x.record(a.now(), Reading{}, "Expected mount missing")
			}
			if e := a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}); e != nil {
				t.Fatal(e)
			}
			a.tick(a.ctx, "")
			if tc == "separate" {
				if f.writes.Load() != 1 {
					t.Fatal("unrelated device outage suppressed a protective hold")
				}
			} else if f.writes.Load() != 0 {
				t.Fatal("ignored a potentially shared writer")
			}
		})
	}
}

func TestA11WaitingRecovery(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, dir := fakeApp(t, f)
	cfg := a.cfg
	arm := controlInput{Kind: "qb", Action: "automatic"}
	in := controlInput{Kind: "qb", Action: "stage", Name: "fixture.torrent", File: syntheticTorrent("secret-title", 50_000_000)}
	if a.control(a.ctx, arm) != nil || a.control(a.ctx, in) != nil {
		t.Fatal("stage")
	}
	token := a.guard.waiting[0].Token
	a.Close()
	reopen := func() *App {
		b, err := New(cfg, dir, "", "test")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := reopen()
	defer func() {
		if b != nil {
			b.Close()
		}
	}()
	// The private database holds a receipt only. No path, title, payload or
	// automatic permission may survive the restart.
	data, err := os.ReadFile(filepath.Join(dir, "diskbeacon.db"))
	if err != nil || bytes.Contains(data, []byte("secret-title")) || bytes.Contains(data, []byte("pieces")) || bytes.Contains(data, []byte("fixture.torrent")) {
		t.Fatal("private submission leaked")
	}
	g := b.guard.current.Load()
	if len(g.Modes) != 0 || len(b.guard.waiting) != 0 || f.writes.Load() != 0 || len(g.Rows) != 1 || g.Rows[0].Token != token || g.Rows[0].Decision != "Needs file" {
		t.Fatal("missing inert queue receipt after restart")
	}
	in.Token = token
	if b.control(b.ctx, in) == nil {
		t.Fatal("restored without arming")
	}
	if b.control(b.ctx, arm) != nil {
		t.Fatal("arm")
	}
	wrong := in
	wrong.File = syntheticTorrent("different", 50_000_000)
	if b.control(b.ctx, wrong) == nil {
		t.Fatal("incorrect file attached")
	}
	if b.control(b.ctx, in) != nil || len(b.guard.waiting) != 1 || b.control(b.ctx, in) == nil {
		t.Fatal("reattach or duplicate")
	}
	if b.control(b.ctx, controlInput{Action: "cancel", Token: token}) != nil {
		t.Fatal("cancel")
	}
	b.Close()
	b = nil
	c := reopen()
	defer c.Close()
	if len(c.guard.current.Load().Rows) != 0 || c.control(c.ctx, arm) != nil || c.control(c.ctx, in) == nil {
		t.Fatal("cancelled receipt replayed")
	}
}

func TestA11QueueStorageFailure(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, _ := fakeApp(t, f)
	defer a.Close()
	if a.control(a.ctx, controlInput{Kind: "qb", Action: "automatic"}) != nil {
		t.Fatal("arm")
	}
	if _, err := a.state.db.Exec("PRAGMA query_only=ON"); err != nil {
		t.Fatal(err)
	}
	in := controlInput{Kind: "qb", Action: "stage", Name: "test.torrent", File: syntheticTorrent("sample", 1000)}
	if a.control(a.ctx, in) == nil || len(a.guard.waiting) != 0 || f.writes.Load() != 0 {
		t.Fatal("accepted undurable submission")
	}
}

// The child exits as soon as the isolated receiver sees the single add
// request, without a response, a deferred Close or an orderly SQL shutdown.
func TestA12CrashAtDispatch(t *testing.T) {
	const key = "DISKBEACON_TEST_CRASH_STATE"
	if directory := os.Getenv(key); directory != "" {
		f := &fakeTorrent{version: "v5.0.4", state: "stoppedDL"}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v2/torrents/add" {
				os.Exit(43)
			}
			f.serve(w, r)
		}))
		defer srv.Close()
		path := filepath.Join(directory, "lab")
		if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
		cfg := Config{Server: "fixture", Volumes: []Volume{testDrive()}, Providers: []Provider{{Kind: "qb", Username: "fixture", URL: srv.URL, Volume: "pool", Prefix: "/data", SecretFile: path, BufferGB: 1}}}
		a, e := New(cfg, directory, "", "test")
		if e != nil {
			t.Fatal(e)
		}
		defer a.Close()
		fixturePreflight(a)
		for _, op := range []string{"test", "save"} {
			if e = a.links[0].action(a.ctx, a.state, "fixture", op); e != nil {
				t.Fatal(e)
			}
		}
		now := time.Now()
		a.now = func() time.Time { return now }
		for _, in := range []controlInput{
			{Kind: "qb", Action: "automatic"},
			{Kind: "qb", Action: "stage", Name: "first.torrent", File: syntheticTorrent("first", 1234567)},
			{Kind: "qb", Action: "stage", Name: "second.torrent", File: syntheticTorrent("second", 55555)},
		} {
			if e = a.control(a.ctx, in); e != nil {
				t.Fatal(e)
			}
		}
		for range 2 {
			now = now.Add(3 * time.Second)
			a.targets[0].record(now, fixtureReading(25), "")
			if e = a.tick(a.ctx, ""); e != nil {
				t.Fatal(e)
			}
		}
		t.Fatal("crash point not reached")
	}
	directory := privateDir(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestA12CrashAtDispatch$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), key+"="+directory)
	output, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 43 {
		t.Fatalf("expected abrupt exit: %v %s", err, output)
	}
	s, e := openState(directory)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	var ok string
	if s.db.QueryRow("PRAGMA integrity_check").Scan(&ok) != nil || ok != "ok" {
		t.Fatal("state damaged")
	}
	g, e := newController(s)
	if e != nil || !g.locked() || len(g.mode) > 0 || len(g.waiting) != 0 || len(g.history) != 1 || g.history[0].Result != "Pending" || g.history[0].Action != "Submit" {
		t.Fatal("unsafe recovery", e)
	}
	if len(g.receipts) != 1 || g.receipts[0].Bytes != 55555 || g.receipts[0].Token == g.history[0].Token {
		t.Fatal("uncertain item replayable or unrelated receipt lost")
	}
}

func TestS11MarkedRestart(t *testing.T) {
	dir := privateDir(t)
	s, e := openState(dir)
	if e != nil {
		t.Fatal(e)
	}
	x := newTarget(testDrive())
	if e = s.load(x); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	s.observe(x.record(now, fixtureReading(40), ""))
	s.Close()
	s, e = openState(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	y := newTarget(testDrive())
	if e = s.load(y); e != nil {
		t.Fatal(e)
	}
	changed := fixtureReading(40)
	changed.Identity = "replacement"
	changed.Pool = "different"
	if v := y.record(now.Add(time.Minute), changed, ""); v.State != "Unavailable" {
		t.Fatal("accepted a replacement across restart")
	}
}

func TestA13DetachBetweenPollAndCommand(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, _ := fakeApp(t, f)
	var reads atomic.Int32
	a.read = func(v Volume) (Reading, string) {
		if reads.Add(1) == 1 {
			return fixtureReading(5), ""
		}
		return Reading{}, "Expected mount missing"
	}
	a.preflight = a.refreshPool
	a.Start()
	defer a.Close()
	deadline := time.Now().Add(3 * time.Second)
	for reads.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if e := a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}); e != nil {
		t.Fatal(e)
	}
	for f.writes.Load() == 0 && a.targets[0].view(a.now()).State != "Unavailable" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if f.writes.Load() != 0 || reads.Load() < 2 || a.targets[0].view(a.now()).State != "Unavailable" {
		t.Fatal("command used cached capacity after detach", f.writes.Load(), reads.Load())
	}
}

func TestS11MountRecreation(t *testing.T) {
	dir := privateDir(t)
	cfg := Config{Server: "fixture", Volumes: []Volume{testDrive()}}
	now := time.Now()
	for _, tc := range []struct{ id, proof, want string }{
		{"first", "same", "Normal"}, {"recreated", "same", "Normal"}, {"substituted", "other", "Unavailable"}, {"restored", "same", "Recovering"},
	} {
		a, e := New(cfg, dir, "", "test")
		if e != nil {
			t.Fatal(e)
		}
		r := fixtureReading(80)
		r.Identity = tc.id
		r.Binding = digest(tc.proof)
		v := a.targets[0].record(now, r, "")
		a.state.observe(v)
		a.Close()
		if v.State != tc.want {
			t.Fatalf("%s got %s want %s", tc.id, v.State, tc.want)
		}
		now = now.Add(3 * time.Second)
	}
}

func TestD06SQLiteFull(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, dir := fakeApp(t, f)
	cfg := a.cfg
	if e := a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}); e != nil {
		t.Fatal(e)
	}
	// Restrict only this disposable SQLite database, never fill a host filesystem.
	var pages, limit int
	if a.state.db.QueryRow("PRAGMA page_count").Scan(&pages) != nil || a.state.db.QueryRow(fmt.Sprintf("PRAGMA max_page_count=%d", pages)).Scan(&limit) != nil || limit != pages {
		t.Fatal("failed to set isolated page limit")
	}
	for i := range 90 {
		a.guard.history = append(a.guard.history, actionEntry{ID: fmt.Sprint(i), Token: digest(i), Action: "Pause", Result: "Confirmed", Reason: strings.Repeat("x", 300)})
	}
	if a.tick(a.ctx, "") == nil || f.writes.Load() != 0 || !a.state.degraded || len(a.guard.mode) > 0 {
		t.Fatal("failed journal did not disarm")
	}
	a.Close()
	b, err := New(cfg, dir, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.state.degraded || b.guard.locked() || len(b.guard.mode) > 0 || len(b.guard.history) > 0 {
		t.Fatal("failed transaction leaked into the next session")
	}
}

func TestA14UnknownDestination(t *testing.T) {
	now := time.Now()
	x := newTarget(testDrive())
	q := controlSource{Client: "a", Kind: "qb", Mode: "automatic", Drive: x.record(now, fixtureReading(80), "")}
	q.Queue.Jobs = []remoteJob{{ID: "elsewhere", Name: "external", Active: true, Unknown: true}}
	s := controlSource{Client: "b", Kind: "sab", Mode: "automatic", Drive: q.Drive}
	s.Drive.Pool = "other"
	g := controller{waiting: []*submission{{Kind: "sab", Name: "new", Client: "b", Token: digest(1), Bytes: GB}}}
	for range 3 {
		now = now.Add(3 * time.Second)
		q.Drive.Good = now
		s.Drive.Good = now
		if _, op := chooseAction(g.decide([]controlSource{q, s}, now), ""); op != "" {
			t.Fatal("unmapped writer may use the other drive")
		}
	}
}

func TestA11MalformedReceipt(t *testing.T) {
	s, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	valid := receipt{Kind: "qb", Token: digest(1), Client: digest(2), At: time.Now(), Bytes: 20}
	for _, items := range [][]receipt{{{}}, {valid, valid}, make([]receipt, 33)} {
		if s.save(receiptKey, items) != nil {
			t.Fatal("fixture save")
		}
		if _, e := newController(s); e == nil {
			t.Fatal("corrupt recovery record accepted")
		}
	}
}
