package beacon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// N05. A failed alert from an earlier incident must not be sent again
// just because the disk has since returned to the same severity.
func TestN05RecurringIncident(t *testing.T) {
	var posts atomic.Int32
	first, release := make(chan struct{}), make(chan struct{})
	accepted := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		var body struct{ Message string }
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid alert")
		}
		if body.Message == "Test notification" {
			ioJSON(w, `{"id":"receipt","event":"message","topic":"alerts"}`)
			return
		}
		if posts.Add(1) == 1 {
			close(first)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			w.WriteHeader(503)
			return
		}
		accepted <- body.Message
		ioJSON(w, `{"id":"receipt","event":"message","topic":"alerts"}`)
	}))
	defer srv.Close()
	p := Provider{Kind: "ntfy", URL: srv.URL, Topic: "alerts"}
	a, err := New(Config{Server: "fixture", Volumes: []Volume{volume()}, Providers: []Provider{p}}, privateDir(t), "", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var i atomic.Int32
	a.read = func(Volume) (Reading, string) {
		switch i.Add(1) {
		case 1:
			return readGB(1), ""
		case 2:
			return Reading{}, "unavailable"
		default:
			return readGB(2), ""
		}
	}
	for _, op := range []string{"test", "send", "save"} {
		if err := a.links[0].action(a.ctx, a.state, "fixture", op); err != nil {
			t.Fatal(err)
		}
	}
	a.Start()
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	select {
	case <-first:
	case <-ctx.Done():
		t.Fatal("missing initial alert")
	}
	for n := 2; n <= 3; n++ {
		a.targets[0].wake <- struct{}{}
		for {
			_, events, _ := a.state.snapshot()
			if len(events) >= n {
				break
			}
			select {
			case <-time.After(time.Millisecond):
			case <-ctx.Done():
				t.Fatal("storage worker stalled during ntfy outage")
			}
		}
	}
	close(release)
	select {
	case message := <-accepted:
		if !strings.Contains(message, "2.00 GB") {
			t.Fatal("old incident retried despite replacement")
		}
	case <-ctx.Done():
		t.Fatal("missing current alert")
	}
	a.stop()
	a.wg.Wait()
	if posts.Load() != 2 {
		t.Fatal("duplicate delivery", posts.Load())
	}
}

// A30. Changing another writer's approval after observation invalidates a
// shared budget. Never use a peer's missing secret to authorise a command.
func TestA30SharedApproval(t *testing.T) {
	t.Run("pool layouts", func(t *testing.T) {
		for _, kind := range []string{"qb", "sab"} {
			peer := "sab"
			if kind == "sab" {
				peer = "qb"
			}
			g := &controller{clients: map[string]*link{
				kind: newLink(Provider{Kind: kind}), peer: newLink(Provider{Kind: peer}),
			}}
			_, fp, err := g.clients[kind].secret()
			if err != nil {
				t.Fatal(err)
			}
			target := controlSource{Kind: kind, Client: fp, Drive: View{Pool: "final"}, Temp: &View{Pool: "work"}}
			for _, layout := range []struct {
				final, temp string
				independent bool
			}{
				{"final", "other", false}, {"other", "final", false},
				{"work", "other", false}, {"other", "work", false},
				{"separate", "other", true},
			} {
				stale := controlSource{Kind: peer, Client: "replaced", Drive: View{Pool: layout.final}, Temp: &View{Pool: layout.temp}}
				if g.approvalsCurrent(target, []controlSource{target, stale}) != layout.independent {
					t.Fatal("wrong peer scope", kind, layout)
				}
			}
		}
	})

	for _, action := range []string{"unchanged", "replaced", "removed"} {
		t.Run(action, func(t *testing.T) {
			f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
			a, _ := fakeApp(t, f)
			defer a.Close()
			if e := a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}); e != nil {
				t.Fatal(e)
			}
			sources, e := a.observeAll(a.ctx)
			if e != nil {
				t.Fatal(e)
			}
			key := filepath.Join(t.TempDir(), "peer")
			if e := os.WriteFile(key, []byte("synthetic"), 0600); e != nil {
				t.Fatal(e)
			}
			peer := newLink(Provider{Kind: "sab", SecretFile: key, Volume: "pool", Prefix: "/data", BufferGB: 1})
			_, fp, e := peer.secret()
			if e != nil {
				t.Fatal(e)
			}
			peer.saved = fp
			a.links = append(a.links, peer)
			a.guard.clients["sab"] = peer
			sources = append(sources, controlSource{Kind: "sab", VolumeID: "pool", Drive: sources[0].Drive, Buffer: GB, Client: fp})
			row, op := chooseAction(a.guard.decide(sources, a.now()), "")
			if op != "Pause" {
				t.Fatal("missing test hold", op)
			}
			switch action {
			case "removed":
				e = os.Remove(key)
			case "replaced":
				e = os.WriteFile(key, []byte("changed"), 0600)
			}
			if e != nil {
				t.Fatal(e)
			}
			e = a.perform(a.ctx, row, sources[0], op, sources)
			if action == "unchanged" {
				if e != nil || f.writes.Load() != 1 {
					t.Fatal("valid hold was blocked", e)
				}
			} else if e == nil || f.writes.Load() != 0 || a.guard.locked() || len(a.guard.held) != 0 {
				t.Fatal("sent a command with stale shared approval")
			}
		})
	}
}

