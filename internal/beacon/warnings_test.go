package beacon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const warningPath = "/api/settings/warnings"

func warningApp(t *testing.T, dir string) *App {
	t.Helper()
	v := volume()
	other := v
	other.ID, other.Path = "archive", "/archive"
	a, e := New(Config{Server: "Lab", Volumes: []Volume{v, other}}, dir, "", "dev")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(a.Close)
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	return a
}
func preference(v View, enabled bool, limits ...Rules) string {
	body := map[string]any{"ID": v.ID, "Revision": v.RulesRevision, "Enabled": enabled}
	if len(limits) > 0 {
		body["Rules"] = limits[0]
	}
	b, _ := json.Marshal(body)
	return string(b)
}

func TestU30DriveWarnings(t *testing.T) {
	dir := privateDir(t)
	a := warningApp(t, dir)
	d := a.targets[0]
	v := d.record(time.Now(), readGB(2), "")
	s := settingsCall(a, "/api/dashboard", "", 200, t)
	if !strings.Contains(s, "RulesRevision") || !validDigest(v.RulesRevision) || v.WarningsOff {
		t.Fatal("missing default or revision")
	}
	settingsCall(a, warningPath, preference(v, false), 200, t)
	settingsCall(a, warningPath, preference(v, true), 409, t)
	v = a.dashboard().Volumes[0]
	if !v.WarningsOff || a.dashboard().Volumes[1].WarningsOff || v.State != "Critical" || a.scan(d) == nil {
		t.Fatal("warning preference affected protection or another drive")
	}
	bad := Defaults()
	bad.Warning = 5
	settingsCall(a, warningPath, preference(v, true, bad), 400, t)
	if v.RulesRevision != d.view(time.Now()).RulesRevision {
		t.Fatal("failed write applied")
	}
	r := Rules{"GB", 5, 15, 20, 300, 30}
	settingsCall(a, warningPath, preference(v, true, r), 200, t)
	now := d.view(time.Now())
	if now.Rules != r || now.WarningsOff {
		t.Fatal("combined save")
	}
	settingsCall(a, warningPath, preference(now, false), 200, t)
	a.Close()
	b := warningApp(t, dir)
	after := b.targets[0].record(time.Now(), readGB(15), "")
	if !after.WarningsOff || after.Rules != r || after.State != "Warning" {
		t.Fatal("lost rules or threshold equality")
	}
	settingsCall(b, warningPath, preference(now, true), 409, t)
	if e := b.change(b.targets[0], Defaults()); e != nil {
		t.Fatal(e)
	}
	settingsCall(b, warningPath, preference(after, true), 409, t)
	if !b.dashboard().Volumes[0].WarningsOff {
		t.Fatal("legacy edit unmuted drive")
	}
}

func TestU31WarningBoundaries(t *testing.T) {
	a := warningApp(t, privateDir(t))
	d := a.targets[0]
	v := d.record(time.Now(), readGB(3), "")
	body := preference(v, false)
	settingsCall(a, warningPath, body, 401, t, func(r *http.Request) { r.Header.Del("Cookie") })
	settingsCall(a, warningPath, body, 403, t, func(r *http.Request) { r.Header.Set("Origin", "https://elsewhere.invalid") })
	settingsCall(a, warningPath+"?x=1", body, 400, t)
	for _, x := range []string{"{}", strings.Replace(body, "false", "null", 1), strings.Replace(body, "false", "0", 1), strings.Replace(body, "false", `false,"enabled":true`, 1), body[:len(body)-1] + `,"Rules":null}`, body[:len(body)-1] + `,"Path":"/other"}`} {
		settingsCall(a, warningPath, x, 400, t)
	}
	settingsCall(a, warningPath, strings.Replace(body, "test", "archive", 1), 409, t)
	d.record(time.Now(), Reading{}, "Missing")
	settingsCall(a, warningPath, body, 409, t)
	d.record(time.Now().Add(-time.Hour), readGB(70), "")
	settingsCall(a, warningPath, body, 409, t)
	changed := readGB(70)
	changed.Identity = "replacement"
	d.record(time.Now(), changed, "")
	settingsCall(a, warningPath, body, 409, t)
	if d.view(time.Now()).WarningsOff {
		t.Fatal("ignored boundaries")
	}
}

