package beacon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestU05RequestBoundary(t *testing.T) {
	a, err := New(Config{Server: "Private label"}, privateDir(t), "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	req := func(method, path, origin, site string, duplicate bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://beacon.example/api/"+path, strings.NewReader("{}"))
		r.Header.Set("X-DiskBeacon", "1")
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if duplicate {
			r.Header.Add("Origin", "https://other.example")
		}
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		r.AddCookie(&http.Cookie{Name: "db_session", Value: "temporary"})
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	a.sessions.tokens["temporary"] = time.Now().Add(time.Hour)
	const origin = "https://beacon.example"
	for _, tc := range []struct {
		origin, site string
		duplicate    bool
	}{
		{origin + "/path", "", false}, {origin + "?x", "", false}, {"http://beacon.example", "", false},
		{"https://user@beacon.example", "", false}, {origin, "", true}, {"", "same-site", false}, {"", "cross-site", false},
	} {
		w := req("GET", "dashboard", tc.origin, tc.site, tc.duplicate)
		if w.Code != 403 || strings.Contains(w.Body.String(), "Private label") {
			t.Error("request boundary accepted", tc, w.Code)
		}
	}
	for _, v := range []string{"", origin} {
		if req("GET", "dashboard", v, "same-origin", false).Code != 200 {
			t.Fatal("valid session refused")
		}
	}
	w := req("POST", "logout", origin, "same-origin", false)
	c := w.Result().Cookies()
	if w.Code != 200 || len(c) != 1 || c[0].Path != "/api/" || !c[0].HttpOnly || !c[0].Secure || c[0].MaxAge >= 0 || c[0].SameSite != http.SameSiteStrictMode {
		t.Error("cookie removal did not match session scope")
	}
	if req("GET", "dashboard", origin, "same-origin", false).Code != 401 {
		t.Fatal("logout did not end session")
	}
}

func TestU06StrictInput(t *testing.T) {
	for i, body := range []string{
		`{"Server":"first","server":"second"}`,
		`{"Server":"first","\u0053erver":"second"}`,
		`{"Server":"s","Volumes":[{"ID":"v","Name":"one","Path":"/v","Rules":{"Critical":1,"CRITICAL":2}}]}`,
		"{\"Server\":\"a\xffb\"}", "null",
	} {
		var c Config
		if decode([]byte(body), &c) == nil {
			t.Errorf("accepted ambiguous input %d", i)
		}
	}
	var in controlInput
	if decode([]byte(`{"Action":"preview","action":"pause"}`), &in) == nil {
		t.Error("conflicting action accepted")
	}
	if decode([]byte(`{"action":"preview","kind":"qb"}`), &in) != nil || in.Action != "preview" {
		t.Fatal("single lowercase fields rejected")
	}
	cfg := Config{Server: "本地", Volumes: []Volume{{ID: "a", Name: "Data", Path: "/a"}, {ID: "b", Name: "Data", Path: "/b"}}}
	b, _ := json.Marshal(cfg)
	var restored Config
	if decode(b, &restored) != nil || len(restored.Volumes) != 2 {
		t.Fatal("matching keys in separate objects are allowed")
	}
}

func TestC05CredentialFiles(t *testing.T) {
	d := t.TempDir()
	regular := filepath.Join(d, "local")
	if err := os.WriteFile(regular, []byte(randomID()+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	key, err := adminKey("", regular)
	if err != nil || len(key) != 64 {
		t.Fatal("direct key read")
	}
	for _, path := range []string{filepath.Join(d, "alias"), filepath.Join(d, "parent", "local")} {
		if filepath.Base(path) == "alias" {
			err = os.Symlink(regular, path)
		} else {
			err = os.Symlink(d, filepath.Dir(path))
		}
		if err != nil {
			t.Fatal(err)
		}
		if code, e := adminKey("", path); e == nil || code != "" {
			t.Error("indirect setup code accepted")
		}
		l := newLink(Provider{Kind: "ntfy", SecretFile: path})
		if sec, _, e := l.secret(); e == nil || sec != "" {
			t.Error("indirect provider secret accepted")
		}
	}
	if e := os.Link(regular, filepath.Join(d, "extra")); e != nil {
		t.Fatal(e)
	}
	if _, e := adminKey("", regular); e == nil {
		t.Error("multiply linked code accepted")
	}
	for _, s := range []string{"", "a\x00b", "a\nb", strings.Repeat("x", 4097)} {
		path := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, e := newLink(Provider{Kind: "ntfy", SecretFile: path}).secret(); e == nil {
			t.Error("invalid provider secret accepted")
		}
	}
}

func TestC06RetestRevokesApproval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			ioJSON(w, `{"id":"receipt","event":"message","topic":"synthetic"}`)
			return
		}
		ioJSON(w, `{"healthy":true}`)
	}))
	defer srv.Close()
	state, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer state.Close()
	l := newLink(Provider{Kind: "ntfy", URL: srv.URL, Topic: "synthetic", SecretFile: path})
	op := func(action string) error { return l.action(context.Background(), state, "fixture", action) }
	if op("test") != nil || op("send") != nil {
		t.Fatal("fixture check failed")
	}
	if err := os.Rename(path, path+".offline"); err != nil {
		t.Fatal(err)
	}
	if op("test") == nil {
		t.Fatal("missing credential accepted")
	}
	if err := os.Rename(path+".offline", path); err != nil {
		t.Fatal(err)
	}
	if op("save") == nil || l.saved != "" {
		t.Error("failed recheck left old approval active")
	}
	if op("test") != nil || op("send") != nil || op("save") != nil {
		t.Fatal("fresh recheck failed")
	}
}

func TestC07CredentialSeparation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "token")
	if err := os.WriteFile(path, []byte(randomID()), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Server: "test", Volumes: []Volume{{ID: "data", Name: "data", Path: root}}}
	cfg.Providers = []Provider{{Kind: "ntfy", URL: "https://ntfy.example", Topic: "alerts", SecretFile: path}}
	if cfg.Validate() == nil {
		t.Error("monitored credential accepted")
	}
	cfg.Providers = nil
	if app, e := New(cfg, privateDir(t), path, "test"); e == nil {
		app.Close()
		t.Error("monitored setup file accepted")
	}
	// A named pipe must not hold up the decision lane or startup. An
	// independent writer permits a bounded test even on the previous build.
	fifo := filepath.Join(root, "fifo")
	if err := unix.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	writer, e := os.OpenFile(fifo, os.O_RDWR|unix.O_NONBLOCK, 0600)
	if e != nil {
		t.Fatal(e)
	}
	closeWriter := time.AfterFunc(time.Second, func() { writer.Close() })
	defer closeWriter.Stop()
	defer writer.Close()
	start := time.Now()
	if _, _, e := newLink(Provider{SecretFile: fifo}).secret(); e == nil || time.Since(start) > 500*time.Millisecond {
		t.Error("waited on a pipe")
	}
}
