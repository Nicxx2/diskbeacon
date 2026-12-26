package beacon

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

type liveConnections map[string]*webConnection
type webConnection struct {
	discovered chan []location
	spec       connectionSpec
	link       *link
	revision   string
	ctx        context.Context
	cancel     context.CancelFunc
	alerts     map[string]*webSlot
	ready      chan *webSlot
}
type webAlert struct {
	target *target
	view   View
}
type webSlot struct{ pending atomic.Pointer[webAlert] }

type connectionDraft struct {
	spec            connectionSpec
	link            *link
	session, ticket string
	timer           *time.Timer
}
type webConnections struct {
	mu         sync.Mutex
	live       atomic.Pointer[liveConnections]
	drafts     map[string]*connectionDraft
	revision   map[string]string
	started    bool
	controller sync.Once
	dial       func(context.Context, string, string) (net.Conn, error)
}

func (w *webConnections) current() liveConnections {
	if p := w.live.Load(); p != nil {
		return *p
	}
	return nil
}
func (a *App) allLinks() []*link {
	return a.web.current().with(a.links)
}

// Take the revisions, visible services and queue peers from one snapshot.
func (book liveConnections) with(deployed []*link) []*link {
	if len(book) == 0 {
		return deployed
	}
	list := slices.Clone(deployed)
	for _, k := range []string{"ntfy", "qb", "sab"} {
		if entry := book[k]; entry != nil {
			list = append(list, entry.link)
		}
	}
	return list
}

var invalidConnection = errors.New("Check the service fields, drive selection and client paths.")