func TestS35QuietMonitoring(t *testing.T) {
	a := warningApp(t, privateDir(t))
	d := a.targets[0]
	state := a.state
	now := time.Now()
	v := d.record(now, readGB(4), "")
	if state.publish(d, v) == nil {
		t.Fatal("expected critical")
	}
	settingsCall(a, warningPath, preference(v, false), 200, t)
	if state.publish(d, v) != nil {
		t.Fatal("obsolete sample accepted")
	}
	at := now
	sample := func(free uint64, problem string) bool {
		at = at.Add(time.Second * 30)
		a.now = func() time.Time { return at }
		r := readGB(free)
		if free == 50 {
			r.Inodes = 100
			r.FreeInodes = 1
		}
		return state.publish(d, d.record(at, r, problem)) != nil
	}
	for _, n := range []uint64{5, 10, 50, 80, 80, 80, 80, 80, 80, 80, 80, 80, 80, 80, 2} {
		if sample(n, "") {
			t.Fatal("muted pressure or recovery dispatched")
		}
	}
	if len(a.dashboard().Events) != 1 {
		t.Fatal("new low-space incidents while muted")
	}
	if !sample(0, "Offline") || sample(0, "Offline") {
		t.Fatal("outage lost or repeated")
	}
	for range 10 {
		if sample(80, "") {
			t.Fatal("premature recovery")
		}
	}
	if !sample(80, "") {
		t.Fatal("missing outage recovery")
	}
	if sample(2, "") {
		t.Fatal("pressure returned during mute")
	}
	settingsCall(a, warningPath, preference(d.view(at), true), 200, t)
	if !sample(2, "") || sample(2, "") || len(a.dashboard().History[v.ID]) < 2 {
		t.Fatal("rearm, deduplication or history")
	}
}

func TestS36WarningSelection(t *testing.T) {
	dir := privateDir(t)
	a := driveApp(t, dir)
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return a.dashboard().Volumes[0].Total != 0 })
	v := a.dashboard().Volumes[0]
	if !v.WarningsOff {
		t.Fatal("a new selection must start quiet")
	}
	settingsCall(a, warningPath, preference(v, true), 200, t)
	old := a.dashboard().Volumes[0]
	driveAction(t, a, "stop", v.ID)
	settingsCall(a, warningPath, preference(old, false), 404, t)
	a.Close()
	b := driveApp(t, dir)
	driveAction(t, b, "resume", v.ID)
	waitForDrive(t, func() bool { return b.dashboard().Volumes[0].Total != 0 })
	settingsCall(b, warningPath, preference(old, false), 409, t)
	if b.dashboard().Volumes[0].WarningsOff {
		t.Fatal("resume lost preference")
	}
}

func TestN10WarningRetries(t *testing.T) {
	a := warningApp(t, privateDir(t))
	d := a.targets[0]
	var sends atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		sends.Add(1)
		ioJSON(w, `{"id":"receipt","event":"message","topic":"alerts"}`)
	}))
	defer server.Close()
	l := newLink(Provider{Kind: "ntfy", URL: server.URL, Topic: "alerts"})
	for _, op := range []string{"test", "send", "save"} {
		if e := l.action(context.Background(), a.state, "fixture", op); e != nil {
			t.Fatal(e)
		}
	}
	s := &alertSlot{target: d}
	ready := make(chan *alertSlot, 1)
	v := d.record(time.Now(), readGB(1), "")
	s.queue(ready, v, l.approval.Load())
	settingsCall(a, warningPath, preference(v, false), 200, t)
	settingsCall(a, warningPath, preference(d.view(time.Now()), true), 200, t)
	(<-ready).send(a.ctx, l, "fixture", time.Now)
	if sends.Load() != 1 {
		t.Fatal("stale send crossed preferences")
	}
	s.queue(ready, d.view(time.Now()), l.approval.Load())
	(<-ready).send(a.ctx, l, "fixture", time.Now)
	if sends.Load() != 2 {
		t.Fatal("fresh send lost")
	}
}

