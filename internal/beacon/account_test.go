package beacon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func accountRequest(a *App, path string, fields map[string]string) *httptest.ResponseRecorder {
	method := "POST"
	if fields == nil {
		method = "GET"
	}
	b, _ := json.Marshal(fields)
	r := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(b))
	r.Header.Set("X-DiskBeacon", "1")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://"+r.Host)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}
func TestU03ClaimUpgradeRestart(t *testing.T) {
	dir := privateDir(t)
	cfg := Config{Server: "Private", Volumes: []Volume{volume()}}
	// A populated schema-1 installation using the previous release's key.
	old, e := openState(dir)
	if e != nil {
		t.Fatal(e)
	}
	previous := Defaults()
	previous.Warning = 11
	if e = old.save("rules/test", previous); e != nil {
		t.Fatal(e)
	}
	old.Close()
	key, e := adminKey(dir, "")
	if e != nil {
		t.Fatal(e)
	}
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	if s, e := SetupCode(dir); e != nil || s != key {
		t.Fatal("existing setup code inaccessible", e)
	}
	first := accountRequest(a, "dashboard", nil)
	if first.Code != 401 || !strings.Contains(first.Body.String(), `"setup":true`) || strings.Contains(first.Body.String(), "Private") {
		t.Fatal("setup disclosure")
	}
	password := "  sEcure-test-passphrase 🔑  "
	fields := map[string]string{"Key": key, "Username": "Test.User", "Password": password}
	out := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { out <- accountRequest(a, "setup", fields) }()
	}
	win, lose := <-out, <-out
	if win.Code != 200 {
		win, lose = lose, win
	}
	if win.Code != 200 || lose.Code != 409 || len(lose.Result().Cookies()) != 0 {
		t.Fatal(win.Code, lose.Code)
	}
	cookie := win.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.Path != "/api/" || cookie.SameSite != http.SameSiteStrictMode || len(cookie.Value) != 64 {
		t.Fatal("unsafe session")
	}
	if code, e := SetupCode(dir); e == nil || code != "" {
		t.Fatal("code available after setup")
	}
	a.Close()
	b, e := os.ReadFile(filepath.Join(dir, "diskbeacon.db"))
	if e != nil || bytes.Contains(b, []byte(password)) || bytes.Contains(b, []byte(key)) {
		t.Fatal("stored a credential in plaintext", e)
	}
	a, e = New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if a.key != "" || a.sessions.admin == nil || a.target("test").rules != previous || len(a.sessions.tokens) != 0 {
		t.Fatal("upgrade or session reset failed")
	}
	if w := accountRequest(a, "dashboard", nil); w.Code != 401 || !strings.Contains(w.Body.String(), `"setup":false`) {
		t.Fatal("setup reopened")
	}
	if accountRequest(a, "setup", fields).Code != 409 {
		t.Fatal("replayed setup")
	}
	for _, bad := range []map[string]string{{"Key": key}, {"Username": "wrong", "Password": password}, {"Username": "Test.User", "Password": strings.TrimSpace(password)}} {
		if accountRequest(a, "login", bad).Code != 401 {
			t.Fatal("accepted invalid sign-in")
		}
	}
	delete(fields, "Key")
	if accountRequest(a, "login", fields).Code != 200 {
		t.Fatal("password login failed")
	}
}
func TestU03InvalidAndFailedSetup(t *testing.T) {
	dir := privateDir(t)
	cfg := Config{Server: "test"}
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	key := a.key
	pass := "test-account-12"
	for _, tc := range []struct {
		name, pass, key string
		status          int
	}{
		{"x", pass, "", 401}, {"x", pass, randomID(), 401}, {"", pass, key, 400}, {"user name", pass, key, 400},
		{"La", "12345678901", key, 400}, {"La", strings.Repeat("x", 129), key, 400}, {"La", key, key, 400},
	} {
		w := accountRequest(a, "setup", map[string]string{"Username": tc.name, "Password": tc.pass, "Key": tc.key})
		if w.Code != tc.status || len(w.Result().Cookies()) != 0 {
			t.Fatal("unsafe setup response", w.Code)
		}
	}
	// Simulate storage failure, then verify the original key still works after restart.
	if _, e = a.state.db.Exec("PRAGMA query_only=ON"); e != nil {
		t.Fatal(e)
	}
	fields := map[string]string{"Username": "user", "Password": pass, "Key": key}
	if w := accountRequest(a, "setup", fields); w.Code != 503 || a.sessions.admin != nil || len(a.sessions.tokens) > 0 {
		t.Fatal("partial setup")
	}
	a.Close()
	a, e = New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	if accountRequest(a, "setup", fields).Code != 200 {
		t.Fatal("retry failed")
	}
	if _, e = a.state.db.Exec("DELETE FROM settings WHERE k='administrator'"); e != nil {
		t.Fatal(e)
	}
	a.Close()
	if other, e := New(cfg, dir, "", "test"); e == nil {
		other.Close()
		t.Fatal("corrupt account reopened setup")
	}
}
func TestU03SetupLimit(t *testing.T) {
	a, e := New(Config{Server: "test"}, privateDir(t), "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	now := time.Now()
	a.now = func() time.Time { return now }
	for range 8 {
		if accountRequest(a, "setup", map[string]string{"Key": "unknown"}).Code != 401 {
			t.Fatal("unexpected response")
		}
	}
	if accountRequest(a, "login", map[string]string{}).Code != 429 {
		t.Fatal("limit bypassed")
	}
	now = now.Add(61 * time.Second)
	if accountRequest(a, "setup", map[string]string{}).Code != 401 {
		t.Fatal("limit never cleared")
	}
}

func TestU04OfflineRecovery(t *testing.T) {
	dir := privateDir(t)
	cfg := Config{Server: "test"}
	if _, e := ResetPassword(dir, "for-testing-only"); e == nil {
		t.Fatal("created state")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal("unexpected state files")
	}
	a, e := New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	a.Close()
	if _, e := ResetPassword(dir, "for-testing-only"); e == nil {
		t.Fatal("bypassed setup")
	}
	a, e = New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	code := a.key
	credentials := map[string]string{"Key": code, "Username": "local", "Password": "old-password-test"}
	if accountRequest(a, "setup", credentials).Code != 200 {
		t.Fatal("setup failed")
	}
	salt := a.sessions.admin.Salt
	if _, e := ResetPassword(dir, "for-testing-only"); e == nil {
		t.Fatal("changed live instance")
	}
	a.Close()
	if _, e := ResetPassword(dir, "short"); e == nil {
		t.Fatal("weak password")
	}
	if name, e := ResetPassword(dir, "for-testing-only"); e != nil || name != "local" {
		t.Fatal("offline recovery failed", e)
	}
	a, e = New(cfg, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if bytes.Equal(a.sessions.admin.Salt, salt) || accountRequest(a, "setup", credentials).Code != 409 {
		t.Fatal("setup reopened or salt reused")
	}
	delete(credentials, "Key")
	if accountRequest(a, "login", credentials).Code != 401 {
		t.Fatal("old password still valid")
	}
	credentials["Password"] = "for-testing-only"
	if accountRequest(a, "login", credentials).Code != 200 {
		t.Fatal("replacement password failed")
	}
}

// Startup observations may hold the SQLite write lock while the operator
// requests the setup code immediately after the server starts listening.
func TestU03CodeDuringInitialWrite(t *testing.T) {
	dir := privateDir(t)
	a, e := New(Config{Server: "test"}, dir, "", "test")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if _, e = a.state.db.Exec("BEGIN EXCLUSIVE"); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		_, e := a.state.db.Exec("ROLLBACK")
		done <- e
	}()
	code, readErr := SetupCode(dir)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if readErr != nil || code != a.key {
		t.Fatal("setup failed during initial observation", readErr)
	}
}
