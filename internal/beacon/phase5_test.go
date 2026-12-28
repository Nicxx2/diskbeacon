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

func TestN18PrivateEditor(t *testing.T) {
	l := webLab(t)
	l.subscribe(t, "test")
	old := l.app.web.current()["ntfy"]
	request := map[string]any{"Kind": "ntfy", "Action": "test", "Revision": old.revision, "ID": "ntfy", "Keep": true, "Name": "My alerts", "Fields": old.spec.Fields}
	b, _ := json.Marshal(request)
	reply := settingsCall(l.app, webPath, string(b), 200, t)
	var r connectionReply
	if json.Unmarshal([]byte(reply), &r) != nil || r.Ticket == "" || strings.Contains(reply, l.credential) || strings.Contains(reply, old.spec.Topic) {
		t.Fatal("expected a private, reusable test receipt")
	}
	if l.deliveries.Load() != 1 || l.app.web.current()["ntfy"] != old {
		t.Fatal("health check caused delivery or changed live route")
	}
}

// All requests terminate at an isolated loopback double. Topic names are
// generated to ensure no request or response contains a real subscription.
type routeLab struct {
	*connectionLab
	sent                 chan string
	stall                chan struct{}
	slow, reject, limit  atomic.Bool
	first, second, third string
}

func newRouteLab(t *testing.T) *routeLab {
	t.Helper()
	v := volume()
	a, e := New(Config{Server: "Workshop", Volumes: []Volume{v, {ID: "other", Name: "Other disk", Path: "/example-two"}}}, privateDir(t), "", "dev")
	if e != nil {
		t.Fatal(e)
	}
	dir := a.state.directory.Name()
	l := &routeLab{connectionLab: &connectionLab{app: a, dir: dir, credential: randomID()}, sent: make(chan string, 32), stall: make(chan struct{}), first: randomID(), second: randomID(), third: randomID()}
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.calls.Add(1)
		if r.URL.Path == "/v1/health" && r.Method == "GET" && r.Header.Get("Authorization") == "" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		var msg struct{ Topic, Title string }
		if r.URL.Path != "/" || r.Method != "POST" || json.NewDecoder(r.Body).Decode(&msg) != nil || r.URL.RawQuery != "" {
			t.Error("unexpected route")
			w.WriteHeader(404)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+l.credential {
			w.WriteHeader(401)
			return
		}
		if l.reject.Load() {
			http.Redirect(w, r, "/blocked", 307)
			return
		}
		if msg.Topic == l.first && l.slow.Load() {
			select {
			case <-l.stall:
			case <-r.Context().Done():
				return
			}
		}
		l.sent <- msg.Topic
		if l.limit.Load() && msg.Topic == l.first {
			w.WriteHeader(429)
			return
		}
		if !strings.HasPrefix(msg.Title, "Workshop · ") {
			t.Error("missing server name")
		}
		json.NewEncoder(w).Encode(map[string]string{"id": "receipt", "event": "message", "topic": msg.Topic})
	}))
	a.web.dial = func(ctx context.Context, n, addr string) (net.Conn, error) {
		if addr != "[fd00::7]:8080" {
			t.Error("address changed")
			return nil, addressError
		}
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	t.Cleanup(func() {
		if l.app != nil {
			l.app.Close()
		}
		select {
		case <-l.stall:
		default:
			close(l.stall)
		}
		srv.Close()
	})
	return l
}
func (l *routeLab) received(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-l.sent:
		if got != want {
			t.Fatal("wrong topic")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no delivery")
	}
}
func (l *routeLab) add(t *testing.T, name, topic string, drives []string, events ...string) string {
	t.Helper()
	in := connectionRequest{Kind: "ntfy", Action: "open", ID: newTopic}
	open := l.call(t, in, 200)
	in.Action = "test"
	in.Name = name
	in.Revision = open.Revision
	in.Topic = topic
	in.Secret = l.credential
	in.Fields = &connectionFields{URL: exampleService, Drives: drives, Events: events}
	ticket := l.call(t, in, 200).Ticket
	in = connectionRequest{Kind: "ntfy", ID: newTopic, Revision: open.Revision, Ticket: ticket, Action: "send"}
	l.call(t, in, 200)
	l.received(t, topic)
	in.Action = "save"
	l.call(t, in, 200)
	for k, c := range l.app.web.current() {
		if c.spec.Topic == topic {
			result := c.link.delivery.Load()
			if result == nil || result.at.IsZero() || result.status != "Test accepted by server" {
				t.Fatal("saved topic lost its last test result")
			}
			return k
		}
	}
	t.Fatal("missing topic")
	return ""
}
func (l *routeLab) action(k, action string) connectionRequest {
	return connectionRequest{Kind: "ntfy", ID: k, Revision: l.app.web.current()[k].revision, Action: action}
}

