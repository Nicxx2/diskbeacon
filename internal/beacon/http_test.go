package beacon

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestS05U02HTTP(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	a, e := New(Config{Server: "Private NAS", Volumes: []Volume{v}}, privateDir(t), "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	key := a.key
	var count atomic.Int32
	a.read = func(v Volume) (Reading, string) { count.Add(1); return Sample(v) }
	a.Start()
	server := httptest.NewServer(a)
	defer server.Close()
	jar, _ := cookiejar.New(nil)
	c := http.Client{Timeout: 2 * time.Second, Jar: jar}
	// Race instrumentation slows 600,000 password-hashing iterations by
	// roughly an order of magnitude here. Keep the two-second wire budget
	// for every normal run and every other endpoint, including under -race.
	setupClient := &c
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "-race" && setting.Value == "true" {
				setupClient = &http.Client{Timeout: 10 * time.Second, Jar: jar}
				t.Log("race instrumentation active for initial password setup")
				break
			}
		}
	}
	req := func(path, body, origin string, want int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r, e := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("X-DiskBeacon", "1")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		client := &c
		if path == "/api/setup" {
			client = setupClient
		}
		res, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != want {
			t.Fatal(path, res.StatusCode, e, string(b))
		}
		if strings.Contains(string(b), key) {
			t.Fatal("secret leaked")
		}
		return string(b)
	}
	if s := req("/healthz", "", "", 200); strings.TrimSpace(s) != `{"ok":true}` {
		t.Fatal("health leaked", s)
	}
	req("/api/dashboard", "", "", 401)
	req("/api/login", `{"Key":"bad"}`, "", 401)
	body := fmt.Sprintf("{\"Key\":%q}", a.key)
	req("/api/login", body, "https://wrong.test", 403)
	req("/api/login", body, server.URL, 401)
	req("/api/setup", fmt.Sprintf(`{"Key":%q,"Username":"owner","Password":"local-test-prompt"}`, key), server.URL, 200)
	for range 40 {
		var d dashboard
		if e = json.Unmarshal([]byte(req("/api/dashboard", "", "", 200)), &d); e != nil || d.Server != "Private NAS" || len(d.Volumes) != 1 {
			t.Fatal(d, e)
		}
	}
	if count.Load() != 1 || a.dashboard().Volumes[0].Total == 0 {
		t.Fatal("uncached or missing", count.Load())
	}
	b := `{"ID":"test","Rules":{"Critical":3,"Warning":4,"Recovery":7,"Interval":30,"Dwell":10,"Unit":"%"}}`
	req("/api/rules", strings.Replace(b, "\"Critical\":3", "\"Critical\":8", 1), "", 400)
	req("/api/rules", b, "", 200)
	if a.dashboard().Volumes[0].Rules.Warning != 4 {
		t.Fatal("not saved")
	}
	req("/api/logout", "{}", "", 200)
	req("/api/dashboard", "", "", 401)
}
func TestReadOnly(t *testing.T) {
	a, e := New(Config{Server: "Safe"}, "", "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if !a.dashboard().Readonly || a.state != nil {
		t.Fatal(a)
	}
	r := httptest.NewRequest("POST", "/api/scan", nil)
	r.Host = "127.0.0.1:8787"
	r.Header.Set("X-DiskBeacon", "1")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestLocalHostAndSessionExpiry(t *testing.T) {
	c := Config{Server: "Private"}
	for _, ro := range []bool{false, true} {
		dir := privateDir(t)
		if ro {
			dir = ""
		}
		a, e := New(c, dir, "", "test")
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", "/api/dashboard", nil)
		r.Host = "other.invalid"
		r.Header.Set("X-DiskBeacon", "1")
		a.sessions.tokens["expired"] = time.Now().Add(-time.Minute)
		r.AddCookie(&http.Cookie{Name: "db_session", Value: "expired"})
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if ro && w.Code != 403 || !ro && w.Code != 401 || strings.Contains(w.Body.String(), "Private") {
			t.Fatal(w.Code)
		}
		a.Close()
	}
}
