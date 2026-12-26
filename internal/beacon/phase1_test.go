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

func TestN08PublishApproval(t *testing.T) {
	var mode atomic.Int32
	var sends atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		sends.Add(1)
		switch mode.Load() {
		case 1:
			w.WriteHeader(403)
		case 2:
			ioJSON(w, `{"topic":"wrong","id":"sample","event":"message"}`)
		case 3:
			ioJSON(w, `{"topic":"alerts","id":"sample","event":"message","topic":"alerts"}`)
		case 4:
			ioJSON(w, `{"topic":"alerts","event":"message","id":" "}`)
		default:
			ioJSON(w, `{"topic":"alerts","id":"sample","event":"message"}`)
		}
	}))
	defer srv.Close()
	s, err := openState(privateDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	l := newLink(Provider{Kind: "ntfy", URL: srv.URL, Topic: "alerts"})
	act := func(op string) error { return l.action(context.Background(), s, "Lab", op) }
	if act("test") != nil || sends.Load() != 0 {
		t.Fatal("unexpected send")
	}
	if act("save") == nil || l.saved != "" {
		t.Error("health alone enabled notifications")
	}
	for _, status := range []int32{1, 2, 3, 4} {
		mode.Store(0)
		if act("test") != nil || act("send") != nil {
			t.Fatal("valid test refused")
		}
		mode.Store(status)
		if act("send") == nil || act("save") == nil {
			t.Errorf("unconfirmed delivery %d left approval", status)
		}
	}
	mode.Store(0)
	if act("test") != nil || act("send") != nil || act("test") != nil || act("save") == nil {
		t.Error("retest retained receipt")
	}
	if act("send") != nil {
		t.Fatal("send after retest")
	}
	l.p.Topic = "another"
	if act("save") == nil {
		t.Fatal("changed topic saved")
	}
	l.p.Topic = "alerts"
	if act("save") == nil || act("send") != nil {
		t.Fatal("old receipt survived a topic change")
	}
	l.verified = time.Now().Add(-6 * time.Minute)
	if act("save") == nil {
		t.Fatal("expired delivery enabled alerts")
	}
	if act("test") != nil || act("send") != nil || act("save") != nil || l.saved == "" || l.status != "Alerts enabled" {
		t.Fatal("confirmed topic not saved")
	}
	if act("disconnect") != nil || act("test") != nil || act("save") == nil {
		t.Fatal("reused disconnected receipt")
	}
}

func TestA39RejectedConnection(t *testing.T) {
	for _, peer := range []string{"qb", "sab"} {
		t.Run(peer, func(t *testing.T) {
			active := "qb"
			if peer == "qb" {
				active = "sab"
			}
			key := filepath.Join(t.TempDir(), "key")
			if err := os.WriteFile(key, []byte("synthetic"), 0600); err != nil {
				t.Fatal(err)
			}
			p := Provider{Kind: peer, Username: "test", URL: "https://fixture.invalid", Volume: "pool", Prefix: "/data", SecretFile: key, BufferGB: 1}
			other := p
			other.Kind = active
			a, e := New(Config{Server: "Lab", Volumes: []Volume{testDrive()}, Providers: []Provider{p, other}}, privateDir(t), "", "test")
			if e != nil {
				t.Fatal(e)
			}
			defer a.Close()
			a.sessions.tokens["ok"] = time.Now().Add(time.Hour)
			g := a.guard
			_, fp, e := a.links[0].secret()
			if e != nil {
				t.Fatal(e)
			}
			_, owner, e := a.links[1].secret()
			if e != nil {
				t.Fatal(e)
			}
			a.links[1].saved = owner
			g.mode[active] = "automatic"
			g.clients[active] = a.links[1]
			g.held["owned"] = active
			g.waiting = []*submission{{Kind: active, Body: []byte("sample")}}
			g.publish(nil, "")
			post := func(id, op string) int {
				body := fmt.Sprintf(`{"ID":%q,"Action":%q}`, id, op)
				r := httptest.NewRequest("POST", "/api/connection", strings.NewReader(body))
				r.AddCookie(&http.Cookie{Name: "db_session", Value: "ok"})
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("X-DiskBeacon", "1")
				w := httptest.NewRecorder()
				a.ServeHTTP(w, r)
				return w.Code
			}
			l := a.links[0]
			epoch := g.epoch.Load()
			l.fingerprint = fp
			l.verified = time.Now().Add(-6 * time.Minute)
			if post(peer, "save") != 400 || post("missing", "disconnect") != 404 {
				t.Fatal("unexpected response")
			}
			if g.epoch.Load() == epoch {
				t.Fatal("rejected change lost immediate command veto")
			}
			l.verified = time.Now()
			l.fingerprint = "changed"
			if post(peer, "save") != 400 {
				t.Fatal("stale secret accepted")
			}
			if g.mode[active] != "automatic" || g.clients[active] != a.links[1] || g.held["owned"] != active || len(g.waiting) != 1 || string(g.waiting[0].Body) != "sample" || l.saved != "" {
				t.Fatal("failed change destroyed active protection or queued work")
			}
			l.fingerprint = fp
			if post(peer, "save") != 200 || l.saved != fp || len(g.mode)+len(g.held)+len(g.waiting) != 0 {
				t.Fatal("successful approval did not disarm")
			}
			g.held["owned"] = active
			g.mode[active] = "automatic"
			g.clients[active] = a.links[1]
			if post(peer, "disconnect") != 200 || l.saved != "" || len(g.held)+len(g.mode) != 0 {
				t.Fatal("disconnect did not revoke approval and disarm")
			}
		})
	}
}

