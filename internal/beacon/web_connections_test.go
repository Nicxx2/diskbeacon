package beacon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Simulate a private service without routing any traffic to a LAN. Only the
// final socket is substituted, after URL, address and pin validation.
const exampleService = "http://[fd00::7]:8080"
const webPath = "/api/settings/connection"

type connectionLab struct {
	app                         *App
	dir                         string
	credential                  string
	calls, deliveries, commands atomic.Int32
	reject                      atomic.Bool
	messages                    chan string
}

func webLab(t *testing.T) *connectionLab {
	t.Helper()
	v := volume()
	v.Marker = "test-marker"
	v.RequireMount = true
	dir := privateDir(t)
	a, e := New(Config{Server: "Workshop", Volumes: []Volume{v}}, dir, "", "dev")
	if e != nil {
		t.Fatal(e)
	}
	return webLabFor(t, a, dir)
}

func webLabFor(t *testing.T, a *App, dir string) *connectionLab {
	t.Helper()
	lab := &connectionLab{app: a, dir: dir, credential: randomID(), messages: make(chan string, 16)}
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lab.calls.Add(1)
		if lab.reject.Load() {
			http.Redirect(w, r, "/unexpected", 307)
			return
		}
		switch r.URL.Path {
		case "/v1/health":
			if r.Header.Get("Authorization") != "" {
				t.Error("credential on health check")
			}
			ioJSON(w, `{"healthy":true}`)
		case "/":
			var payload struct{ Topic, Title, Message string }
			if r.Header.Get("Authorization") != "Bearer "+lab.credential || json.NewDecoder(r.Body).Decode(&payload) != nil || payload.Topic != "synthetic-topic" {
				t.Error("invalid publish")
			}
			lab.messages <- payload.Title
			lab.deliveries.Add(1)
			ioJSON(w, `{"id":"receipt","event":"message","topic":"synthetic-topic"}`)
		case "/api/v2/auth/login":
			if r.PostFormValue("password") != lab.credential || r.PostFormValue("username") != "reader" {
				t.Error("login fields")
			}
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "example", Path: "/"})
		case "/api/v2/app/webapiVersion":
			fmt.Fprint(w, "2.11.0")
		case "/api/v2/torrents/info":
			if _, e := r.Cookie("SID"); e != nil {
				t.Error("session missing")
			}
			ioJSON(w, `[{"name":"Sample","state":"downloading","save_path":"/downloads","amount_left":123}]`)
		case "/api":
			if r.PostFormValue("mode") != "queue" || r.PostFormValue("apikey") != lab.credential || r.URL.RawQuery != "" {
				lab.commands.Add(1)
			}
			ioJSON(w, `{"queue":{"noofslots_total":1,"noofslots":1,"slots":[{"nzo_id":"abc","filename":"Sample","status":"Downloading"}]}}`)
		default:
			lab.commands.Add(1)
			http.Error(w, "unexpected", 400)
		}
	}))
	a.web.dial = func(ctx context.Context, n, addr string) (net.Conn, error) {
		if addr != "[fd00::7]:8080" {
			t.Error("unapproved address")
			return nil, addressError
		}
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	t.Cleanup(func() {
		if lab.app != nil {
			lab.app.Close()
		}
		srv.Close()
		if lab.commands.Load() != 0 {
			t.Error("unexpected command or redirect")
		}
	})
	return lab
}
func (l *connectionLab) call(t *testing.T, in connectionRequest, status int) connectionReply {
	t.Helper()
	b, _ := json.Marshal(in)
	reply := settingsCall(l.app, webPath, string(b), status, t)
	if strings.Contains(reply, l.credential) || strings.Contains(reply, "synthetic-topic") {
		t.Fatal("connection secret returned")
	}
	var out connectionReply
	if json.Unmarshal([]byte(reply), &out) != nil {
		t.Fatal("invalid reply")
	}
	return out
}
func (l *connectionLab) test(t *testing.T, k string, buffer uint64) connectionRequest {
	t.Helper()
	in := connectionRequest{Kind: k, Action: "open"}
	out := l.call(t, in, 200)
	f := connectionFields{URL: exampleService}
	in.Revision = out.Revision
	in.Action = "test"
	in.Secret = l.credential
	in.Fields = &f
	if k == "ntfy" {
		f.Drives = []string{"test"}
		f.Events = []string{"Critical", "Unavailable"}
		in.Topic = "synthetic-topic"
	} else {
		f.Volume = "test"
		f.Prefix = "/downloads"
		f.BufferGB = buffer
		if k == "qb" {
			f.Username = "reader"
		}
	}
	r := l.call(t, in, 200)
	if r.Ticket == "" {
		t.Fatal("missing ticket")
	}
	return connectionRequest{Kind: k, Revision: out.Revision, Ticket: r.Ticket, Action: "save"}
}

