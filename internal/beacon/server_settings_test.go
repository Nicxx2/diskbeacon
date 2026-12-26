package beacon

import (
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

const settingsPath = "/api/settings/server"

func settingsApp(t *testing.T, dir, name string, providers ...Provider) *App {
	t.Helper()
	a, e := New(Config{Server: name, Providers: providers}, dir, "", "dev")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(a.Close)
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	return a
}
func settingsCall(a *App, path, body string, status int, t *testing.T, customize ...func(*http.Request)) string {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-DiskBeacon", "1")
	r.AddCookie(&http.Cookie{Name: "db_session", Value: "test"})
	for _, f := range customize {
		f(r)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%s returned %d, expected %d", path, w.Code, status)
	}
	return w.Body.String()
}

type settingsReply struct {
	Name, Default, Revision string
	Custom                  bool
}

func settingsRead(t *testing.T, a *App, body string) settingsReply {
	t.Helper()
	var s settingsReply
	result := settingsCall(a, settingsPath, body, 200, t)
	if json.Unmarshal([]byte(result), &s) != nil || !validDigest(s.Revision) || s.Default != a.cfg.Server || s.Name != a.dashboard().Server {
		t.Fatal("invalid server settings")
	}
	return s
}
func (s settingsReply) rename(name string) string {
	b, _ := json.Marshal(map[string]string{"Action": "rename", "Name": name, "Revision": s.Revision})
	return string(b)
}
func (s settingsReply) reset() string {
	return fmt.Sprintf(`{"Action":"reset","Revision":%q}`, s.Revision)
}

func TestU20ServerSettings(t *testing.T) {
	dir := privateDir(t)
	a := settingsApp(t, dir, "Studio")
	read := settingsRead(t, a, "")
	if read.Custom || read.Name != "Studio" {
		t.Fatal("ignored configured name")
	}
	var original struct{ ID string }
	if a.state.get("server-profile", &original) != nil || !validDigest(original.ID) {
		t.Fatal("missing internal identity")
	}
	next := settingsRead(t, a, read.rename("  Work & Home  "))
	if !next.Custom || next.Name != "Work & Home" || next.Revision == read.Revision || a.cfg.Server != "Studio" {
		t.Fatal("rename failed")
	}
	for _, path := range []string{settingsPath, "/api/dashboard"} {
		if strings.Contains(settingsCall(a, path, "", 200, t), original.ID) {
			t.Error("internal identity exposed")
		}
	}
	var before, after int
	changes := func(dest *int) {
		if err := a.state.db.QueryRow("SELECT total_changes()").Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	changes(&before)
	if settingsRead(t, a, next.rename(next.Name)) != next {
		t.Error("no-op changed revision")
	}
	changes(&after)
	if before != after {
		t.Fatal("redundant write")
	}
	a.Close()
	b := settingsApp(t, dir, "Updated")
	next = settingsRead(t, b, "")
	if next.Name != "Work & Home" || !next.Custom {
		t.Fatal("lost override")
	}
	reset := settingsRead(t, b, next.reset())
	if reset.Name != "Updated" || reset.Custom {
		t.Fatal("reset failed")
	}
	settingsCall(b, settingsPath, next.rename("Old"), 409, t)
	b.Close()
	c := settingsApp(t, dir, "New config")
	var reopened struct{ ID string }
	if settingsRead(t, c, "").Name != "New config" || c.state.get("server-profile", &reopened) != nil || reopened != original {
		t.Fatal("lost configured default or instance identity")
	}
}

func TestU21ServerSettingsBoundaries(t *testing.T) {
	a := settingsApp(t, privateDir(t), "Desk")
	s := settingsRead(t, a, "")
	for _, body := range []string{"", s.rename("New")} {
		for i, f := range []func(*http.Request){
			func(r *http.Request) { r.Header.Del("Cookie") },
			func(r *http.Request) { r.Header.Del("X-DiskBeacon") },
			func(r *http.Request) { r.Header.Set("Origin", "https://elsewhere.invalid") },
		} {
			want := 403
			if i == 0 {
				want = 401
			}
			if strings.Contains(settingsCall(a, settingsPath, body, want, t, f), "Desk") {
				t.Fatal("name disclosed")
			}
		}
	}
	for _, name := range []string{"", " \t ", "\nBad", "a\tb", "\u202eName", "\u200b", "\u2028", "\ufffd", "\x00", strings.Repeat("界", 41)} {
		settingsCall(a, settingsPath, s.rename(name), 400, t)
	}
	for _, bad := range []string{"{}", "null", s.reset() + "{}", s.rename(strings.Repeat("x", 8300)),
		strings.Replace(s.reset(), "reset", "rename", 1),
		strings.Replace(s.reset(), "reset", "clear", 1),
		strings.Replace(s.reset(), s.Revision, "", 1),
		strings.Replace(s.reset(), "}", `,"Name":null}`, 1),
		strings.Replace(s.reset(), "}", `,"Name":"extra"}`, 1),
		strings.Replace(s.reset(), "}", `,"action":"rename"}`, 1),
		strings.Replace(s.reset(), "}", `,"Providers":[]}`, 1)} {
		settingsCall(a, settingsPath, bad, 400, t)
	}
	if settingsRead(t, a, "") != s {
		t.Fatal("invalid input changed name")
	}
	if settingsRead(t, a, s.rename(strings.Repeat("界", 40))).Name != strings.Repeat("界", 40) {
		t.Fatal("valid Unicode refused")
	}
	ro := settingsApp(t, "", "Read only")
	settingsCall(ro, settingsPath, "", 404, t)
	settingsCall(ro, settingsPath, s.reset(), 403, t)
}

func TestU22ServerSettingsFailures(t *testing.T) {
	for _, mode := range []string{"detached", "write-failed", "malformed", "unknown-version"} {
		t.Run(mode, func(t *testing.T) {
			dir := privateDir(t)
			a := settingsApp(t, dir, "Original")
			s := settingsRead(t, a, "")
			switch mode {
			case "detached":
				if e := os.Rename(filepath.Join(dir, "diskbeacon.db"), filepath.Join(dir, "moved")); e != nil {
					t.Fatal(e)
				}
			case "write-failed":
				if _, e := a.state.db.Exec("PRAGMA query_only=ON"); e != nil {
					t.Fatal(e)
				}
			default:
				invalid := "null"
				if mode == "unknown-version" {
					invalid = fmt.Sprintf(`{"ID":%q,"Revision":%q,"Override":"","Version":2}`, randomID(), randomID())
				}
				if _, e := a.state.db.Exec("UPDATE settings SET payload=? WHERE k='server-profile'", invalid); e != nil {
					t.Fatal(e)
				}
				a.Close()
				if b, e := New(Config{Server: "New"}, dir, "", "dev"); e == nil {
					b.Close()
					t.Fatal("corrupt profile silently replaced")
				}
				return
			}
			settingsCall(a, settingsPath, s.rename("Wrong"), 503, t)
			settingsCall(a, settingsPath, "", 503, t)
			settingsCall(a, settingsPath, s.reset(), 503, t)
			if d := a.dashboard(); !d.Degraded || d.Server != "Original" {
				t.Fatal("failed write visible")
			}
		})
	}
}
func TestU23ServerSettingsConcurrent(t *testing.T) {
	a := settingsApp(t, privateDir(t), "Original")
	s := settingsRead(t, a, "")
	var wg sync.WaitGroup
	var winners atomic.Int32
	for i := range 12 {
		wg.Go(func() {
			body := s.rename(fmt.Sprintf("Node %d", i))
			r := httptest.NewRequest("POST", settingsPath, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-DiskBeacon", "1")
			r.AddCookie(&http.Cookie{Name: "db_session", Value: "test"})
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			if w.Code == 200 {
				winners.Add(1)
			} else if w.Code != 409 {
				t.Errorf("unexpected status %d", w.Code)
			}
			_ = a.dashboard()
		})
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatal("conflicting writes succeeded")
	}
	latest := settingsRead(t, a, "")
	settingsRead(t, a, latest.reset())
	settingsCall(a, settingsPath, s.rename("Stale"), 409, t)
}
func TestN09ServerName(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method == "GET" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		var in struct{ Title string }
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Title != "Workshop · DiskBeacon" {
			t.Error("outdated test notification title")
		}
		ioJSON(w, `{"topic":"alerts","id":"example","event":"message"}`)
	}))
	defer srv.Close()
	a := settingsApp(t, privateDir(t), "Original", Provider{Kind: "ntfy", URL: srv.URL, Topic: "alerts"})
	s := settingsRead(t, a, "")
	settingsRead(t, a, s.rename("Workshop"))
	if requests.Load() != 0 || len(a.dashboard().Connections) != 0 {
		t.Fatal("save made external request or enabled provider")
	}
	for _, op := range []string{"test", "send"} {
		settingsCall(a, "/api/connection", fmt.Sprintf(`{"ID":"ntfy","Action":%q}`, op), 200, t)
	}
	if requests.Load() != 2 {
		t.Fatal("unexpected provider calls")
	}
}

