package beacon

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"testing"
	"time"
)

// Exercise the browser's exact settings boundary. The synthetic server
// rejects any client command and verifies the credential used on each read.
func (l *connectionLab) clientEdit(t *testing.T, kind string) connectionRequest {
	t.Helper()
	open := l.call(t, connectionRequest{Kind: kind, Action: "open"}, 200)
	if !open.CanKeep || open.Fields == nil {
		t.Fatal("missing saved settings")
	}
	return connectionRequest{Kind: kind, Revision: open.Revision, Action: "test", Fields: open.Fields, Keep: true}
}
func (l *connectionLab) checkedEdit(t *testing.T, in connectionRequest) connectionRequest {
	t.Helper()
	r := l.call(t, in, 200)
	if r.Ticket == "" {
		t.Fatal("missing approval")
	}
	return connectionRequest{Kind: in.Kind, Revision: in.Revision, Action: "save", Ticket: r.Ticket}
}

func TestC11ClientEdit(t *testing.T) {
	l := webLab(t)
	a := l.app
	for _, k := range []string{"qb", "sab"} {
		l.credential = randomID()
		l.call(t, l.test(t, k, 0), 200)
		original := a.web.current()[k]
		in := l.clientEdit(t, k)
		if in.Fields.URL != exampleService || in.Fields.Prefix != "/downloads" || in.Fields.Username != original.spec.Fields.Username {
			t.Fatal("missing non-secret settings")
		}
		in.Fields.Prefix = "/other"
		save := l.checkedEdit(t, in)
		if a.web.current()[k] != original {
			t.Fatal("test changed live settings")
		}
		l.call(t, save, 200)
		l.call(t, save, 400)
		l.call(t, in, 400)
		current := a.web.current()[k]
		if original.ctx.Err() == nil || current.spec.Secret != l.credential || current.spec.Fields.Prefix != "/other" || current.link.p.PrivateRecovery || len(a.guard.mode) != 0 {
			t.Fatal("keep changed access or lost settings")
		}
		in = l.clientEdit(t, k)
		in.Keep = false
		l.credential = randomID()
		in.Secret = l.credential
		replace := l.checkedEdit(t, in)
		if a.web.current()[k] != current {
			t.Fatal("replacement applied before save")
		}
		l.call(t, replace, 200)
		if a.web.current()[k].spec.Secret != in.Secret {
			t.Fatal("replacement lost")
		}
	}
	a.Close()
	l.app = nil
	next, err := New(a.cfg, l.dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	for _, k := range []string{"qb", "sab"} {
		if next.web.current()[k].spec.Secret != a.web.current()[k].spec.Secret || next.web.current()[k].spec.Fields.Prefix != "/other" || len(next.guard.mode) != 0 {
			t.Fatal("restart changed settings")
		}
	}
}

func TestC12ClientIdentity(t *testing.T) {
	for _, k := range []string{"qb", "sab"} {
		t.Run(k, func(t *testing.T) {
			l := webLab(t)
			a := l.app
			rev := l.call(t, connectionRequest{Kind: k, Action: "open"}, 200).Revision
			l.call(t, connectionRequest{Kind: k, Action: "test", Revision: rev, Keep: true, Fields: &connectionFields{URL: exampleService, Volume: "test", Prefix: "/downloads"}}, 400)
			l.call(t, l.test(t, k, 0), 200)
			current := a.web.current()[k]
			before := l.calls.Load()
			for _, change := range []func(*connectionRequest){
				func(i *connectionRequest) { i.Fields.URL += "/proxy" },
				func(i *connectionRequest) { i.Fields.URL = "http://[fd00::8]:8080" },
				func(i *connectionRequest) { i.Fields.URL = "http://[fd00::7]:8181" },
				func(i *connectionRequest) { i.Fields.URL = "https://[fd00::7]:8080" },
				func(i *connectionRequest) { i.Fields.Username = "other" },
				func(i *connectionRequest) { i.Secret = randomID() },
				func(i *connectionRequest) { i.Topic = randomID() },
				func(i *connectionRequest) { i.Keep = false },
				func(i *connectionRequest) { i.Fields.Volume = "missing" },
				func(i *connectionRequest) { i.ID = "ntfy" },
				func(i *connectionRequest) { i.Name = "alias" },
				func(i *connectionRequest) { i.Revision = randomID() },
			} {
				in := l.clientEdit(t, k)
				change(&in)
				l.call(t, in, 400)
			}
			saved := current.spec
			current.spec.Pin = netip.MustParseAddr("fd00::8")
			l.call(t, l.clientEdit(t, k), 400)
			current.spec = saved
			stale := l.clientEdit(t, k)
			current.spec.Binding = randomID()
			if l.call(t, connectionRequest{Kind: k, Action: "open"}, 200).CanKeep {
				t.Fatal("invalid binding offered reuse")
			}
			l.call(t, stale, 400)
			current.spec = saved
			if l.calls.Load() != before {
				t.Fatal("invalid edit contacted service")
			}
			in := l.clientEdit(t, k)
			save := l.checkedEdit(t, in)
			l.reject.Store(true)
			before = l.calls.Load()
			l.call(t, in, 400)
			if l.calls.Load() != before+1 {
				t.Fatal("followed redirect")
			}
			l.call(t, save, 400)
			l.reject.Store(false)
			save = l.checkedEdit(t, in)
			a.sessions.tokens["second"] = time.Now().Add(time.Hour)
			if _, err := a.editConnection(context.Background(), "second", save); err == nil {
				t.Fatal("approval crossed sessions")
			}
			a.web.drafts[k].link.verified = time.Now().Add(-6 * time.Minute)
			l.call(t, save, 400)
			if a.web.current()[k] != current {
				t.Fatal("failed check replaced live credentials")
			}
		})
	}
}

func TestC13ClientProtection(t *testing.T) {
	t.Run("busy", func(t *testing.T) {
		l := webLab(t)
		save := l.test(t, "sab", 0)
		g := l.app.guard
		epoch := g.epoch.Load()
		done := make(chan error, 1)
		g.lane.Lock()
		go func() { _, err := l.app.editConnection(context.Background(), "test", save); done <- err }()
		select {
		case err := <-done:
			g.lane.Unlock()
			if err == nil || g.epoch.Load() != epoch || len(l.app.allLinks()) != 0 {
				t.Fatal("edit disturbed active decision")
			}
		case <-time.After(3 * time.Second):
			g.lane.Unlock()
			<-done
			t.Fatal("save blocked behind a running decision")
		}
	})
	for _, state := range []string{"mode", "held", "waiting", "Pending", "Uncertain"} {
		t.Run(state, func(t *testing.T) {
			l := webLab(t)
			l.call(t, l.test(t, "qb", 5), 200)
			save := l.test(t, "sab", 0)
			g := l.app.guard
			original := l.app.web.current()["qb"]
			switch state {
			case "mode":
				g.mode["qb"] = "preview"
			case "held":
				g.held["job"] = "qb"
			case "waiting":
				g.waiting = []*submission{{Kind: "qb"}}
			default:
				g.history = []actionEntry{{Result: state}}
			}
			epoch := g.epoch.Load()
			l.call(t, save, 400)
			l.call(t, connectionRequest{Kind: "qb", Action: "disconnect", Revision: original.revision}, 400)
			if g.epoch.Load() != epoch || l.app.web.current()["qb"] != original || len(l.app.allLinks()) != 1 {
				t.Fatal("blocked change interrupted controller")
			}
		})
	}
}

func TestC14ClientIsolation(t *testing.T) {
	l := webLab(t)
	a := l.app
	l.call(t, l.test(t, "sab", 0), 200)
	in := l.clientEdit(t, "sab")
	entered := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.web.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan error, 1)
	go func() { _, err := a.editConnection(ctx, "test", in); done <- err }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("did not check: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("no check")
	}
	if _, err := a.editConnection(ctx, "test", in); err == nil {
		t.Fatal("duplicate check")
	}
	if _, err := a.editConnection(ctx, "test", connectionRequest{Kind: "qb", Action: "open"}); err != nil {
		t.Error("one slow client blocked the other")
	}
	d := a.dashboard()
	b, _ := json.Marshal(d)
	if len(d.Volumes) != 1 || len(b) == 0 {
		t.Error("storage unavailable")
	}
	cancel()
	if <-done == nil || len(a.web.drafts) > 0 {
		t.Fatal("cancelled test approved")
	}
}