func TestN13WebReceipt(t *testing.T) {
	l := webLab(t)
	a := l.app
	in := l.test(t, "ntfy", 0)
	l.call(t, in, 400)
	if len(a.dashboard().Connections) != 0 || l.deliveries.Load() != 0 {
		t.Fatal("health alone enabled delivery")
	}
	in.Action = "send"
	l.reject.Store(true)
	l.call(t, in, 400)
	l.reject.Store(false)
	l.call(t, in, 400)
	in = l.test(t, "ntfy", 0)
	in.Action = "send"
	if _, e := a.editConnection(context.Background(), "different", in); e == nil {
		t.Fatal("session replay")
	}
	l.call(t, in, 200)
	l.call(t, in, 400)
	in.Action = "save"
	l.call(t, in, 200)
	l.call(t, in, 400)
	if len(a.dashboard().Connections) != 1 || l.deliveries.Load() != 1 {
		t.Fatal("activation")
	}
	in = l.test(t, "ntfy", 0)
	a.web.drafts["ntfy"].link.verified = time.Now().Add(-6 * time.Minute)
	in.Action = "send"
	l.call(t, in, 400)
	if len(a.dashboard().Connections) != 1 {
		t.Fatal("failed edit disconnected the previous service")
	}
}

func TestN14WebFilters(t *testing.T) {
	l := webLab(t)
	a := l.app
	in := l.test(t, "ntfy", 0)
	in.Action = "send"
	l.call(t, in, 200)
	select {
	case <-l.messages:
	case <-time.After(2 * time.Second):
		t.Fatal("missing test notification")
	}
	in.Action = "save"
	l.call(t, in, 200)
	c := a.web.current()["ntfy"]
	target := a.targets[0]
	for _, free := range []uint64{90, 8, 7} {
		a.publishReading(target, target.record(time.Now(), readGB(free), ""))
	}
	if len(c.ready) != 0 {
		t.Fatal("unselected event")
	}
	a.publishReading(target, target.record(time.Now(), readGB(2), ""))
	a.publishReading(target, target.record(time.Now(), readGB(1), ""))
	if len(c.ready) != 1 {
		t.Fatal("missing incident or duplicate")
	}
	a.web.started = true
	a.startWeb(c)
	select {
	case title := <-l.messages:
		if title != "Workshop · Test disk · Critical" {
			t.Fatal("wrong title")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no alert")
	}
	l.call(t, connectionRequest{Kind: "ntfy", Action: "disconnect", Revision: c.revision}, 200)
	if c.ctx.Err() == nil || a.web.current()["ntfy"] != nil {
		t.Fatal("disconnect")
	}
}

func TestS54WebDestinations(t *testing.T) {
	l := webLab(t)
	a := l.app
	for _, s := range []string{"http://127.0.0.1", "https://[::1]", "http://[::]", "https://169.254.169.254", "http://example.org:0", "https://example.org:2375", "https://service.example/a/..", "https://service.example/%2e", "https://service.example?x=1", "https://user@server", "http://[::ffff:127.0.0.1]", "https://[fe80::4]", "https://[fd00:ec2::254]", "https://example.org:99999", "https://localhost", "file:///tmp"} {
		if _, e := endpoint(s); e == nil {
			t.Error("unsafe address accepted")
		}
	}
	for _, raw := range []string{"https://ntfy.sh", "http://qbittorrent:8080", "https://host.example/sabnzbd", exampleService} {
		if _, e := endpoint(raw); e != nil {
			t.Error("valid address refused")
		}
	}
	const open = `{"Kind":"ntfy","Action":"open"}`
	settingsCall(a, webPath, open, 401, t, func(r *http.Request) { r.Header.Del("Cookie") })
	settingsCall(a, webPath, open, 403, t, func(r *http.Request) { r.Header.Set("Origin", "https://other.example") })
	for _, body := range []string{`{"Kind":"ntfy","Action":"open","SecretFile":"x"}`, `{"Kind":"ntfy","kind":"sab","Action":"open"}`, `{"Kind":"qb","Action":"test","Fields":{"PrivateRecovery":true}}`} {
		settingsCall(a, webPath, body, 400, t)
	}
	s := connectionSpec{Kind: "ntfy", Topic: "example", Fields: connectionFields{URL: exampleService, Events: []string{"Normal"}, Drives: []string{"test"}}}
	// No pin or a changed destination must fail before the injected dialer.
	if a.connectionLink(s).action(context.Background(), nil, "", "test") == nil {
		t.Fatal("pin bypass")
	}
	s.Fields.Events = []string{"Normal", "Normal"}
	if a.validateConnection(s, false) == nil {
		t.Fatal("duplicate event")
	}
	s.Fields.Events = []string{"Normal"}
	s.Fields.Drives = []string{"absent"}
	if a.validateConnection(s, false) == nil {
		t.Fatal("unknown drive")
	}
	a.cfg.Providers = []Provider{{Kind: "ntfy"}}
	settingsCall(a, webPath, open, 400, t)
	if l.calls.Load() != 0 {
		t.Fatal("unexpected service probe")
	}
}
func TestS55WebSecrets(t *testing.T) {
	l := webLab(t)
	a := l.app
	key := filepath.Join(l.dir, webKeyFile)
	in := l.test(t, "ntfy", 0)
	if _, e := os.Stat(key); !os.IsNotExist(e) {
		t.Fatal("key created before save")
	}
	in.Action = "send"
	l.call(t, in, 200)
	in.Action = "save"
	l.call(t, in, 200)
	b, e := os.ReadFile(filepath.Join(l.dir, "diskbeacon.db"))
	if e != nil || bytes.Contains(b, []byte(l.credential)) || bytes.Contains(b, []byte("synthetic-topic")) {
		t.Fatal("plaintext in state")
	}
	for _, p := range []string{"/api/dashboard", "/api/providers"} {
		reply := settingsCall(a, p, "", 200, t)
		if strings.Contains(reply, l.credential) || strings.Contains(reply, "synthetic-topic") || strings.Contains(reply, exampleService) {
			t.Fatal("settings leaked")
		}
	}
	l.call(t, connectionRequest{Kind: "ntfy", Action: "open"}, 200)
	a.Close()
	l.app = nil
	next, e := New(a.cfg, l.dir, "", "dev")
	if e != nil {
		t.Fatal(e)
	}
	l.app = next
	if s := next.web.current()["ntfy"]; s == nil || s.spec.Secret != l.credential || s.spec.Topic != "synthetic-topic" {
		t.Fatal("restart lost settings")
	}
	next.Close()
	l.app = nil
	if e = os.Remove(key); e != nil {
		t.Fatal(e)
	}
	if another, e := New(a.cfg, l.dir, "", "dev"); e == nil {
		another.Close()
		t.Fatal("missing key replaced")
	}
	if _, e = os.Stat(key); !os.IsNotExist(e) {
		t.Fatal("replacement key generated")
	}
}
func TestA42WebClients(t *testing.T) {
	for _, kinds := range [][]string{{"qb"}, {"sab"}, {"qb", "sab"}, {"sab", "qb"}} {
		l := webLab(t)
		a := l.app
		for _, kind := range kinds {
			in := l.test(t, kind, 0)
			l.call(t, in, 200)
			l.call(t, in, 400)
			a.web.current()[kind].link.refresh(context.Background())
		}
		d := a.dashboard()
		if len(d.Connections) != len(kinds) || d.Protection != nil || d.Projection == nil || len(d.Projection.Jobs) != len(kinds) {
			t.Fatal("wrong queue visibility")
		}
		if _, err := a.observeAll(context.Background()); err == nil {
			t.Fatal("monitor became a control source")
		}
		c := a.web.current()[kinds[0]]
		in := connectionRequest{Kind: kinds[0], Revision: c.revision, Action: "disconnect"}
		l.call(t, in, 200)
		l.call(t, in, 400)
		if len(a.allLinks()) != len(kinds)-1 {
			t.Fatal("independent removal")
		}
	}
}
func TestA43WebControlBoundary(t *testing.T) {
	l := webLab(t)
	a := l.app
	in := l.test(t, "qb", 5)
	l.call(t, in, 200)
	p := a.web.current()["qb"].link.p
	if p.PrivateRecovery || p.Independent || len(a.guard.mode) != 0 || p.BufferGB != 5 {
		t.Fatal("implicit control")
	}
	s := a.web.current()["qb"].spec
	s.Fields.Volume = webDrive + "unknown"
	if a.validateConnection(s, true) == nil {
		t.Fatal("managed drive acquired control")
	}
	s.Fields.Volume = "test"
	s.Fields.TempVolume = "test"
	if a.validateConnection(s, false) == nil {
		t.Fatal("missing temporary prefix")
	}
	a.guard.mode["qb"] = "preview"
	in = l.test(t, "sab", 5)
	l.call(t, in, 400)
	if len(a.allLinks()) != 1 || a.guard.mode["qb"] != "preview" {
		t.Fatal("active controller changed")
	}
	a.guard.disable("")
	in = l.test(t, "sab", 5)
	if e := os.Chmod(filepath.Join(l.dir, webKeyFile), 0644); e != nil {
		t.Fatal(e)
	}
	l.call(t, in, 400)
	if len(a.allLinks()) != 1 {
		t.Fatal("failed save became visible")
	}
}

func TestC08WebBusy(t *testing.T) {
	l := webLab(t)
	a := l.app
	in := l.test(t, "qb", 5)
	l.call(t, in, 200)
	c := a.web.current()["qb"]
	c.link.mu.Lock()
	d := a.dashboard()
	c.link.mu.Unlock()
	if !d.Pending || len(d.Connections) != 1 || d.Protection == nil || d.WebLinks["qb"] != c.revision {
		t.Fatal("busy connection lost its status, controls or revision")
	}
	settingsCall(a, webPath, `{"Kind":"ntfy","Action":"open","Fields":null}`, 400, t)
}
func TestN15WebManaged(t *testing.T) {
	l := webLab(t)
	a := l.app
	item := volume()
	item.ID = webDrive + randomID()
	item.Name = "private/mount"
	target := newTarget(item)
	m := &driveManager{app: a, live: map[string]*driveWatch{item.ID: {t: target}}}
	a.drives = m
	m.book.Choices = []driveChoice{{ID: item.ID, Relative: item.Name, Mode: "watch"}}
	f := connectionFields{URL: exampleService, Drives: []string{item.ID}, Events: []string{"Critical", "Unavailable"}}
	rev := l.call(t, connectionRequest{Kind: "ntfy", Action: "open"}, 200)
	test := l.call(t, connectionRequest{Kind: "ntfy", Action: "test", Revision: rev.Revision, Fields: &f, Topic: "synthetic-topic", Secret: l.credential}, 200)
	in := connectionRequest{Kind: "ntfy", Action: "send", Revision: rev.Revision, Ticket: test.Ticket}
	l.call(t, in, 200)
	select {
	case <-l.messages:
	case <-time.After(2 * time.Second):
		t.Fatal("missing test notification")
	}
	in.Action = "save"
	l.call(t, in, 200)
	c := a.web.current()["ntfy"]
	other := a.targets[0]
	a.publishReading(other, other.record(time.Now(), readGB(2), ""))
	if len(c.ready) != 0 {
		t.Fatal("unselected drive")
	}
	m.mu.Lock()
	a.publishReading(target, target.record(time.Now(), readGB(2), ""))
	if len(c.ready) != 1 || strings.Contains(c.alerts[item.ID].pending.Load().view.Name, "private") {
		m.mu.Unlock()
		t.Fatal("managed drive alert missing or path exposed")
	}
	delete(m.live, item.ID)
	m.mu.Unlock()
	a.web.started = true
	a.startWeb(c)
	until := time.Now().Add(time.Second)
	for c.alerts[item.ID].pending.Load() != nil && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if c.alerts[item.ID].pending.Load() != nil {
		t.Fatal("sender stalled")
	}
	a.Close()
	l.app = nil
	if len(l.messages) != 0 {
		t.Fatal("alert sent for removed watch")
	}
}
func TestC09WebConcurrent(t *testing.T) {
	l := webLab(t)
	a := l.app
	a.web.started = true
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				_ = a.dashboard()
			}
		}
	}()
	defer func() { close(stop); <-done }()
	for i := 0; i < 5; i++ {
		in := l.test(t, "qb", 0)
		l.call(t, in, 200)
		c := a.web.current()["qb"]
		l.call(t, connectionRequest{Kind: "qb", Action: "disconnect", Revision: c.revision}, 200)
		if c.ctx.Err() == nil {
			t.Fatal("old client remained active")
		}
	}
}

func TestC10WebMappingChange(t *testing.T) {
	l := webLab(t)
	a := l.app
	in := l.test(t, "qb", 5)
	l.call(t, in, 200)
	a.Close()
	l.app = nil
	cfg := a.cfg
	cfg.Volumes[0].Path = "/different"
	for _, volumes := range [][]Volume{cfg.Volumes, nil} {
		cfg.Volumes = volumes
		next, e := New(cfg, l.dir, "", "dev")
		if e != nil {
			t.Fatal("missing mapping prevented storage startup")
		}
		d := next.dashboard()
		next.Close()
		if len(d.Connections) != 1 || d.Connections[0].Status != "Review drive mapping" || d.Protection != nil || !d.Pending {
			t.Fatal("changed mapping reused saved authority")
		}
	}
}