// A display change must not have the side effects of replacing a connection.
func TestA40ServerNameIsolation(t *testing.T) {
	var requests atomic.Int32
	client := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer client.Close()
	key := filepath.Join(t.TempDir(), "fixture")
	if e := os.WriteFile(key, []byte("sample"), 0600); e != nil {
		t.Fatal(e)
	}
	q := Provider{Kind: "qb", Username: "review", URL: client.URL, Volume: "pool", Prefix: "/data", SecretFile: key, BufferGB: 1}
	sab := q
	sab.Kind = "sab"
	a, e := New(Config{Server: "Previous", Volumes: []Volume{testDrive()}, Providers: []Provider{q, sab}}, privateDir(t), "", "dev")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	g := a.guard
	for _, l := range a.links {
		_, fp, e := l.secret()
		if e != nil {
			t.Fatal(e)
		}
		l.saved = fp
		g.mode[l.p.Kind] = "automatic"
		g.clients[l.p.Kind] = l
	}
	g.held["owned"] = "qb"
	g.waiting = []*submission{{Kind: "sab", Body: []byte("staged")}}
	g.history = []actionEntry{{Source: "Previous", Result: "Confirmed"}}
	g.publish(nil, "")
	epoch, snapshot := g.epoch.Load(), g.current.Load()
	initial := settingsRead(t, a, "")
	saved := settingsRead(t, a, initial.rename("New"))
	settingsRead(t, a, saved.reset())
	if requests.Load() != 0 || epoch != g.epoch.Load() || g.current.Load() != snapshot ||
		g.mode["qb"] != "automatic" || g.mode["sab"] != "automatic" || g.held["owned"] != "qb" ||
		len(g.waiting) != 1 || string(g.waiting[0].Body) != "staged" || len(g.history) != 1 || g.history[0].Source != "Previous" {
		t.Fatal("server name affected clients, holds, staged data or past actions")
	}
}
