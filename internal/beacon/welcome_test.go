package beacon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func setupOwner(t *testing.T, a *App, want int) {
	t.Helper()
	out := accountRequest(a, "setup", map[string]string{"Key": a.key, "Username": "Owner", "Password": randomID()})
	if out.Code != want || (len(out.Result().Cookies()) != 0) != (want == 200) {
		t.Fatalf("claim returned %d", out.Code)
	}
}
func welcomeRevision(t *testing.T, a *App, want bool) string {
	t.Helper()
	var d struct {
		Welcome *string
		Server  string
	}
	if json.Unmarshal([]byte(settingsCall(a, "/api/dashboard", "", 200, t)), &d) != nil || d.Server != a.serverName() || (d.Welcome != nil) != want {
		t.Fatal("unexpected welcome state")
	}
	if !want {
		return ""
	}
	if *d.Welcome != settingsRead(t, a, "").Revision {
		t.Fatal("stale welcome revision")
	}
	return *d.Welcome
}
func finishBody(rev, fields string) string {
	return fmt.Sprintf(`{"Action":"finish","Revision":%q%s}`, rev, fields)
}
func TestU24WelcomeLifecycle(t *testing.T) {
	dir := privateDir(t)
	a := settingsApp(t, dir, "Home")
	welcomeRevision(t, a, false)
	setupOwner(t, a, 200)
	rev := welcomeRevision(t, a, true)
	if w := accountRequest(a, "dashboard", nil); w.Code != 401 || strings.Contains(w.Body.String(), rev) || strings.Contains(w.Body.String(), "Home") {
		t.Fatal("unauthenticated disclosure")
	}
	a.Close()
	if _, err := ResetPassword(dir, randomID()); err != nil {
		t.Fatal(err)
	}
	b := settingsApp(t, dir, "Home")
	if welcomeRevision(t, b, true) != rev {
		t.Fatal("lost progress")
	}
	saved := settingsRead(t, b, finishBody(rev, `,"Name":"  Studio  "`))
	if !saved.Custom || saved.Name != "Studio" || saved.Revision == rev {
		t.Fatal("welcome rename failed")
	}
	welcomeRevision(t, b, false)
	for _, r := range []string{rev, saved.Revision} {
		settingsCall(b, settingsPath, finishBody(r, ""), 409, t)
	}
	b.Close()
	c := settingsApp(t, dir, "Other")
	welcomeRevision(t, c, false)
	if settingsRead(t, c, "") != (settingsReply{"Studio", "Other", saved.Revision, true}) {
		t.Fatal("lost saved name")
	}
}
func TestU25WelcomeSkip(t *testing.T) {
	for _, mode := range []string{"skip", "same", "custom", "existing"} {
		t.Run(mode, func(t *testing.T) {
			dir := privateDir(t)
			a := settingsApp(t, dir, "Configured")
			if mode == "existing" {
				if err := a.state.createAdministrator(newAdministrator("owner", randomID()), nil); err != nil {
					t.Fatal(err)
				}
			} else {
				setupOwner(t, a, 200)
				rev := welcomeRevision(t, a, true)
				fields := ""
				switch mode {
				case "same":
					fields = `,"Name":"Configured"`
				case "custom":
					next := settingsRead(t, a, settingsRead(t, a, "").rename("Custom"))
					settingsCall(a, settingsPath, finishBody(rev, `,"Name":"Lost"`), 409, t)
					rev = next.Revision
				}
				if settingsRead(t, a, finishBody(rev, fields)).Custom != (mode == "custom") {
					t.Fatal("unexpected override")
				}
			}
			a.Close()
			b := settingsApp(t, dir, "Changed")
			welcomeRevision(t, b, false)
			want := "Changed"
			if mode == "custom" {
				want = "Custom"
			}
			if b.serverName() != want {
				t.Fatal("wrong precedence")
			}
		})
	}
}
func TestU26WelcomeRollback(t *testing.T) {
	t.Run("orphan", func(t *testing.T) {
		dir := privateDir(t)
		a := settingsApp(t, dir, "Original")
		p := *a.profile.Load()
		p.Welcome = true
		if err := a.state.save(serverProfileKey, p); err != nil {
			t.Fatal(err)
		}
		a.Close()
		if b, err := New(Config{Server: "New"}, dir, "", "dev"); err == nil {
			b.Close()
			t.Fatal("accepted a pending guide without an administrator")
		}
	})
	dir := privateDir(t)
	a := settingsApp(t, dir, "Home")
	orig := settingsRead(t, a, "")
	if _, err := a.state.db.Exec("CREATE TRIGGER deny BEFORE UPDATE ON settings WHEN NEW.k='server-profile' BEGIN SELECT RAISE(ABORT,'blocked'); END"); err != nil {
		t.Fatal(err)
	}
	setupOwner(t, a, 503)
	if admin, err := a.state.readAdministrator(); err != nil || admin != nil || a.sessions.admin != nil || a.key == "" || settingsRead(t, a, "") != orig {
		t.Fatal("partial claim")
	}
	if _, err := a.state.db.Exec("DROP TRIGGER deny"); err != nil {
		t.Fatal(err)
	}
	setupOwner(t, a, 200)
	rev := welcomeRevision(t, a, true)
	if _, err := a.state.db.Exec("PRAGMA query_only=ON"); err != nil {
		t.Fatal(err)
	}
	settingsCall(a, settingsPath, finishBody(rev, `,"Name":"Lost"`), 503, t)
	if !a.dashboard().Degraded || a.serverName() != "Home" {
		t.Fatal("failed write published")
	}
	a.Close()
	b := settingsApp(t, dir, "Home")
	if welcomeRevision(t, b, true) != rev || b.serverName() != "Home" {
		t.Fatal("lost welcome on failed write")
	}
}
func TestU27WelcomeRequests(t *testing.T) {
	a := settingsApp(t, privateDir(t), "Home")
	setupOwner(t, a, 200)
	rev := welcomeRevision(t, a, true)
	settingsCall(a, settingsPath, finishBody("bad", ""), 400, t)
	settingsCall(a, settingsPath, finishBody(randomID(), ""), 409, t)
	settingsCall(a, settingsPath, finishBody(rev, ",\"Name\":\"\xff\""), 400, t)
	for _, bad := range []string{`,"Name":null`, `,"Name":""`, `,"Name":false`, `,"Name":"x","name":"y"`, `,"Volumes":[]`, `,"Name":"\u202e"`, `,"Name":"` + strings.Repeat("界", 41) + `"`} {
		settingsCall(a, settingsPath, finishBody(rev, bad), 400, t)
	}
	settingsCall(a, settingsPath, finishBody(rev, ""), 401, t, func(r *http.Request) { r.Header.Del("Cookie") })
	settingsCall(a, settingsPath, finishBody(rev, ""), 403, t, func(r *http.Request) { r.Header.Set("Origin", "https://other.invalid") })
	var winners atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			r := httptest.NewRequest("POST", settingsPath, strings.NewReader(finishBody(rev, fmt.Sprintf(`,"Name":"Host %d"`, i))))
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
		t.Fatal("expected exactly one completion")
	}
	welcomeRevision(t, a, false)
}