func cleanField(s string, n int) bool {
	return len(s) <= n && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (a *App) webKind(k string) bool {
	if k != "ntfy" && k != "qb" && k != "sab" {
		return false
	}
	for _, p := range a.cfg.Providers {
		if p.Kind == k {
			return false
		}
	}
	return true
}
func (a *App) hasDrive(id string, restore bool) bool {
	if a.target(id) != nil {
		return true
	}
	if !strings.HasPrefix(id, webDrive) || len(id) > 80 {
		return false
	}
	// Web drives are loaded after App.New. Never reassign a missing ID.
	if restore {
		return true
	}
	if a.drives == nil {
		return false
	}
	a.drives.mu.Lock()
	defer a.drives.mu.Unlock()
	return a.drives.live[id] != nil
}

func (a *App) validateConnection(s connectionSpec, restore bool) error {
	f := s.Fields
	u, e := endpoint(f.URL)
	if e != nil {
		return e
	}
	if !a.webKind(s.Kind) || !cleanField(s.Secret, 4096) || (s.Kind != "qb" && strings.ContainsAny(s.Secret, " ")) {
		return invalidConnection
	}
	if restore && (u.Scheme == "http" && !safeServiceIP(s.Pin, "http") || u.Scheme == "https" && s.Pin.IsValid()) {
		return invalidConnection
	}
	if s.Kind == "ntfy" {
		discoveryOnly := slices.Equal(f.Events, []string{newStorage})
		if !topicRE.MatchString(s.Topic) || len(f.Drives) == 0 && !discoveryOnly || len(f.Drives) > 64 ||
			len(f.Events) == 0 || len(f.Events) > 5 || !restore && a.discovery == nil && slices.Contains(f.Events, newStorage) ||
			!reflect.DeepEqual(f, connectionFields{URL: f.URL, Drives: f.Drives, Events: f.Events}) {
			return invalidConnection
		}
		for i, id := range f.Drives {
			if !a.hasDrive(id, restore) || slices.Contains(f.Drives[:i], id) {
				return invalidConnection
			}
		}
		for i, event := range f.Events {
			if !slices.Contains([]string{"Warning", "Critical", "Unavailable", "Normal", newStorage}, event) || slices.Contains(f.Events[:i], event) {
				return invalidConnection
			}
		}
		return nil
	}
	if s.Secret == "" || strings.TrimSpace(s.Secret) == "" || s.Topic != "" || f.Drives != nil || f.Events != nil || !a.hasDrive(f.Volume, restore) ||
		!cleanField(f.Username, 120) || (s.Kind == "qb" && !validLabel(f.Username)) || (s.Kind == "sab" && f.Username != "") {
		return invalidConnection
	}
	if !cleanField(f.Prefix, 512) || !cleanField(f.TempPrefix, 512) || !filepath.IsAbs(f.Prefix) || filepath.Clean(f.Prefix) != f.Prefix {
		return invalidConnection
	}
	if f.BufferGB == 0 {
		if f.TempVolume != "" || f.TempPrefix != "" || f.RepairGB != 0 || f.UnpackGB != 0 {
			return invalidConnection
		}
		return nil
	}
	// Only operator-marked mounts can ever pass protection validation.
	cfg := a.cfg
	cfg.Providers = []Provider{s.provider()}
	if cfg.Validate() != nil {
		return invalidConnection
	}
	return nil
}

func (a *App) connectionLink(s connectionSpec) *link {
	p := s.provider()
	p.web.dial = a.web.dial
	return newLink(p)
}
func (a *App) newWebConnection(s connectionSpec) *webConnection {
	ctx, cancel := context.WithCancel(a.ctx)
	l := a.connectionLink(s)
	_, l.saved, _ = l.secret()
	l.status = "Waiting for check"
	c := &webConnection{spec: s, link: l, revision: randomID(), ctx: ctx, cancel: cancel}
	if s.Kind == "ntfy" {
		l.status = "Alerts enabled"
		c.alerts = map[string]*webSlot{}
		c.ready = make(chan *webSlot, len(s.Fields.Drives))
		c.discovered = make(chan []location, 1)
		for _, id := range s.Fields.Drives {
			c.alerts[id] = &webSlot{}
		}
	}
	return c
}

// Bind a web approval to the operator's routes, including staging.
// A display name or a change to warning thresholds is not a new route.
func (a *App) connectionBinding(f connectionFields) string {
	ids := slices.Clone(f.Drives)
	if f.Volume != "" {
		ids = append(ids, f.Volume)
	}
	if f.TempVolume != "" {
		ids = append(ids, f.TempVolume)
	}
	routes := make([]string, 0, len(ids))
	for _, id := range ids {
		if t := a.target(id); t != nil {
			v := t.v
			routes = append(routes, digest(id, v.Path, v.Marker, v.RequireMount))
		} else {
			// Discovery IDs are random, never inferred from paths and never
			// eligible for control. A retired watch cannot be silently rebound.
			routes = append(routes, id)
		}
	}
	return digest(routes)
}
func (a *App) loadWebConnections() error {
	settings, e := a.state.loadConnections()
	if e != nil {
		return e
	}
	w := &a.web
	w.drafts = map[string]*connectionDraft{}
	w.revision = map[string]string{}
	book := liveConnections{}
	for k, s := range settings {
		if k != s.Kind || !a.webKind(k) {
			return errors.New("Saved connections conflict with the deployment. Check the original drives and service settings.")
		}
		c := a.newWebConnection(s)
		if s.Binding != a.connectionBinding(s.Fields) || a.validateConnection(s, true) != nil {
			// Keep the unresolved writer visible and block shared admission.
			// Storage monitoring and explicit edit/disconnect remain available.
			c.cancel()
			c.link.status = "Review drive mapping"
			c.link.saved = "retest"
			c.link.p.BufferGB = 0
			c.alerts = nil
		}
		book[k] = c
		w.revision[k] = c.revision
	}
	w.live.Store(&book)
	return nil
}
func (a *App) startProtection() {
	a.web.controller.Do(func() { a.wg.Go(a.controlLoop) })
}
func (a *App) startWeb(c *webConnection) {
	if !a.web.started || c.ctx.Err() != nil {
		return
	}
	if c.spec.Kind == "ntfy" {
		a.wg.Go(func() {
			for {
				select {
				case <-c.ctx.Done():
					return
				case batch := <-c.discovered:
					a.sendDiscovery(c, batch)
				case slot := <-c.ready:
					item := slot.pending.Swap(nil)
					c.link.deliverCurrent(c.ctx, a.serverName(), item.view, func() bool {
						if slot.pending.Load() != nil || a.web.current()["ntfy"] != c {
							return false
						}
						if strings.HasPrefix(item.view.ID, webDrive) {
							m := a.drives
							if m == nil {
								return false
							}
							m.mu.Lock()
							defer m.mu.Unlock()
							if w := m.live[item.view.ID]; w == nil || w.t != item.target || item.view.State != "Unavailable" && !m.current(w, item.view) {
								return false
							}
						}
						return item.target.alertCurrent(item.view, a.now)
					}, time.Second)
				}
			}
		})
		return
	}
	if c.spec.Fields.BufferGB > 0 {
		a.startProtection()
	}
	a.wg.Go(func() {
		for c.ctx.Err() == nil {
			c.link.refresh(c.ctx)
			select {
			case <-c.ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
	})
}

// Capture approval before publication. Coalesce each drive independently,
// and never send a relative path from a discovered storage location.
func (a *App) publishReading(t *target, v View) bool {
	c := a.web.current()["ntfy"]
	if a.state.publish(t, v) == nil {
		return false
	}
	if c != nil && slices.Contains(c.spec.Fields.Events, v.State) {
		if slot := c.alerts[v.ID]; slot != nil {
			if strings.HasPrefix(v.ID, webDrive) {
				v.Name = "Monitored drive"
				if len(c.spec.Fields.Drives) > 1 {
					v.Name = "Drive " + strconv.Itoa(1+slices.Index(c.spec.Fields.Drives, v.ID))
				}
				for _, choice := range a.drives.book.Choices {
					if choice.ID == v.ID && choice.Name != "" {
						v.Name = choice.Name
						break
					}
				}
			}
			if slot.pending.Swap(&webAlert{t, v}) == nil {
				c.ready <- slot
			}
		}
	}
	return true
}

type connectionRequest struct {
	Kind, Action, Revision, Ticket string
	Fields                         *connectionFields `json:",omitempty"`
	Topic, Secret                  string
}
type connectionReply struct {
	Revision  string
	Ticket    string            `json:",omitempty"`
	Fields    *connectionFields `json:",omitempty"`
	Protected []string          `json:",omitempty"`
}

func (w *webConnections) forget(k string) {
	if d := w.drafts[k]; d != nil {
		d.timer.Stop()
		d.link.client.CloseIdleConnections()
		delete(w.drafts, k)
	}
}
func (a *App) serveWebConnection(w http.ResponseWriter, r *http.Request, body []byte) {
	var in connectionRequest
	if decode(body, &in) != nil || !uniqueFields(body, true) || !a.webKind(in.Kind) {
		problem(w, 400, "Choose an editable connection.")
		return
	}
	cookie, e := r.Cookie("db_session")
	if e != nil {
		problem(w, 401, "Sign in to continue.")
		return
	}
	out, e := a.editConnection(r.Context(), cookie.Value, in)
	if e != nil {
		problem(w, 400, e.Error())
		return
	}
	respond(w, 200, out)
}

var staleDraft = errors.New("Settings changed or the test expired. Reopen this connection and test again.")

func (a *App) editConnection(parent context.Context, session string, in connectionRequest) (connectionReply, error) {
	var out connectionReply
	w := &a.web
	if !w.mu.TryLock() {
		return out, errors.New("Another connection check is running. Try again shortly.")
	}
	defer w.mu.Unlock()
	k := in.Kind
	current := w.current()[k]
	if !a.webKind(k) || a.ctx.Err() != nil {
		return out, invalidConnection
	}
	if w.revision[k] == "" {
		w.revision[k] = randomID()
	}
	out.Revision = w.revision[k]
	if in.Action != "test" && (in.Fields != nil || in.Secret != "" || in.Topic != "") {
		return out, invalidConnection
	}
	if in.Action == "open" {
		if current != nil {
			out.Fields = &current.spec.Fields
		}
		if k != "ntfy" {
			for _, v := range a.cfg.Volumes {
				if v.RequireMount && v.Marker != "" {
					out.Protected = append(out.Protected, v.ID)
				}
			}
		}
		return out, nil
	}
	if in.Revision != out.Revision {
		return out, staleDraft
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	d := w.drafts[k]
	if in.Action == "test" {
		w.forget(k)
		if in.Fields == nil {
			return out, invalidConnection
		}
		s := connectionSpec{Kind: k, Fields: *in.Fields, Topic: in.Topic, Secret: in.Secret}
		if e := a.validateConnection(s, false); e != nil {
			return out, e
		}
		s.Binding = a.connectionBinding(s.Fields)
		u, _ := endpoint(s.Fields.URL)
		if u.Scheme == "http" {
			ip, e := serviceIP(ctx, u)
			if e != nil {
				return out, addressError
			}
			s.Pin = ip
		}
		l := a.connectionLink(s)
		if l.action(ctx, nil, a.serverName(), "test") != nil || ctx.Err() != nil {
			l.client.CloseIdleConnections()
			return out, serviceErr
		}
		// A test needs only evidence, never retain a snapshot of the queue.
		l.jobs = nil
		d = &connectionDraft{spec: s, link: l, session: session, ticket: randomID()}
		d.timer = time.AfterFunc(5*time.Minute, func() {
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.drafts[k] == d {
				w.forget(k)
			}
		})
		w.drafts[k] = d
		out.Ticket = d.ticket
		return out, nil
	}
	if in.Action == "disconnect" {
		if current == nil {
			return out, staleDraft
		}
		w.forget(k)
		return out, a.commitConnection(ctx, k, nil)
	}
	if d == nil || d.session != session || in.Ticket != d.ticket {
		return out, staleDraft
	}
	if in.Action == "cancel" {
		w.forget(k)
		return out, nil
	}
	if time.Since(d.link.verified) > 5*time.Minute || a.validateConnection(d.spec, false) != nil || d.spec.Binding != a.connectionBinding(d.spec.Fields) {
		w.forget(k)
		return out, staleDraft
	}
	switch in.Action {
	case "send":
		if k != "ntfy" || d.link.confirmed {
			return out, invalidConnection
		}
		if d.link.action(ctx, nil, a.serverName(), "send") != nil || ctx.Err() != nil {
			w.forget(k)
			return out, errors.New("Delivery unconfirmed. Check the topic and token before testing again.")
		}
		return out, nil
	case "save":
		if k == "ntfy" && !d.link.confirmed {
			return out, errors.New("Send a test notification before saving.")
		}
		a.sessions.Lock()
		ok := a.sessions.tokens[session].After(a.now())
		a.sessions.Unlock()
		if !ok {
			return out, staleDraft
		}
		w.forget(k)
		return out, a.commitConnection(ctx, k, &d.spec)
	}
	return out, invalidConnection
}
func (a *App) commitConnection(ctx context.Context, k string, s *connectionSpec) error {
	w := &a.web
	g := a.guard
	if k != "ntfy" {
		g.invalidate()
		g.lane.Lock()
		defer g.lane.Unlock()
		if len(g.mode) > 0 || len(g.waiting) > 0 || len(g.held) > 0 {
			return errors.New("Review pending work and disable protection before changing download clients.")
		}
	}
	if bad, _, _ := a.state.snapshot(); bad || ctx.Err() != nil || a.ctx.Err() != nil {
		return noSnapshot
	}
	old := w.current()
	settings := map[string]connectionSpec{}
	next := liveConnections{}
	for kind, c := range old {
		if kind != k {
			next[kind] = c
			settings[kind] = c.spec
		}
	}
	if s != nil {
		settings[k] = *s
	}
	if a.state.saveConnections(settings) != nil {
		return errors.New("Could not save. Check the private state directory and connections key.")
	}
	if c := old[k]; c != nil {
		c.cancel()
		c.link.client.CloseIdleConnections()
	}
	w.revision[k] = randomID()
	if s != nil {
		next[k] = a.newWebConnection(*s)
		w.revision[k] = next[k].revision
	}
	w.live.Store(&next)
	if k != "ntfy" {
		g.disable("")
	}
	if s != nil {
		a.startWeb(next[k])
	}
	return nil
}