func TestS37AtomicWarningEdit(t *testing.T) {
	a := warningApp(t, privateDir(t))
	d := a.targets[0]
	v := d.record(time.Now(), readGB(2), "")
	if _, e := a.state.db.Exec("CREATE TRIGGER blocked BEFORE INSERT ON settings WHEN NEW.k='rules/test' BEGIN SELECT RAISE(FAIL,'blocked'); END"); e != nil {
		t.Fatal(e)
	}
	r := Defaults()
	r.Warning = 9
	settingsCall(a, warningPath, preference(v, false, r), 503, t)
	var row json.RawMessage
	if e := a.state.get("warnings/test", &row); e != nil || row != nil || !a.dashboard().Degraded || d.view(time.Now()).RulesRevision != v.RulesRevision || d.view(time.Now()).WarningsOff || d.view(time.Now()).Rules != v.Rules {
		t.Fatal("partial settings commit")
	}
}

func TestU32WarningRace(t *testing.T) {
	a := warningApp(t, privateDir(t))
	d := a.targets[0]
	v := d.record(time.Now(), readGB(8), "")
	body := preference(v, false)
	replies := make(chan int, 12)
	for range cap(replies) {
		go func() {
			r := httptest.NewRequest("POST", "http://localhost"+warningPath, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-DiskBeacon", "1")
			r.AddCookie(&http.Cookie{Name: "db_session", Value: "test"})
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			replies <- w.Code
		}()
	}
	wins := 0
	for range cap(replies) {
		switch <-replies {
		case 200:
			wins++
		case 409:
		default:
			t.Fatal("unexpected response")
		}
	}
	if wins != 1 || !d.view(time.Now()).WarningsOff {
		t.Fatal("concurrent edits accepted")
	}
}

func TestN11ReturnWhileQuiet(t *testing.T) {
	a := warningApp(t, privateDir(t))
	d := a.targets[0]
	v := d.record(time.Now(), readGB(75), "")
	settingsCall(a, warningPath, preference(v, false), 200, t)
	observe := func(why string) bool { return a.state.publish(d, d.record(time.Now(), readGB(5), why)) != nil }
	if !observe("Unavailable") || observe("") {
		t.Fatal("outage silence or pressure on return")
	}
	settingsCall(a, warningPath, preference(d.view(time.Now()), true), 200, t)
	if !observe("") || observe("") {
		t.Fatal("re-enabled warnings missed low space after a muted return")
	}
}

func TestU33WarningNoOpAndExpiry(t *testing.T) {
	dir := privateDir(t)
	a := warningApp(t, dir)
	d := a.targets[0]
	v := d.record(time.Now(), readGB(20), "")
	writes := func() int {
		var n int
		if err := a.state.db.QueryRow("SELECT total_changes()").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := writes()
	settingsCall(a, warningPath, preference(v, true), 200, t)
	if d.view(time.Now()).RulesRevision != v.RulesRevision || writes() != before {
		t.Error("unchanged preference caused a write")
	}
	v = d.view(time.Now())
	settingsCall(a, warningPath, preference(v, false), 408, t, func(r *http.Request) {
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		*r = *r.WithContext(ctx)
	})
	if d.view(time.Now()).WarningsOff {
		t.Fatal("cancelled edit saved")
	}
	a.sessions.tokens["test"] = time.Now().Add(-time.Hour)
	settingsCall(a, warningPath, preference(v, false), 401, t)
	if d.view(time.Now()).WarningsOff {
		t.Fatal("expired edit")
	}
	if err := a.state.save("warnings/test", "false"); err != nil {
		t.Fatal(err)
	}
	a.Close()
	next, e := New(Config{Server: "Lab", Volumes: []Volume{volume()}}, dir, "", "dev")
	if e == nil {
		next.Close()
		t.Fatal("malformed preference loaded")
	}
}

func TestN12RetryAfterMute(t *testing.T) {
	a := warningApp(t, privateDir(t))
	d := a.targets[0]
	var sends atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		if sends.Add(1) == 2 {
			settingsCall(a, warningPath, preference(d.view(time.Now()), false), 200, t)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		ioJSON(w, `{"id":"receipt","event":"message","topic":"alerts"}`)
	}))
	defer server.Close()
	l := newLink(Provider{Kind: "ntfy", URL: server.URL, Topic: "alerts"})
	for _, op := range []string{"test", "send", "save"} {
		if e := l.action(context.Background(), a.state, "fixture", op); e != nil {
			t.Fatal(e)
		}
	}
	s := &alertSlot{target: d}
	ready := make(chan *alertSlot, 1)
	v := d.record(time.Now(), readGB(1), "")
	s.queue(ready, v, l.approval.Load())
	(<-ready).send(a.ctx, l, "fixture", time.Now)
	if sends.Load() != 2 || !d.view(time.Now()).WarningsOff {
		t.Fatal("mute failed to stop an in-progress retry")
	}
	// A new outage remains urgent and deliverable, even on a muted drive.
	v = d.record(time.Now(), Reading{}, "Unavailable")
	if a.state.publish(d, v) == nil {
		t.Fatal("no outage")
	}
	s.queue(ready, v, l.approval.Load())
	(<-ready).send(a.ctx, l, "fixture", time.Now)
	if sends.Load() != 3 {
		t.Fatal("missed outage")
	}
}