func TestN19TopicRouting(t *testing.T) {
	l := newRouteLab(t)
	a := l.app
	k := l.add(t, "Primary", l.first, []string{"test"}, "Critical")
	j := l.add(t, "Other", l.second, []string{"other"}, "Critical")
	shared := l.add(t, "Together", l.third, []string{"other", "test"}, "Warning", "Critical")
	book := a.web.current()
	if len(a.dashboard().Topics) != 3 || len(a.dashboard().Connections) != 1 {
		t.Fatal("dashboard destinations")
	}
	a.publishReading(a.target("test"), a.target("test").record(time.Now(), readGB(2), ""))
	if len(book[k].ready) != 1 || len(book[shared].ready) != 1 || len(book[j].ready) != 0 {
		t.Fatal("per-drive filters")
	}
	a.publishReading(a.target("other"), a.target("other").record(time.Now(), readGB(8), ""))
	if len(book[j].ready) != 0 || len(book[shared].ready) != 2 {
		t.Fatal("event filters")
	}
	a.publishReading(a.target("other"), a.target("other").record(time.Now(), readGB(2), ""))
	if len(book[j].ready) != 1 || len(book[shared].ready) != 2 {
		t.Fatal("queue coalescing")
	}
	l.slow.Store(true)
	a.web.started = true
	a.startWeb(book[k])
	a.startWeb(book[j])
	l.received(t, l.second)
	l.call(t, l.action(shared, "disable"), 200)
	if book[shared].ctx.Err() == nil || !a.web.current()[shared].spec.Disabled {
		t.Fatal("disable")
	}
	close(l.stall)
	l.received(t, l.first)
	l.call(t, l.action(shared, "probe"), 200)
	l.received(t, l.third)
	if !a.web.current()[shared].spec.Disabled {
		t.Fatal("probe activated disabled destination")
	}
	l.call(t, l.action(shared, "enable"), 200)
	if len(a.web.current()[shared].ready) != 0 {
		t.Fatal("enable replay")
	}
	d := a.dashboard()
	b, _ := json.Marshal(d)
	for _, s := range []string{l.first, l.second, l.third, l.credential} {
		if bytes.Contains(b, []byte(s)) {
			t.Fatal("secret in dashboard")
		}
	}
	l.call(t, l.action(k, "disconnect"), 200)
	if len(a.web.current()) != 2 || a.web.current()[j] != book[j] {
		t.Fatal("disconnect affected peer")
	}
}