func TestQ07UnknownOrder(t *testing.T) {
	pools := map[string]PoolBudget{"a": {Free: 10}, "b": {Free: 10}, "c": {Free: 10}, "other": {Free: 10}}
	for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 0, 2}} {
		jobs := []Job{{Client: "qb", Active: true, Need: map[string]uint64{"a": 2, "b": 1}}, {Client: "sab", Active: true, Need: map[string]uint64{"b": 1, "c": 1}}, {Client: "sab", Active: true, Unknown: true, Need: map[string]uint64{"c": 0}}}
		got := plan(pools, []Job{jobs[order[0]], jobs[order[1]], jobs[order[2]], {Need: map[string]uint64{"a": 1}}, {Need: map[string]uint64{"other": 4}}})
		for i := range 4 {
			if got.Jobs[i].Decision != "review" {
				t.Errorf("order %v job %d escaped review", order, i)
			}
		}
		if got.Remaining["a"] != nil || got.Remaining["b"] != nil || got.Remaining["c"] != nil || got.Jobs[4].Decision != "fit" || *got.Remaining["other"] != 6 {
			t.Error("incorrect pool isolation")
		}
	}
	known := Job{Active: true, Need: map[string]uint64{"a": 1}}
	if plan(pools, []Job{known, {Active: true}}).Jobs[0].Decision != "review" {
		t.Error("unmapped writer ignored")
	}
	if plan(pools, []Job{known, {Unknown: true}}).Jobs[0].Decision != "fit" {
		t.Error("unknown waiting job blocked writer")
	}
}