func TestS38PreferenceRestart(t *testing.T) {
	dir := privateDir(t)
	a := warningApp(t, dir)
	d := a.targets[0]
	v := d.record(time.Now(), readGB(3), "")
	if a.state.publish(d, v) == nil {
		t.Fatal("missing initial alert")
	}
	settingsCall(a, warningPath, preference(v, false), 200, t)
	a.Close()
	custom := volume()
	r := Defaults()
	r.Warning = 8
	custom.Rules = &r
	b, e := New(Config{Server: "Lab", Volumes: []Volume{custom}}, dir, "", "dev")
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	b.sessions.tokens["test"] = time.Now().Add(time.Hour)
	d = b.targets[0]
	v = d.record(time.Now(), readGB(7), "")
	if !v.WarningsOff || v.Rules != r || v.State != "Critical" || b.state.publish(d, v) != nil || b.scan(d) == nil {
		t.Fatal("changed startup limits or muted restart bypassed safety")
	}
	if err := os.Rename(filepath.Join(dir, "diskbeacon.db"), filepath.Join(dir, "offline")); err != nil {
		t.Fatal(err)
	}
	settingsCall(b, warningPath, preference(v, true), 503, t)
	if !d.view(time.Now()).WarningsOff || !b.dashboard().Degraded {
		t.Fatal("failed save changed the live preference")
	}
}

func TestS39WarningShrink(t *testing.T) {
	a := driveApp(t, privateDir(t))
	// Change the simulated filesystem itself. A rule save wakes the real
	// sampler, so a one-off injected reading could immediately be replaced.
	var phase atomic.Int32
	inspect := a.drives.inspect
	a.drives.inspect = func(v Volume) (Reading, string, string) {
		r, key, why := inspect(v)
		switch phase.Load() {
		case 1:
			r.Total = 16 * GB
			r.Available = 10 * GB
		case 2:
			return Reading{}, "", "Test outage"
		}
		return r, key, why
	}
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	read := func() View { return a.dashboard().Volumes[0] }
	waitForDrive(t, func() bool { return read().Total == 100*GB })
	v := read()
	phase.Store(1)
	settingsCall(a, warningPath, preference(v, true, Rules{"GB", 5, 15, 20, 300, 30}), 200, t)
	waitForDrive(t, func() bool { return read().Reason == "Limits exceed capacity" })
	v = read()
	if v.State != "Unavailable" {
		t.Fatal("not a reduced filesystem")
	}
	phase.Store(2)
	settingsCall(a, warningPath, preference(v, true, Defaults()), 200, t)
	waitForDrive(t, func() bool { return read().Reason == "Test outage" })
	v = read()
	if v.Rules != Defaults() {
		t.Fatal("could not repair invalidated limits")
	}
	settingsCall(a, warningPath, preference(v, false), 409, t)
}