// Approval belongs to the saved endpoint. Disconnecting and reconnecting
// even the same endpoint must not release an old pending notification.
func TestN06BacklogAndApproval(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		count.Add(1)
		ioJSON(w, `{"id":"receipt","event":"message","topic":"alerts"}`)
	}))
	defer srv.Close()
	state, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer state.Close()
	l := newLink(Provider{Kind: "ntfy", URL: srv.URL, Topic: "alerts"})
	ctx := context.Background()
	act := func(ops ...string) {
		t.Helper()
		for _, op := range ops {
			if err := l.action(ctx, state, "fixture", op); err != nil {
				t.Fatal(err)
			}
		}
	}
	act("test", "send", "save")
	ready := make(chan *alertSlot, 64)
	now := time.Now()
	for i := range cap(ready) {
		v := volume()
		v.ID = fmt.Sprintf("drive-%d", i)
		s := &alertSlot{target: newTarget(v)}
		for j := range 80 {
			reading := s.target.record(now, readGB(uint64(1+j%4)), "")
			s.queue(ready, reading, l.approval.Load())
		}
	}
	if len(ready) != 64 {
		t.Fatal("one pending alert per drive required")
	}
	act("disconnect", "test", "send", "save")
	if count.Swap(0) != 2 {
		t.Fatal("expected exactly two test notifications")
	}
	for range 64 {
		s := <-ready
		if s.pending.Load().view.Available != 4*GB {
			t.Fatal("wrong latest sample")
		}
		s.send(ctx, l, "fixture", time.Now)
		s.queue(ready, s.target.view(now), l.approval.Load())
	}
	if count.Load() != 0 {
		t.Fatal("old alerts crossed approval change")
	}
	for range 64 {
		(<-ready).send(ctx, l, "fixture", time.Now)
	}
	if count.Load() != 64 || len(ready) != 0 {
		t.Fatal("missing or duplicate current alerts")
	}
}

type outageTransport struct {
	attempts int
	status   int
}

func (o *outageTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	o.attempts++
	req.Body.Close()
	if o.status == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: o.status, Body: io.NopCloser(strings.NewReader(`{"id":"receipt","event":"message","topic":"alerts"}`))}, nil
}

func TestN07ExtendedOutage(t *testing.T) {
	l := newLink(Provider{Kind: "ntfy", URL: "http://127.0.0.1", Topic: "alerts"})
	_, fp, _ := l.secret()
	l.saved = fp
	tr := &outageTransport{}
	l.client.Transport = tr
	for i := range 2000 {
		tr.status = []int{429, 503, 0, 403, 500}[i%5]
		start := tr.attempts
		l.deliverCurrent(context.Background(), "fixture", View{State: "Critical"}, func() bool { return true }, 0)
		want := 1
		if tr.status == 429 || tr.status == 503 {
			want = 3
		}
		if tr.attempts-start != want || l.status != "Delivery unconfirmed" {
			t.Fatal("wrong retry policy", i, tr.attempts-start)
		}
	}
	tr.status = 200
	l.deliverCurrent(context.Background(), "fixture", View{State: "Normal"}, func() bool { return true }, 0)
	if tr.attempts != 3601 || l.status != "Accepted by server" {
		t.Fatal("failed to recover", tr.attempts)
	}
}

// A31. Two browser requests race to cancel the same waiting descriptor.
// Exactly one may consume it, even with separate authenticated sessions.
func TestA31ConcurrentTabs(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, _ := fakeApp(t, f)
	defer a.Close()
	for _, in := range []controlInput{{Kind: "qb", Action: "automatic"}, {Kind: "qb", Action: "stage", Name: "fixture.torrent", File: syntheticTorrent("fixture", 1000000)}} {
		if e := a.control(a.ctx, in); e != nil {
			t.Fatal(e)
		}
	}
	for _, id := range []string{"left", "right"} {
		a.sessions.tokens[id] = time.Now().Add(time.Hour)
	}
	body, _ := json.Marshal(controlInput{Action: "cancel", Token: a.guard.waiting[0].Token})
	start := make(chan struct{})
	replies := make(chan int, 2)
	for _, id := range []string{"left", "right"} {
		go func() {
			r := httptest.NewRequest("POST", "/api/control", bytes.NewReader(body))
			r.AddCookie(&http.Cookie{Name: "db_session", Value: id})
			r.Header.Set("X-DiskBeacon", "1")
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			<-start
			a.ServeHTTP(w, r)
			replies <- w.Code
		}()
	}
	close(start)
	first, second := <-replies, <-replies
	if !(first == 200 && second == 409 || first == 409 && second == 200) || len(a.guard.waiting) != 0 || len(a.guard.receipts) != 0 || f.writes.Load() != 0 {
		t.Fatal("stale or duplicate cancellation", first, second)
	}
}