func TestS16ObservationRestart(t *testing.T) {
	for _, container := range []string{"", "1"} {
		name := "native"
		if container == "1" {
			name = "pinned"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("DISKBEACON_CONTAINER", container)
			dir := privateDir(t)
			original := volume()
			original.Path = t.TempDir()
			now := time.Now().UTC()
			open := func(v Volume) *App {
				a, err := New(Config{Server: "Lab", Volumes: []Volume{v}}, dir, "", "test")
				if err != nil {
					t.Fatal(err)
				}
				a.now = func() time.Time { return now }
				return a
			}
			sample := func(a *App) View {
				x := a.targets[0]
				r, why := Sample(x.v)
				if why != "" {
					t.Fatal(why)
				}
				r.Capacity = readGB(1).Capacity
				v := x.record(now, r, "")
				a.state.observe(v)
				return v
			}
			a := open(original)
			rules := Defaults()
			rules.Warning = 11
			if err := a.change(a.targets[0], rules); err != nil {
				t.Fatal(err)
			}
			if sample(a).State != "Critical" {
				t.Fatal("missing initial incident")
			}
			a.Close()
			now = now.Add(time.Hour)
			v := original
			v.Name = "Renamed"
			// Ordinary changes to directory contents must not revoke identity.
			if err := os.Mkdir(filepath.Join(v.Path, "new"), 0700); err != nil {
				t.Fatal(err)
			}
			a = open(v)
			if sample(a).State != "Critical" || len(a.dashboard().Events) != 1 || a.targets[0].rules != rules {
				t.Fatal("lost original state")
			}
			a.Close()
			for _, path := range []string{t.TempDir(), original.Path} {
				if path == original.Path {
					if err := os.Rename(path, path+".previous"); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				}
				v.Path = path
				a = open(v)
				if len(a.dashboard().History[v.ID]) != 0 || a.change(a.targets[0], Defaults()) == nil {
					t.Error("unverified drive exposed history or accepted edits")
				}
				got := sample(a)
				if got.State != "Unavailable" || got.Total != 0 || !strings.Contains(got.Reason, "identity") {
					t.Error("replacement inherited previous drive state")
				}
				d := a.dashboard()
				if len(d.History[v.ID]) != 0 || len(d.Events) != 1 || d.Events[0].State != "Unavailable" {
					t.Error("replacement exposed old activity")
				}
				if a.scan(a.targets[0]) == nil || a.change(a.targets[0], Defaults()) == nil {
					t.Error("replacement allowed scanning or editing")
				}
				a.Close()
			}
			if err := os.Rename(original.Path, original.Path+".replacement"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(original.Path+".previous", original.Path); err != nil {
				t.Fatal(err)
			}
			a = open(original)
			defer a.Close()
			if sample(a).State != "Critical" || len(a.dashboard().History[v.ID]) != 1 || a.targets[0].rules != rules {
				t.Error("original drive did not retain settings and history")
			}
		})
	}
}

// The old schema did not enroll unmarked roots. A saved scan still gives
// us independent device and inode evidence before the first new reading.
func TestS17LegacyEvidence(t *testing.T) {
	dir := privateDir(t)
	v := volume()
	v.Path = t.TempDir()
	r := scanFixtureReading(t, v)
	prev := Scan{ID: v.ID, Identity: r.Identity, At: time.Now().Add(-time.Hour), Folders: []Folder{{Name: "original", Bytes: 10}}}
	s, err := openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = s.save("scan/"+v.ID, prev)
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	open := func() *App {
		a, err := New(Config{Server: "Lab", Volumes: []Volume{v}}, dir, "", "test")
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open()
	other := v
	other.Path = t.TempDir()
	x := a.targets[0]
	wrong := x.record(time.Now(), scanFixtureReading(t, other), "")
	a.state.observe(wrong)
	if wrong.State != "Unavailable" || len(a.dashboard().Scans) != 0 || a.state.mounts[v.ID].Identity != "" {
		t.Fatal("contradictory legacy scan ignored")
	}
	a.Close()

	a = open()
	x = a.targets[0]
	good := x.record(time.Now(), r, "")
	a.state.observe(good)
	if good.State == "Unavailable" || len(a.dashboard().Scans) != 1 || a.state.mounts[v.ID].Identity != r.rootProof {
		t.Fatal("original scan or enrollment lost")
	}
	a.Close()

	a = open()
	defer a.Close()
	x = a.targets[0]
	r.Identity = r.Pool + "/recreated/1"
	if x.record(time.Now(), r, "").State == "Unavailable" {
		t.Fatal("mount ID alone blocked recreation")
	}
	r.rootProof = digest("different filesystem")
	if x.record(time.Now(), r, "").State != "Unavailable" {
		t.Fatal("recycled IDs concealed replacement")
	}
	if !sameLegacyRoot("8:1/32/99", "8:1/73/99") || sameLegacyRoot("8:1/32/99", "8:2/32/99") || sameLegacyRoot("broken", "8:1/32/99") {
		t.Fatal("unsafe legacy comparison")
	}
}