func TestMultiDriveRules(t *testing.T) {
	for _, tc := range []string{"save", "switch", "timing", "stale", "duplicate", "missing", "small", "rollback", "cancel"} {
		t.Run(tc, func(t *testing.T) {
			dir := privateDir(t)
			a := warningApp(t, dir)
			first, second := a.targets[0], a.targets[1]
			v := first.record(time.Now(), readGB(5), "")
			reading := readGB(5)
			if tc == "small" {
				reading.Total = 10 * GB
			}
			other := second.record(time.Now(), reading, "")
			r := Rules{"GB", 3, 7, 17, 600, 60}
			target := map[string]string{"ID": other.ID, "Revision": other.RulesRevision}
			edit := map[string]any{"ID": v.ID, "Revision": v.RulesRevision, "Enabled": false, "Rules": r, "Also": []any{target}}
			status := 200
			switch tc {
			case "switch":
				delete(edit, "Rules")
				edit["CopyWarnings"] = true
			case "timing":
				edit["CopyTiming"] = true
			case "stale":
				target["Revision"] = randomID()
				status = 409
			case "duplicate":
				target["ID"] = v.ID
				status = 400
			case "missing":
				target["ID"] = "other"
				status = 404
			case "small":
				status = 400
			case "cancel":
				status = 408
			case "rollback":
				// archive sorts before test. Fail the second drive inside the transaction.
				if _, e := a.state.db.Exec("CREATE TRIGGER blocked BEFORE INSERT ON settings WHEN NEW.k='rules/test' BEGIN SELECT RAISE(FAIL,'blocked'); END"); e != nil {
					t.Fatal(e)
				}
				status = 503
			}
			b, _ := json.Marshal(edit)
			settingsCall(a, warningPath, string(b), status, t, func(req *http.Request) {
				if tc == "cancel" {
					ctx, cancel := context.WithCancel(req.Context())
					cancel()
					*req = *req.WithContext(ctx)
				}
			})
			after, peer := first.view(time.Now()), second.view(time.Now())
			if status != 200 {
				if v.RulesRevision != after.RulesRevision || peer.RulesRevision != other.RulesRevision || after.WarningsOff || peer.WarningsOff {
					t.Fatal("failed batch changed memory")
				}
				for _, id := range []string{v.ID, other.ID} {
					for _, k := range []string{"rules/", "warnings/"} {
						var raw json.RawMessage
						if e := a.state.get(k+id, &raw); e != nil || raw != nil {
							t.Fatal("failed batch persisted")
						}
					}
				}
				return
			}
			want := r
			if tc == "save" {
				want.Interval = other.Rules.Interval
				want.Dwell = other.Rules.Dwell
			}
			if tc == "switch" {
				want = other.Rules
				r = v.Rules
			}
			if !after.WarningsOff || after.Rules != r || peer.WarningsOff != (tc == "switch") || peer.Rules != want {
				t.Fatal("incorrect batch scope")
			}
			settingsCall(a, warningPath, string(b), 409, t)
			a.Close()
			restarted := warningApp(t, dir)
			if restarted.targets[1].view(time.Now()).Rules != want || !restarted.targets[0].view(time.Now()).WarningsOff {
				t.Fatal("lost batch after restart")
			}
		})
	}
}

func TestConcurrentGroupEdits(t *testing.T) {
	a := warningApp(t, privateDir(t))
	v := a.targets[0].record(time.Now(), readGB(20), "")
	peer := a.targets[1].record(time.Now(), readGB(20), "")
	start := make(chan struct{})
	result := make(chan int, 2)
	edit := func(one, two View, warn uint64) {
		r := Defaults()
		r.Warning = warn
		b, _ := json.Marshal(map[string]any{"ID": one.ID, "Revision": one.RulesRevision, "Enabled": true, "Rules": r, "Also": []warningRef{{two.ID, two.RulesRevision}}})
		req := httptest.NewRequest("POST", "http://localhost"+warningPath, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-DiskBeacon", "1")
		req.AddCookie(&http.Cookie{Name: "db_session", Value: "test"})
		w := httptest.NewRecorder()
		<-start
		a.ServeHTTP(w, req)
		result <- w.Code
	}
	go edit(v, peer, 8)
	go edit(peer, v, 9)
	close(start)
	codes := map[int]int{}
	for range 2 {
		select {
		case code := <-result:
			codes[code]++
		case <-time.After(5 * time.Second):
			t.Fatal("group edit blocked")
		}
	}
	if codes[200] != 1 || codes[409] != 1 || a.targets[0].view(time.Now()).Rules != a.targets[1].view(time.Now()).Rules {
		t.Fatal("competing rule sets interleaved")
	}
}
