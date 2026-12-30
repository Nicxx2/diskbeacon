package beacon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

func randomID() string { var b [32]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

type App struct {
	web           webConnections
	cfg           Config
	discovery     *discovery
	drives        *driveManager
	profile       atomic.Pointer[serverProfile]
	targets       []*target
	links         []*link
	scans         scans
	state         *State
	guard         *controller
	key           string
	setupVerifier string
	pair          *pairing
	quickSetup    bool
	version       string
	ctx           context.Context
	stop          context.CancelFunc
	wg            sync.WaitGroup
	sessions      auth
	read          Reader
	preflight     func(context.Context, []controlSource, string) bool
	now           func() time.Time
}

func New(c Config, dir, keyPath, version string) (*App, error) {
	return newApp(c, dir, keyPath, version, false)
}

func newApp(c Config, dir, keyPath, version string, paired bool) (*App, error) {
	if e := c.Validate(); e != nil {
		return nil, e
	}
	abs, e := filepath.Abs(dir)
	if e != nil {
		return nil, e
	}
	if dir != "" && keyPath != "" {
		keyPath, e = filepath.Abs(keyPath)
		if e != nil {
			return nil, e
		}
		for _, v := range c.Volumes {
			if below(v.Path, keyPath) {
				return nil, errors.New("setup code must be outside monitored paths")
			}
		}
	}
	for _, v := range c.Volumes {
		if dir != "" && (below(v.Path, abs) || below(abs, v.Path)) {
			return nil, errors.New("state must be separate from monitored trees")
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	a := &App{cfg: c, version: version, ctx: ctx, stop: stop, read: Sample, now: time.Now}
	a.preflight = a.refreshPool
	a.scans.results = map[string]Scan{}
	a.scans.complete = map[string]Scan{}
	a.sessions.tokens = map[string]time.Time{}
	if dir != "" {
		a.state, e = openState(abs)
		if e != nil {
			stop()
			return nil, e
		}
		defer func() {
			if e != nil {
				a.Close()
			}
		}()
		a.guard, e = newController(a.state)
		if e != nil {
			return nil, e
		}
		a.sessions.admin, e = a.state.readAdministrator()
		if e == nil && a.sessions.admin == nil && !paired {
			a.key, e = adminKey(abs, keyPath)
		}
		if e != nil {
			return nil, e
		}
	}
	for _, v := range c.Volumes {
		t := newTarget(v)
		if a.state != nil {
			if e = a.state.load(t); e != nil {
				return nil, e
			}
			var result Scan
			if e = a.state.get("scan/"+v.ID, &result); e != nil {
				return nil, e
			}
			if result.ID == v.ID {
				result = result.persistent()
				if t.expectedRoot == "" && t.expected == "" && v.Marker == "" {
					t.legacyRoot = result.Identity
				}
				a.scans.results[v.ID] = result
				if !result.Partial {
					a.scans.complete[v.ID] = result
				}
			}
		}
		a.targets = append(a.targets, t)
	}
	if a.state != nil {
		for _, p := range c.Providers {
			l := a.guard.link(p)
			if e = a.state.get("connection/"+p.Kind, &l.saved); e != nil {
				return nil, e
			}
			if l.saved != "" {
				_, fp, err := l.secret()
				if err != nil || fp != l.saved {
					// Keep the previously configured peer visible as unavailable.
					// Dropping it would silently spend a shared budget twice.
					l.saved = "retest"
					l.status = "Unavailable"
					a.links = append(a.links, l)
					continue
				}
				l.status = "Waiting for check"
				if p.Kind == "ntfy" {
					l.status = "Alerts enabled"
				}
			}
			a.links = append(a.links, l)
		}
		if e = a.loadWebConnections(); e != nil {
			return nil, e
		}
		if e = a.loadServerProfile(); e != nil {
			return nil, e
		}
	}
	return a, nil
}

type queuedAlert struct {
	view     View
	approval uint64
}

// Each sampler has a single slot. The channel contains at most one wakeup
// per target, even while the sender is backing off on another drive.
type alertSlot struct {
	target  *target
	pending atomic.Pointer[queuedAlert]
}

func (slot *alertSlot) queue(ready chan<- *alertSlot, v View, approval uint64) {
	if slot.pending.Swap(&queuedAlert{v, approval}) == nil {
		ready <- slot
	}
}

func (slot *alertSlot) send(ctx context.Context, l *link, server string, clock func() time.Time) {
	item := slot.pending.Swap(nil)
	l.deliverCurrent(ctx, server, item.view, func() bool {
		return l.approval.Load() == item.approval && slot.pending.Load() == nil &&
			slot.target.alertCurrent(item.view, clock)
	}, time.Second)
}

func (a *App) Start() {
	a.web.mu.Lock()
	a.web.started = true
	for _, c := range a.web.current() {
		a.startWeb(c)
	}
	a.web.mu.Unlock()
	if d := a.discovery; d != nil {
		if a.drives != nil {
			d.after = a.drives.observeLocations
			a.sessions.Lock()
			active := a.sessions.admin != nil && !a.profile.Load().Welcome
			a.sessions.Unlock()
			if active {
				a.drives.enableNotices()
			}
		}
		d.request(time.Now())
		go d.run(a.ctx)
		if a.drives != nil {
			a.drives.start()
		}
	}
	var ntfy *link
	for _, l := range a.links {
		if l.p.Kind == "ntfy" {
			ntfy = l
		}
	}
	ready := make(chan *alertSlot, len(a.targets))
	for _, l := range a.links {
		if l.p.BufferGB > 0 {
			a.startProtection()
			break
		}
	}
	for _, t := range a.targets {
		a.wg.Go(func() {
			slot := &alertSlot{target: t}
			t.loop(a.ctx, a.read, a.now, 4*time.Second, func(v View) {
				if a.state == nil {
					return
				}
				if v.State == "Critical" || v.State == "Unavailable" {
					a.scans.stop(v.ID)
				}
				var approval uint64
				if ntfy != nil {
					approval = ntfy.approval.Load()
				}
				if a.publishReading(t, v) && ntfy != nil {
					slot.queue(ready, v, approval)
				}
			})
		})
	}
	for _, l := range a.links {
		if l.p.Kind == "ntfy" {
			a.wg.Go(func() {
				for {
					select {
					case <-a.ctx.Done():
						return
					case slot := <-ready:
						slot.send(a.ctx, l, a.serverName(), a.now)
					}
				}
			})
		} else {
			a.wg.Go(func() {
				for {
					l.refresh(a.ctx)
					select {
					case <-a.ctx.Done():
						return
					case <-time.After(30 * time.Second):
					}
				}
			})
		}
	}
}
func (a *App) Close() {
	if a.pair != nil {
		a.sessions.Lock()
		a.retirePair()
		a.sessions.Unlock()
	}
	if a.drives != nil {
		a.drives.mu.Lock()
		a.stop()
		a.drives.mu.Unlock()
	} else {
		a.stop()
	}
	a.web.mu.Lock()
	for k := range a.web.drafts {
		a.web.forget(k)
	}
	for _, c := range a.web.current() {
		c.link.client.CloseIdleConnections()
	}
	a.web.mu.Unlock()
	a.wg.Wait()
	if a.state != nil {
		a.state.Close()
	}
}
func (a *App) target(id string) *target {
	for _, t := range a.targets {
		if t.v.ID == id {
			return t
		}
	}
	return nil
}
func (a *App) change(t *target, r Rules) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.awaitingIdentity() {
		return errors.New("Verify the original storage before changing drive rules.")
	}
	if e := r.Validate(t.obs.Total); e != nil {
		return e
	}
	if r.Unit == "GB" && t.obs.Total == 0 {
		return errors.New("Wait for a capacity reading before saving GB limits.")
	}
	if e := a.state.save("rules/"+t.v.ID, r); e != nil {
		return errors.New("Settings could not be saved. Check local state.")
	}
	t.rulesRevision = randomID()
	t.installRules(r)
	return nil
}
func (t *target) installRules(r Rules) {
	t.rules = r
	t.tr.Since = time.Time{}
	select {
	case t.wake <- struct{}{}:
	default:
	}
}
func (a *App) scan(t *target) error {
	s := &a.scans
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != "" {
		return errors.New("Another scan is running.")
	}
	t.mu.Lock()
	id := t.obs.Identity
	v := t.lockedView(a.now())
	t.mu.Unlock()
	if id == "" || v.State == "Unavailable" || v.State == "Critical" || v.State == "Stale" {
		return errors.New("Wait for a current reading above critical.")
	}
	now := a.now()
	prev := s.complete[t.v.ID]
	if prev.At.After(now) {
		// A correction can put the old baseline ahead of the start of
		// this scan, even if the clock catches up during the walk.
		prev = Scan{}
	}
	if elapsed := now.Sub(s.results[t.v.ID].At); elapsed >= 0 && elapsed < 5*time.Second {
		return errors.New("Wait five seconds before scanning again.")
	}
	if !a.state.scanReady() {
		return errors.New("Scanning is paused. Check local storage.")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	s.cancel = cancel
	s.current = t.v.ID
	ctx = s.track(ctx, t.v.ID)
	// A kernel read on a disconnected mount can outlive cancellation. Hold the
	// single scan slot until it returns, without blocking HTTP or shutdown.
	go func() {
		defer cancel()
		result := scanTree(ctx, t.v, id, 2_000_000)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.current = ""
		s.cancel = nil
		if a.ctx.Err() != nil {
			return
		}
		// Cancellation may race the final directory read. Only a complete
		// result can replace the baseline used for the next comparison.
		result.interrupted(ctx)
		compareScan(&result, prev)
		if !result.Partial {
			if err := a.state.save("scan/"+t.v.ID, result.persistent()); err != nil {
				result = Scan{ID: t.v.ID, Identity: id, At: time.Now().UTC(), Partial: true,
					Message: "Couldn’t save the scan. Check local storage before trying again."}
			} else {
				s.complete[t.v.ID] = result
			}
		}
		s.results[t.v.ID] = result
	}()
	return nil
}

type dashboard struct {
	AsOf                        time.Time
	Trend                       *trend            `json:",omitempty"`
	WebLinks                    map[string]string `json:",omitempty"`
	Server, Version, Scanning   string
	ScanEntries                 int            `json:",omitempty"`
	Management                  *driveMenu     `json:",omitempty"`
	Discovery                   *discoveryView `json:",omitempty"`
	Welcome                     string         `json:",omitempty"`
	Readonly, Degraded, Pending bool
	Volumes                     []View
	Events                      []Event
	History                     map[string][]Point
	Scans                       map[string]Scan
	Topics                      []topicInfo `json:",omitempty"`
	Connections                 []LinkInfo
	Projection                  *Plan
	Protection                  *protectionInfo `json:",omitempty"`
}

func (a *App) dashboard() dashboard {
	now := a.now()
	profile := a.profile.Load()
	d := dashboard{AsOf: now.UTC(), Server: a.profileName(profile), Version: a.version, Volumes: []View{}, Connections: []LinkInfo{}, Events: []Event{}, Readonly: a.state == nil}
	if a.state != nil {
		if a.discovery != nil {
			view := a.discovery.snapshot(time.Now)
			d.Discovery = &view
		}
		if profile != nil && profile.Welcome {
			d.Welcome = profile.Revision
		}
		d.Degraded, d.Events, d.History = a.state.snapshot()
		for id, points := range d.History {
			d.History[id] = visiblePoints(points, now)
		}
		// Keep disable and command review reachable even when all clients
		// are busy or a mapping needs to be verified after a restart.
		if p := a.guard.current.Load(); len(p.Modes) > 0 || p.Locked {
			d.Protection = p
		}
	}
	d.Scanning, d.Scans = a.scans.snapshot()
	d.ScanEntries = a.scans.progressFor(d.Scanning)
	pools := map[string]PoolBudget{}
	alias := map[string]string{}
	for _, t := range a.targets {
		// The sampler can finish while this request waits for SQLite.
		// Read the clock under the volume lock, after the latest sample.
		t.mu.Lock()
		v := t.lockedView(a.now())
		if t.awaitingIdentity() {
			// Hide prior evidence without mutating the shared state snapshot.
			delete(d.History, v.ID)
			delete(d.Scans, v.ID)
			events := make([]Event, 0, len(d.Events))
			for _, event := range d.Events {
				if event.ID != v.ID || event.State == "Unavailable" && event.Reason == v.Reason {
					events = append(events, event)
				}
			}
			d.Events = events
		}
		if x, ok := d.Scans[v.ID]; ok {
			if t.obs.Identity != x.Identity || x.At.After(now) {
				delete(d.Scans, v.ID)
			} else {
				x.Identity = ""
				d.Scans[v.ID] = x
			}
		}
		t.mu.Unlock()
		d.Volumes = append(d.Volumes, v)
		if v.Pool == "" {
			continue
		}
		alias[v.ID] = v.Pool
		p := pools[v.Pool]
		if p.Free == 0 && p.Reserve == 0 {
			p.Free = v.Available
		} else {
			p.Free = min(p.Free, v.Available)
		}
		reserve := v.Rules.Critical * GB
		if v.Rules.Unit == "%" {
			reserve = v.Total/100*v.Rules.Critical + (v.Total%100*v.Rules.Critical+99)/100
		}
		p.Reserve = max(p.Reserve, reserve)
		p.Unknown = p.Unknown || v.State != "Normal"
		pools[v.Pool] = p
	}
	var jobs []Job
	hasClient := false
	web := a.web.current()
	d.Topics = web.topics()
	for k, c := range web {
		if topicKey(k) && (len(d.Topics) != 1 || k != "ntfy" || c.spec.Disabled) {
			continue
		}
		if d.WebLinks == nil {
			d.WebLinks = map[string]string{}
		}
		d.WebLinks[k] = c.revision
	}
	for _, l := range web.with(a.links) {
		if !l.mu.TryLock() {
			// Website connections are immutable until swapped. Keep disconnect
			// available while a remote poll is slow, without using old queue data.
			if l.p.web != nil {
				d.Connections = append(d.Connections, LinkInfo{Kind: l.p.Kind, Status: "Checking…", Volume: l.p.Volume, BufferGB: l.p.BufferGB, TempVolume: l.p.TempVolume})
				if l.p.BufferGB > 0 {
					d.Protection = a.guard.current.Load()
				}
			}
			d.Pending = true
			continue
		}
		if l.saved != "" {
			d.Connections = append(d.Connections, LinkInfo{l.p.Kind, l.status, l.p.Volume, l.last, l.p.BufferGB, l.p.TempVolume, l.p.PrivateRecovery})
			if l.p.BufferGB > 0 {
				d.Protection = a.guard.current.Load()
			}
			if l.p.Kind != "ntfy" {
				hasClient = true
				for _, id := range []string{l.p.Volume, l.p.TempVolume} {
					if k := alias[id]; k != "" {
						p := pools[k]
						p.Buffer = max(p.Buffer, l.p.BufferGB*GB)
						pools[k] = p
					}
				}
				if l.status != "Monitor only" || now.Sub(l.last) > time.Minute {
					d.Pending = true
				}
				for _, j := range l.jobs {
					need := map[string]uint64{}
					for id, n := range j.Need {
						pool := alias[id]
						if pool == "" || ^uint64(0)-need[pool] < n {
							j.Unknown = true
							continue
						}
						need[pool] += n
					}
					j.Need = need
					jobs = append(jobs, j)
				}
			}
		}
		l.mu.Unlock()
	}
	if hasClient && !d.Pending {
		p := plan(pools, jobs)
		d.Projection = &p
	}
	a.appendDrives(&d)
	return d
}
func adminKey(dir, path string) (string, error) {
	if path == "" {
		path = filepath.Join(dir, "admin.key")
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e == nil {
			_, e = f.WriteString(randomID() + "\n")
			err := f.Close()
			if e != nil {
				return "", e
			}
			if err != nil {
				return "", err
			}
		} else if !os.IsExist(e) {
			return "", e
		}
	}
	b, e := readLocal(path, 65, true)
	if e != nil {
		return "", e
	}
	if len(b) == 65 && b[64] == '\n' {
		b = b[:64]
	}
	if _, e = hex.DecodeString(string(b)); len(b) != 64 || e != nil {
		return "", errors.New("admin key must be 32 random bytes encoded as hex")
	}
	return string(b), nil
}
