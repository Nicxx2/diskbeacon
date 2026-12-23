package beacon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestA05HTTPControl(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, dir := fakeApp(t, f)
	cfg := a.cfg
	a.sessions.tokens["ok"] = time.Now().Add(time.Hour)
	post := func(path string, in controlInput, session, origin string, want int) {
		t.Helper()
		b, _ := json.Marshal(in)
		r := httptest.NewRequest("POST", "/api/"+path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "db_session", Value: session})
		r.Header.Set("X-DiskBeacon", "1")
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	stage := controlInput{Kind: "qb", Action: "stage", Name: "linux.torrent", File: syntheticTorrent("test-linux", 1000000)}
	arm := controlInput{Kind: "qb", Action: "automatic"}
	post("control", arm, "", "", 401)
	post("stage", stage, "", "", 401)
	post("control", arm, "ok", "https://unrelated.invalid", 403)
	post("stage", stage, "ok", "", 409)
	post("control", arm, "ok", "", 200)
	post("stage", stage, "ok", "", 200)
	post("stage", stage, "ok", "", 409)
	post("control", stage, "ok", "", 400)
	if e := a.tick(a.ctx, ""); e != nil {
		t.Fatal(e)
	}
	if len(a.guard.waiting) != 1 || f.writes.Load() != 1 {
		t.Fatal("unexpected submission")
	}
	d, _ := json.Marshal(a.dashboard())
	if strings.Contains(string(d), a.links[0].saved) || strings.Contains(string(d), "synthetic") || strings.Contains(string(d), "pieces") {
		t.Fatal("private data exposed")
	}
	post("control", controlInput{Action: "disable"}, "ok", "", 200)
	if len(a.guard.waiting) != 0 || len(a.guard.mode) > 0 {
		t.Fatal("disable failed")
	}
	post("control", arm, "ok", "", 200)
	post("stage", stage, "ok", "", 200)
	a.Close()
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if a.links[0].saved == "" || len(a.guard.waiting) != 0 || len(a.guard.mode) != 0 || len(a.guard.held) != 0 || len(a.guard.history) != 1 {
		t.Fatal("startup failed to separate monitoring, intent and authority")
	}
	// A28. A stale browser cannot clear the list, even after restart.
	seedExclusions(t, a, 4096)
	prune := controlInput{Action: "prune"}
	post("control", prune, "ok", "", 401)
	a.sessions.tokens["new"] = time.Now().Add(time.Hour)
	post("control", prune, "new", "https://unrelated.invalid", 403)
	post("stage", prune, "new", "", 400)
	if !a.dashboard().Protection.ExclusionsFull || len(a.guard.excluded) != 4096 {
		t.Fatal("unauthorised cleanup changed the list")
	}
	post("control", prune, "new", "", 200)
	post("control", prune, "new", "", 409)
	if a.dashboard().Protection.ExclusionsFull || len(a.guard.excluded) != 0 || len(a.guard.receipts) != 1 ||
		len(a.guard.history) != 1 || len(a.guard.mode) != 0 || f.writes.Load() != 1 {
		t.Fatal("cleanup changed unrelated state or sent a client command")
	}
}

func TestA01ManualOverride(t *testing.T) {
	now := time.Now()
	v := newTarget(testDrive()).record(now, fixtureReading(5), "")
	j := remoteJob{ID: "one", Stamp: "instance", Name: "manual", Active: true, Eligible: true, Bytes: GB}
	s := controlSource{Mode: "automatic", Kind: "qb", Drive: v, Queue: clientView{Jobs: []remoteJob{j}}}
	id := remoteToken(s, j)
	g := controller{held: map[string]string{id: "qb"}, excluded: map[string]bool{}}
	r := g.decide([]controlSource{s}, now)
	if len(r) != 1 || r[0].Decision != "Review" || !g.excluded[id] || g.held[id] != "" {
		t.Fatal("manual restart overridden")
	}
	s.Queue.Jobs[0].Stamp = "new incarnation"
	s.Queue.Jobs[0].Paused = true
	s.Queue.Jobs[0].Active = false
	if len(g.decide([]controlSource{s}, now)) != 0 {
		t.Fatal("adopted a manually paused job")
	}
}
func TestA05Mapping(t *testing.T) {
	if example, err := ReadConfig("../../protection.example.json"); err != nil || len(example.Providers) != 2 || example.Providers[0].BufferGB < 1 || example.Providers[1].BufferGB < 1 {
		t.Fatalf("invalid paired example profile: %v", err)
	}
	p := Provider{Kind: "qb", URL: "http://127.0.0.1:1234", Username: "fixture", SecretFile: "/run/key", BufferGB: 5, Prefix: "/data", Volume: "pool"}
	c := Config{Server: "server", Volumes: []Volume{testDrive()}, Providers: []Provider{p}}
	if c.Validate() != nil {
		t.Fatal("valid test configuration refused")
	}
	c.Volumes[0].Marker = ""
	if c.Validate() == nil {
		t.Fatal("allowed controls without marker")
	}
	c.Volumes[0] = testDrive()
	c.Providers[0].Prefix = "/"
	if c.Validate() == nil {
		t.Fatal("allowed controls over root")
	}
	c.Providers[0] = p
	c.Volumes[0].RequireMount = false
	if c.Validate() == nil {
		t.Fatal("allowed controls over plain directory")
	}
}