func TestN20TopicEdits(t *testing.T) {
	l := newRouteLab(t)
	a := l.app
	k := l.add(t, "Main", l.first, []string{"test"}, "Critical")
	old := a.web.current()[k]
	if single := l.call(t, connectionRequest{Kind: "ntfy", Action: "open"}, 200); single.ID != k || single.Revision != old.revision {
		t.Fatal("legacy single route")
	}
	l.add(t, "Separate", l.third, []string{"other"}, "Critical")
	l.call(t, connectionRequest{Kind: "ntfy", Action: "open"}, 400)
	in := l.action(k, "test")
	in.Name = "Changed"
	in.Keep = true
	f := old.spec.Fields
	f.Drives = []string{"other"}
	f.Events = []string{"Unavailable", "Normal"}
	in.Fields = &f
	n := l.calls.Load()
	for _, bad := range []string{"http://[fd00::8]:8080", "https://other.invalid", exampleService + "/change"} {
		f.URL = bad
		l.call(t, in, 400)
	}
	f.URL = exampleService
	in.Secret = randomID()
	l.call(t, in, 400)
	in.Secret = ""
	in.Topic = l.second
	l.call(t, in, 400)
	in.Topic = ""
	if l.calls.Load() != n {
		t.Fatal("changed endpoint or credentials reached network")
	}
	reply := l.call(t, in, 200)
	save := l.action(k, "save")
	save.Ticket = reply.Ticket
	l.call(t, save, 400)
	send := save
	send.Action = "send"
	l.call(t, send, 200)
	l.received(t, l.first)
	if a.web.current()[k] != old {
		t.Fatal("pending draft activated")
	}
	l.call(t, save, 200)
	l.call(t, save, 400)
	l.call(t, in, 400)
	got := a.web.current()[k]
	if got.spec.Name != "Changed" || got.spec.Fields.Drives[0] != "other" || got.spec.Secret != l.credential || got.spec.Topic != l.first {
		t.Fatal("preserved details")
	}
	in = l.action(k, "test")
	in.Fields = &f
	in.Name = "Updates"
	in.Topic = l.second
	in.Secret = randomID()
	ticket := l.call(t, in, 200).Ticket
	send = l.action(k, "send")
	send.Ticket = ticket
	l.call(t, send, 400)
	save = send
	save.Action = "save"
	l.call(t, save, 400)
	if a.web.current()[k] != got {
		t.Fatal("invalid credentials replaced live subscription")
	}
	in.Secret = l.credential
	ticket = l.call(t, in, 200).Ticket
	send.Ticket = ticket
	l.call(t, send, 200)
	l.received(t, l.second)
	save.Ticket = ticket
	l.call(t, save, 200)
	if a.web.current()[k].spec.Topic != l.second || got.ctx.Err() == nil {
		t.Fatal("replacement")
	}
	l.reject.Store(true)
	l.call(t, l.action(k, "probe"), 400)
	if len(l.sent) != 0 || a.web.current()[k].link.delivery.Load().status != "Test unconfirmed" {
		t.Fatal("redirect or receipt")
	}
}
func TestN21TopicPersistence(t *testing.T) {
	l := newRouteLab(t)
	a := l.app
	// Legacy submissions create a single entry with no extra metadata.
	in := connectionRequest{Kind: "ntfy", Action: "open"}
	rev := l.call(t, in, 200).Revision
	f := connectionFields{URL: exampleService, Drives: []string{"test"}, Events: []string{"Critical"}}
	ticket := l.call(t, connectionRequest{Kind: "ntfy", Action: "test", Revision: rev, Topic: l.first, Secret: l.credential, Fields: &f}, 200).Ticket
	in = connectionRequest{Kind: "ntfy", Action: "send", Revision: rev, Ticket: ticket}
	l.call(t, in, 200)
	l.received(t, l.first)
	in.Action = "save"
	l.call(t, in, 200)
	old := a.web.current()["ntfy"]
	k := l.add(t, "Another", l.second, []string{"other"}, "Normal")
	// Old clients may never mutate or remove a route on a multi-topic instance.
	l.call(t, connectionRequest{Kind: "ntfy", Action: "disconnect", Revision: old.revision}, 400)
	if _, err := a.state.db.Exec("CREATE TRIGGER blocked BEFORE INSERT ON settings WHEN NEW.k='settings/connections/v1' BEGIN SELECT RAISE(ABORT,'disk offline'); END"); err != nil {
		t.Fatal(err)
	}
	disable := l.action("ntfy", "disable")
	l.call(t, disable, 400)
	if a.web.current()["ntfy"] != old || old.ctx.Err() != nil {
		t.Fatal("failed transaction altered route")
	}
	if _, err := a.state.db.Exec("DROP TRIGGER blocked"); err != nil {
		t.Fatal(err)
	}
	l.call(t, disable, 400)
	if bad, _, _ := a.state.snapshot(); !bad {
		t.Fatal("state failure must block subsequent writes")
	}
	a.Close()
	l.app = nil
	a, err := New(a.cfg, l.dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	l.app = a
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	if current := a.web.current()["ntfy"]; current == nil || current.spec.Disabled || current.spec.Topic != l.first || a.web.current()[k].spec.Topic != l.second {
		t.Fatal("failed transaction did not roll back")
	}
	l.call(t, disable, 400)
	disable = l.action("ntfy", "disable")
	l.call(t, disable, 200)
	if !a.web.current()["ntfy"].spec.Disabled {
		t.Fatal("preference not saved")
	}
	for _, file := range []string{"diskbeacon.db"} {
		b, e := os.ReadFile(filepath.Join(l.dir, file))
		if e != nil || bytes.Contains(b, []byte(l.first)) || bytes.Contains(b, []byte(l.second)) || bytes.Contains(b, []byte(l.credential)) {
			t.Fatal("unsafe database")
		}
	}
	a.Close()
	l.app = nil
	next, err := New(a.cfg, l.dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	l.app = next
	if len(next.web.current()) != 2 || next.web.current()[k].spec.Topic != l.second || next.web.current()["ntfy"].spec.Topic != l.first || !next.web.current()["ntfy"].spec.Disabled || len(l.sent) > 0 {
		t.Fatal("restored destinations")
	}
	next.sessions.tokens["test"] = time.Now().Add(time.Hour)
	l.call(t, disable, 400)
	key := filepath.Join(l.dir, webKeyFile)
	if err := os.Rename(key, key+".lost"); err != nil {
		t.Fatal(err)
	}
	l.call(t, l.action(k, "disconnect"), 400)
	if next.web.current()[k] == nil {
		t.Fatal("lost key caused removal")
	}
	if _, err := os.Stat(key); !os.IsNotExist(err) {
		t.Fatal("key regenerated")
	}
}

func TestN22TopicLimits(t *testing.T) {
	l := newRouteLab(t)
	k := l.add(t, "Primary", l.first, []string{"test"}, "Critical")
	in := connectionRequest{Kind: "ntfy", ID: newTopic, Action: "open"}
	in.Revision = l.call(t, in, 200).Revision
	in.Action = "test"
	in.Name = "Others"
	in.Topic = l.first
	in.Fields = &connectionFields{URL: "http://[fd00:0:0:0:0:0:0:7]:8080", Drives: []string{"other"}, Events: []string{"Normal"}}
	n := l.calls.Load()
	l.call(t, in, 400)
	in.Fields.URL = exampleService
	for _, topic := range []string{"", "..", "with space", "bad/path", strings.Repeat("x", 65), l.first} {
		in.Topic = topic
		l.call(t, in, 400)
	}
	in.Topic = l.second
	for _, name := range []string{"", "   ", "primary", "line\nbreak", strings.Repeat("x", 81), l.second} {
		in.Name = name
		l.call(t, in, 400)
	}
	if l.calls.Load() != n {
		t.Fatal("invalid destination probed")
	}
	l.call(t, l.action(k, "disable"), 200)
	in.Topic = l.first
	in.Name = "Another"
	l.call(t, in, 400)
	for i := 1; i < maxTopics; i++ {
		l.add(t, fmt.Sprintf("Alerts %d", i), randomID(), []string{"test"}, "Normal")
	}
	l.call(t, connectionRequest{Kind: "ntfy", ID: newTopic, Action: "open"}, 400)
	if n := len(l.app.dashboard().Topics); n != maxTopics {
		t.Fatalf("expected eight topics, got %d", n)
	}
	same := connectionSpec{Kind: "ntfy", Topic: "example", Fields: connectionFields{URL: "https://SERVER.example:443"}}
	alias := same
	alias.Fields.URL = "https://server.example"
	if same.destination() != alias.destination() {
		t.Fatal("same effective destination")
	}
}

func TestN23IndependentRetries(t *testing.T) {
	l := newRouteLab(t)
	a := l.app
	k := l.add(t, "One", l.first, []string{"test"}, "Critical")
	j := l.add(t, "Two", l.second, []string{"test"}, "Critical")
	l.limit.Store(true)
	a.web.started = true
	a.startWeb(a.web.current()[k])
	drive := a.target("test")
	a.publishReading(drive, drive.record(time.Now(), readGB(2), ""))
	l.received(t, l.first)
	l.call(t, l.action(k, "disable"), 200)
	a.startWeb(a.web.current()[j])
	l.received(t, l.second)
	select {
	case <-l.sent:
		t.Fatal("retry after disabling")
	case <-time.After(1150 * time.Millisecond):
	}
	if len(a.web.current()[k].ready) != 0 || a.web.current()[k].ctx.Err() == nil {
		t.Fatal("disabled route stayed live")
	}
}

func TestN24ConcurrentTopicChecks(t *testing.T) {
	l := newRouteLab(t)
	a := l.app
	k := l.add(t, "One", l.first, []string{"test"}, "Warning")
	j := l.add(t, "Two", l.second, []string{"other"}, "Unavailable")
	l.slow.Store(true)
	req := l.action(k, "probe")
	done := make(chan error, 1)
	n := l.calls.Load()
	go func() { _, err := a.editConnection(context.Background(), "test", req); done <- err }()
	waitForDrive(t, func() bool { return l.calls.Load() == n+2 })
	l.call(t, req, 400)
	l.call(t, l.action(j, "probe"), 200)
	l.received(t, l.second)
	close(l.stall)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	l.received(t, l.first)
	a.sessions.Lock()
	delete(a.sessions.tokens, "test")
	a.sessions.Unlock()
	if _, err := a.editConnection(context.Background(), "test", req); err == nil {
		t.Fatal("expired session accepted")
	}
}
func TestN25TopicDiscovery(t *testing.T) {
	l := newRouteLab(t)
	a := l.app
	a.discovery = newDiscovery("/storage", nil)
	a.discovery.read = func() ([]location, bool, error) { return demoDisks, false, nil }
	var err error
	a.drives, err = newDriveManager(a, "/storage")
	if err != nil {
		t.Fatal(err)
	}
	a.discovery.after = a.drives.observeLocations
	a.discovery.request(time.Now())
	go a.discovery.run(a.ctx)
	waitForDrive(t, func() bool { return !a.discovery.snapshot(time.Now).Checking })
	id := l.add(t, "Arrivals", l.first, nil, newStorage)
	pressure := l.add(t, "Space", l.second, []string{"test"}, "Critical")
	both := l.add(t, "Both", l.third, []string{"other"}, newStorage, "Normal")
	a.drives.enableNotices()
	a.drives.observeLocations()
	book := a.web.current()
	if len(book[id].discovered) != 0 || len(book[both].discovered) != 0 {
		t.Fatal("initial discovery announced")
	}
	fresh := []location{{"private/location", "ext4", "8:3/7"}}
	setInventory(t, a, fresh)
	waitForDrive(t, func() bool { return len(book[id].discovered) == 1 && len(book[both].discovered) == 1 })
	if len(book[pressure].discovered) != 0 {
		t.Fatal("new storage sent to pressure-only route")
	}
	l.call(t, l.action(both, "disable"), 200)
	a.web.started = true
	a.startWeb(book[id])
	a.startWeb(book[both])
	l.received(t, l.first)
	setInventory(t, a, nil)
	setInventory(t, a, fresh)
	a.drives.observeLocations()
	if len(l.sent) != 0 || len(a.web.current()[both].discovered) != 0 {
		t.Fatal("unexpected replay")
	}
}

func TestN26TopicCancellation(t *testing.T) {
	l := newRouteLab(t)
	a := l.app
	k := l.add(t, "Original", l.first, []string{"test"}, "Critical")
	c := a.web.current()[k]
	in := l.action(k, "test")
	in.Keep = true
	in.Name = "New name"
	fields := c.spec.Fields
	in.Fields = &fields
	edit := l.action(k, "send")
	edit.Ticket = l.call(t, in, 200).Ticket
	cancel := edit
	cancel.Action = "cancel"
	l.call(t, cancel, 200)
	l.call(t, edit, 400)
	edit.Ticket = l.call(t, in, 200).Ticket
	a.web.drafts[k].link.verified = time.Now().Add(-6 * time.Minute)
	l.call(t, edit, 400)
	if len(l.sent) > 0 || a.web.current()[k] != c {
		t.Fatal("cancelled or expired draft used")
	}
	// Owner can deliberately change the receipt and test again after failure.
	edit.Ticket = l.call(t, in, 200).Ticket
	l.call(t, edit, 200)
	l.received(t, l.first)
	l.call(t, l.action(k, "disable"), 200)
	edit.Action = "save"
	l.call(t, edit, 400)
	if !a.web.current()[k].spec.Disabled {
		t.Fatal("stale edit overwrote explicit disable")
	}
}