// A32. A peer can accept a command and close its connection before sending
// the response. Both protocols must require review, including after restart.
func TestA32LostCommandReply(t *testing.T) {
	for _, kind := range []string{"qb", "sab"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			id := strings.Repeat("a", 40)
			if kind == "sab" {
				id = "SABnzbd_nzo_sample"
			}
			peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != "POST" || (kind == "qb" && (r.URL.Path != "/api/v2/torrents/stop" || r.FormValue("hashes") != id)) ||
					(kind == "sab" && (r.URL.Path != "/api" || r.FormValue("name") != "pause" || r.FormValue("value") != id)) {
					t.Error("unexpected operation")
				}
				conn, _, e := w.(http.Hijacker).Hijack()
				if e != nil {
					t.Error(e)
					return
				}
				conn.Close()
			}))
			defer peer.Close()
			secretFile := filepath.Join(t.TempDir(), "peer")
			if e := os.WriteFile(secretFile, []byte("synthetic"), 0600); e != nil {
				t.Fatal(e)
			}
			provider := Provider{Kind: kind, Username: "test", URL: peer.URL, Prefix: "/data", Volume: "pool", SecretFile: secretFile, BufferGB: 1}
			cfg := Config{Server: "fixture", Volumes: []Volume{testDrive()}, Providers: []Provider{provider}}
			dir := privateDir(t)
			a, e := New(cfg, dir, "", "test")
			if e != nil {
				t.Fatal(e)
			}
			func() {
				defer a.Close()
				l := a.links[0]
				_, fp, e := l.secret()
				if e != nil {
					t.Fatal(e)
				}
				l.saved = fp
				a.guard.mode[kind] = "pause"
				a.guard.clients[kind] = l
				v := a.targets[0].record(a.now(), fixtureReading(5), "")
				s := controlSource{Mode: "pause", Client: fp, Kind: kind, Drive: v, VolumeID: "pool", Buffer: GB, Queue: clientView{Jobs: []remoteJob{{ID: id, Stamp: "test", Bytes: GB, Eligible: true, Active: true}}}}
				sources := []controlSource{s}
				row, op := chooseAction(a.guard.decide(sources, a.now()), "")
				if op != "Pause" || a.perform(a.ctx, row, s, op, sources) != reviewRequired || !a.guard.locked() || len(a.guard.mode) != 0 || calls.Load() != 1 {
					t.Fatal("ambiguous response lost or retried", op, calls.Load())
				}
			}()
			reloaded, e := New(cfg, dir, "", "test")
			if e != nil {
				t.Fatal(e)
			}
			defer reloaded.Close()
			if !reloaded.guard.locked() || reloaded.control(reloaded.ctx, controlInput{Kind: kind, Action: "automatic"}) != reviewRequired || calls.Load() != 1 {
				t.Fatal("replayed after reopen")
			}
		})
	}
}

// R10. A newly arrived pair must never inherit an earlier pair's recovery
// timer. Alternate which queue is first across a shared staging outage.
func TestR10RepeatedArrivals(t *testing.T) {
	now := time.Now()
	src := []controlSource{splitSource(now, "qb", 80, 80), splitSource(now, "sab", 80, 80)}
	g := controller{}
	for cycle := range 1000 {
		name := fmt.Sprintf("job-%d", cycle)
		g.waiting = []*submission{queued(src[cycle%2].Kind, name, GB), queued(src[1-cycle%2].Kind, name, GB)}
		for step := range 3 {
			now = now.Add(5 * time.Second)
			for i := range src {
				s := &src[i]
				s.Drive.Good, s.Temp.Good = now, now
				s.Temp.State = "Normal"
				if step == 0 {
					s.Temp.State = "Unavailable"
				}
			}
			rows := g.decide(src, now)
			row, op := chooseAction(rows, "")
			if len(rows) != 2 || (step < 2 && op != "") || (step == 2 && (op != "Submit" || row.Token != g.waiting[0].Token)) ||
				(step == 0 && len(g.stable) != 0) || (step != 0 && len(g.stable) != 2) || len(g.deferred) != 0 || len(g.held) != 0 {
				t.Fatal("wrong admission or stale state", cycle, step, op)
			}
		}
	}
}