// Pending work must remain reviewable when a restart suspends the last
// mapping. Otherwise both the edit and the only way to unblock it disappear.
func TestC15ClientReview(t *testing.T) {
	l := webLab(t)
	a := l.app
	l.call(t, l.test(t, "qb", 5), 200)
	id := randomID()
	if err := a.state.save(journalKey, []actionEntry{{Kind: "qb", ID: id, Token: randomID(), Result: "Pending"}}); err != nil {
		t.Fatal(err)
	}
	a.Close()
	l.app = nil
	cfg := a.cfg
	cfg.Volumes[0].Path = "/changed"
	next, err := New(cfg, l.dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	d := next.dashboard()
	if d.Protection == nil || !d.Protection.Locked || d.Protection.History[0].ID != id {
		t.Fatal("command review hidden after mapping change")
	}
	next.sessions.tokens["test"] = time.Now().Add(time.Hour)
	c := next.web.current()["qb"]
	edit := connectionRequest{Kind: "qb", Action: "disconnect", Revision: c.revision}
	if _, err := next.editConnection(context.Background(), "test", edit); err == nil {
		t.Fatal("removed unresolved client")
	}
	if err := next.control(context.Background(), controlInput{Action: "review", Token: id}); err != nil {
		t.Fatal(err)
	}
	if _, err := next.editConnection(context.Background(), "test", edit); err != nil {
		t.Fatal(err)
	}
}

func TestC16ClientWatchRemoved(t *testing.T) {
	l := webLab(t)
	a := l.app
	item := volume()
	item.ID = webDrive + randomID()
	a.drives = &driveManager{app: a, live: map[string]*driveWatch{item.ID: {t: newTarget(item)}}}
	rev := l.call(t, connectionRequest{Kind: "sab", Action: "open"}, 200)
	in := connectionRequest{Kind: "sab", Action: "test", Revision: rev.Revision, Secret: l.credential, Fields: &connectionFields{
		URL: exampleService, Volume: item.ID, Prefix: "/downloads"}}
	l.call(t, l.checkedEdit(t, in), 200)
	open := connectionRequest{Kind: "sab", Action: "open"}
	if !l.call(t, open, 200).CanKeep {
		t.Fatal("missing Keep for unchanged mapping")
	}
	edit := l.clientEdit(t, "sab")
	edit.Fields.Volume = "test"
	save := l.checkedEdit(t, edit)
	before := l.calls.Load()
	delete(a.drives.live, item.ID)
	if l.call(t, open, 200).CanKeep {
		t.Error("offered reuse after losing original mapping")
	}
	l.call(t, save, 400)
	l.call(t, edit, 400)
	if before != l.calls.Load() || a.web.current()["sab"].spec.Fields.Volume != item.ID {
		t.Fatal("reused a stale source mapping")
	}
}
