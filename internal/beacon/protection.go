package beacon

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// A controller has exactly one decision lane per DiskBeacon process. Only
// a short cancellation lock is shared with the UI while network I/O runs.
type controller struct {
	lane             sync.Mutex
	interrupt        sync.Mutex
	cancel           context.CancelFunc
	epoch            atomic.Uint64
	current          atomic.Pointer[protectionInfo]
	wake             chan struct{}
	mode             map[string]string
	clients          map[string]*link
	held             map[string]string
	access           privateAccess
	recovery         map[string]recoveryLease
	excluded         map[string]bool
	overrideOverflow bool
	stable           map[string]fitWindow
	waiting          []*submission
	deferred         map[string]deferral
	receipts         []receipt
	history          []actionEntry
	last             time.Time
	retry            map[string]time.Time
	verifiedPool     map[string]string
}
type fitWindow struct {
	since time.Time
	route string
}
type actionEntry struct {
	TempPool                                                                        string       `json:",omitempty"`
	Parts                                                                           []budgetPart `json:",omitempty"`
	At                                                                              time.Time
	ID, Kind, Token, Client, Source, Pool, Revision, Before, Action, Reason, Result string
	Need, Available                                                                 uint64
}
type protectionInfo struct {
	Modes          map[string]string
	Rows           []protectionRow
	History        []actionEntry
	Message        string
	Checked        time.Time
	Locked         bool
	ExclusionsFull bool `json:",omitempty"`
}
type controlInput struct {
	Kind, Action, Token, Name string
	File                      []byte
}

const journalKey = "protection/journal"
const exclusionKey = "protection/exclusions"
const exclusionLimit = 4096

var exclusionsFull = errors.New("All 4,096 exclusions are in use. Disable protection and review the saved queues before clearing unmatched exclusions.")

var reviewRequired = errors.New("Check both queues and acknowledge the uncertain action first.")
var notReady = errors.New("No longer eligible. Refresh and check the current client and drive state.")

func newController(s *State) (*controller, error) {
	g := &controller{recovery: map[string]recoveryLease{}, retry: map[string]time.Time{}, verifiedPool: map[string]string{}, wake: make(chan struct{}, 1), mode: map[string]string{}, clients: map[string]*link{}, held: map[string]string{}, excluded: map[string]bool{}, stable: map[string]fitWindow{}}
	if e := s.get(journalKey, &g.history); e != nil {
		return nil, e
	}
	if e := s.get(exclusionKey, &g.excluded); e != nil || g.excluded == nil || len(g.excluded) > exclusionLimit || len(g.history) > 100 {
		return nil, noSnapshot
	}
	if e := g.loadReceipts(s); e != nil {
		return nil, e
	}
	for i, a := range g.history {
		if i > 0 && (a.Result == "Pending" || a.Result == "Uncertain") {
			return nil, noSnapshot
		}
		if a.Token == "" || a.ID == "" || a.Result != "Confirmed" && a.Result != "Uncertain" && a.Result != "Pending" && a.Result != "Reviewed" && a.Result != "Cancelled" {
			return nil, noSnapshot
		}
	}
	g.publish(nil, "")
	return g, nil
}
func (g *controller) locked() bool {
	return len(g.history) > 0 && (g.history[0].Result == "Pending" || g.history[0].Result == "Uncertain")
}
func (g *controller) publish(rows []protectionRow, msg string) {
	x := &protectionInfo{Modes: map[string]string{}, Message: msg, Checked: g.last, Rows: make([]protectionRow, 0, len(rows)+len(g.receipts)), History: append([]actionEntry{}, g.history...), Locked: g.locked()}
	x.ExclusionsFull = len(g.excluded) >= exclusionLimit
	for i := range x.History {
		x.History[i].Client = ""
	} // Never expose credential-derived fingerprints.
	for k, m := range g.mode {
		x.Modes[k] = m
	}
	for _, r := range rows {
		r.file = nil
		x.Rows = append(x.Rows, r)
	}
	// Keep staged items visible and cancellable even when an endpoint is offline.
	if len(rows) == 0 {
		for _, f := range g.waiting {
			x.Rows = append(x.Rows, protectionRow{Token: f.Token, Name: f.Name, Kind: f.Kind, Need: f.Bytes, Waiting: true, Decision: "Waiting", Reason: "Awaiting fresh evidence"})
		}
	}
	g.appendReceipts(x)
	g.current.Store(x)
}
func (g *controller) notify() {
	select {
	case g.wake <- struct{}{}:
	default:
	}
}
func (g *controller) invalidate() {
	g.interrupt.Lock()
	g.epoch.Add(1)
	if g.cancel != nil {
		g.cancel()
	}
	g.interrupt.Unlock()
}
func (g *controller) disable(kind string) {
	for k := range g.mode {
		if kind == "" || kind == k {
			delete(g.mode, k)
			delete(g.clients, k)
		}
	}
	clear(g.stable)
	if kind == "" {
		clear(g.verifiedPool)
		clear(g.retry)
	}
	// A previous session cannot grant permission to restart a paused job.
	for token, owner := range g.held {
		if kind == "" || owner == kind {
			delete(g.held, token)
			delete(g.recovery, token)
		}
	}
	// Drop only private, in-memory copies for the affected connection.
	keep := []*submission{}
	for _, f := range g.waiting {
		if kind != "" && kind != f.Kind {
			keep = append(keep, f)
		}
	}
	g.waiting = keep
	clear(g.deferred)
	g.publish(nil, "Disabled clients stay unchanged. Check existing holds in the client.")
	g.notify()
}
func (a *App) controlLoop() {
	g := a.guard
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-g.wake:
		case <-time.After(5 * time.Second):
		}
		if a.ctx.Err() != nil {
			return
		}
		g.lane.Lock()
		if len(g.mode) > 0 {
			a.tick(a.ctx, "")
		}
		g.lane.Unlock()
	}
}

func (a *App) control(ctx context.Context, in controlInput) error {
	g := a.guard
	if g == nil {
		return notReady
	}
	if in.Action != "stage" && in.Action != "resume" {
		g.invalidate()
	}
	generation := g.epoch.Load()
	g.lane.Lock()
	defer g.lane.Unlock()
	if in.Action != "disable" && (ctx.Err() != nil || generation != g.epoch.Load()) {
		return notReady
	}
	switch in.Action {
	case "disable":
		g.disable("")
		return nil
	case "monitor":
		if in.Kind != "qb" && in.Kind != "sab" {
			return notReady
		}
		g.disable(in.Kind)
		return nil
	case "review":
		if !g.locked() || g.history[0].ID != in.Token {
			return notReady
		}
		g.history[0].Result = "Reviewed"
		if a.state.save(journalKey, g.history) != nil {
			g.history[0].Result = "Uncertain"
			return noSnapshot
		}
		g.disable("")
		return nil
	}
	if g.locked() {
		return reviewRequired
	}
	if bad, _, _ := a.state.snapshot(); bad {
		return noSnapshot
	}
	switch in.Action {
	case "preview", "pause", "automatic", "managed":
		for _, l := range a.allLinks() {
			if l.p.Kind != in.Kind || l.p.BufferGB == 0 {
				continue
			}
			l.mu.Lock()
			defer l.mu.Unlock()
			_, fp, e := l.secret()
			if e != nil || fp != l.saved {
				return notReady
			}
			if in.Action == "managed" {
				if _, ok := g.access.stamp(l.p); !ok {
					return errors.New("Private recovery requires an isolated loopback listener without other API sessions. Use Auto queue for new submissions.")
				}
			}
			if g.mode[in.Kind] != in.Action {
				g.disable(in.Kind)
			}
			delete(g.retry, in.Kind)
			g.mode[in.Kind] = in.Action
			g.clients[in.Kind] = g.link(l.p)
			g.publish(nil, "Checking client capabilities and storage…")
			g.notify()
			return nil
		}
	case "prune":
		if len(g.mode) != 0 || len(g.excluded) != exclusionLimit || in.Kind != "" || in.Token != "" {
			return notReady
		}
		return a.pruneExclusions(ctx, generation)
	case "exclude":
		if len(g.excluded) >= exclusionLimit {
			return exclusionsFull
		}
		for _, r := range g.current.Load().Rows {
			if r.Token == in.Token && r.CanExclude {
				g.excluded[r.Token] = true
				if a.state.save(exclusionKey, g.excluded) != nil {
					delete(g.excluded, r.Token)
					// A failed veto must immediately revoke private restart
					// authority. Keep ordinary manual holds intact (A28).
					if g.mode["qb"] == "managed" || g.mode["sab"] == "managed" {
						g.disable("")
						g.publish(nil, "Protection disabled. Could not save the exclusion. Check both queues before rearming.")
					}
					return noSnapshot
				}
				delete(g.held, r.Token)
				delete(g.recovery, r.Token)
				g.publish(nil, "Job excluded. Any existing pause remains in place.")
				g.notify()
				return nil
			}
		}
	case "cancel":
		remaining, ok := g.withoutReceipt(in.Token)
		if !ok {
			return notReady
		}
		if a.state.save(receiptKey, remaining) != nil {
			return noSnapshot
		}
		g.receipts = remaining
		for i, f := range g.waiting {
			if f.Token == in.Token {
				g.waiting = append(g.waiting[:i:i], g.waiting[i+1:]...)
				break
			}
		}
		delete(g.stable, in.Token)
		delete(g.deferred, in.Token)
		g.publish(nil, "Waiting item removed. No client command sent.")
		g.notify()
		return nil
	case "resume":
		if in.Token != "" {
			return a.tick(ctx, in.Token)
		}
	case "stage":
		if !queueMode(g.mode[in.Kind]) || g.clients[in.Kind] == nil {
			return notReady
		}
		f, e := parseSubmission(in.Kind, in.Name, in.File)
		if e != nil {
			return e
		}
		n := len(f.Body)
		for _, w := range g.waiting {
			n += len(w.Body)
			if w.Token == f.Token || f.Hash != "" && w.Hash == f.Hash || w.Name == f.Name && w.Kind == f.Kind {
				return errors.New("Already waiting in DiskBeacon.")
			}
		}
		if n > 8<<20 || len(g.waiting) >= 32 {
			return errors.New("Waiting queue full. Limit 32 descriptors or 8 MiB.")
		}
		_, fp, e := g.clients[in.Kind].secret()
		if e != nil {
			return noSnapshot
		}
		f.Client = fp
		if e := a.remember(f, in.Token); e != nil {
			return e
		}
		delete(g.stable, f.Token)
		g.waiting = append(g.waiting, f)
		g.publish(nil, "Waiting for a stable fit. Keep your original file.")
		g.notify()
		return nil
	}
	return notReady
}

// Explicit local maintenance, under the decision lane with protection off.
// Never age out an exclusion or infer absence from the dashboard, which
// intentionally omits seeds, manual pauses and intermittently busy peers.
func (a *App) pruneExclusions(parent context.Context, generation uint64) error {
	g := a.guard
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	keep := make(map[string]bool)
	checked := false
	incomplete := errors.New("Could not verify every saved download queue. No exclusions were cleared.")
	for _, l := range a.allLinks() {
		if l.p.Kind == "ntfy" || l.saved == "" {
			continue
		}
		key, fp, err := l.secret()
		if err != nil || fp != l.saved || l.p.BufferGB == 0 {
			return incomplete
		}
		peer := newLink(l.p)
		defer peer.client.CloseIdleConnections()
		source := controlSource{Kind: l.p.Kind, Client: fp}
		// Retain the union. A single missing observation is insufficient.
		for range 2 {
			queue, err := peer.observeControl(ctx, key)
			if err != nil || queue.Processing || queue.IncompleteIdentity || ctx.Err() != nil {
				return incomplete
			}
			for _, job := range queue.Jobs {
				token := remoteToken(source, job)
				if g.excluded[token] {
					keep[token] = true
				}
			}
		}
		checked = true
	}
	// A session cookie may still work after an operator replaces a secret.
	// Recheck every approval after the last peer finishes, before committing.
	for _, l := range a.allLinks() {
		if l.p.Kind != "ntfy" && l.saved != "" {
			if _, fp, err := l.secret(); err != nil || fp != l.saved {
				return incomplete
			}
		}
	}
	if !checked || ctx.Err() != nil || generation != g.epoch.Load() {
		return incomplete
	}
	if len(keep) == len(g.excluded) {
		return errors.New("Every exclusion still matches a job. Nothing was cleared.")
	}
	if a.state.save(exclusionKey, keep) != nil {
		return noSnapshot
	}
	g.excluded = keep
	g.publish(nil, "Unmatched exclusions cleared. Protection remains off.")
	return nil
}

// An outage may be isolated only after observing both mappings in this
// session. Device numbers alone cannot distinguish quotas or shared backing.
func (a *App) observeAll(ctx context.Context) ([]controlSource, error) {
	g := a.guard
	var sources []controlSource
	independent := true
	failed := 0
	var issue error
	for _, l := range a.allLinks() {
		if l.p.Kind == "ntfy" {
			continue
		}
		// The control lane serialises all saves/disconnects. Monitoring only
		// reads saved, so an unrelated background HTTP poll cannot stall us.
		saved := l.saved
		k := l.p.Kind
		if saved == "" {
			if g.mode[k] != "" {
				return nil, noSnapshot
			}
			continue
		}
		if l.p.BufferGB == 0 {
			return nil, errors.New("Configure a marked mount and buffer for each connected download client.")
		}
		s := controlSource{Kind: k, VolumeID: l.p.Volume, TempID: l.p.TempVolume, Client: saved, Mode: g.mode[k], Buffer: l.p.BufferGB * GB}
		independent = independent && l.p.Independent
		key, fp, e := l.secret()
		if e != nil || saved != fp || a.now().Before(g.retry[k]) {
			e = noSnapshot
		} else {
			peer := g.clients[k]
			if peer == nil {
				peer = g.link(l.p)
				g.clients[k] = peer
			}
			probe, cancel := context.WithTimeout(ctx, 4*time.Second)
			s.Queue, e = peer.observeControl(probe, key)
			cancel()
			if e != nil && ctx.Err() == nil {
				g.retry[k] = a.now().Add(time.Minute)
			}
		}
		if ctx.Err() != nil {
			return nil, noSnapshot
		}
		if e != nil {
			delete(g.clients, k)
			s.Offline = true
			s.Queue = clientView{Blocked: true}
			issue = e
			failed++
			if e == unsupported {
				delete(g.verifiedPool, k)
			}
		}
		sources = append(sources, s)
	}
	if len(sources) == 0 {
		return nil, noSnapshot
	}
	independent = independent && len(sources) == 2
	for i := range sources {
		s := &sources[i]
		now := a.now()
		s.Drive = a.target(s.VolumeID).view(now)
		if s.TempID != "" {
			v := a.target(s.TempID).view(now)
			s.Temp = &v
		}
		verified := true
		for _, v := range s.drives() {
			if v.Pool == "" {
				delete(g.verifiedPool, s.Kind)
				return nil, errors.New("Waiting for a verified storage reading.")
			}
			if v.Rules.Interval > 30 {
				delete(g.verifiedPool, s.Kind)
				return nil, errors.New("Use a drive check interval of 30 seconds or less for protection.")
			}
			p := protectedPool{}
			makePool(&p, v, s.Buffer, now)
			verified = verified && !p.unknown
		}
		for _, j := range s.Queue.Jobs {
			if j.Active && j.Unknown {
				verified = false
			}
		}
		if !verified || s.Queue.Processing {
			delete(g.verifiedPool, s.Kind)
		} else if !s.Offline {
			g.verifiedPool[s.Kind] = s.route()
		}
		independent = independent && g.verifiedPool[s.Kind] == s.route()
	}
	if failed > 0 && (!independent || failed != 1 || sources[0].shares(sources[1])) {
		return nil, issue
	}
	return sources, nil
}
func chooseAction(rows []protectionRow, resume string) (protectionRow, string) {
	for _, r := range rows {
		if resume != "" && r.Token == resume && r.CanResume {
			return r, "Resume"
		}
		if resume == "" && r.Decision == "Hold" {
			return r, "Pause"
		}
	}
	if resume == "" {
		for _, r := range rows {
			if r.AutoResume && r.Decision == "Held" && r.ready {
				return r, "Auto resume"
			}
			if r.Decision == "Admit" {
				return r, "Submit"
			}
		}
	}
	return protectionRow{}, ""
}
func (a *App) tick(parent context.Context, resume string) error {
	g := a.guard
	if g.locked() {
		return reviewRequired
	}
	ctx, cancel := context.WithTimeout(parent, 16*time.Second)
	defer cancel()
	g.interrupt.Lock()
	generation := g.epoch.Load()
	g.cancel = cancel
	g.interrupt.Unlock()
	fail := func(e error) error {
		clear(g.stable)
		clear(g.recovery)
		if e == noSnapshot || e == unsupported {
			clear(g.held)
		}
		g.publish(nil, e.Error())
		return e
	}
	if bad, _, _ := a.state.snapshot(); bad {
		return fail(noSnapshot)
	}
	now := a.now()
	if outsideWindow(g.last, now, 15*time.Second) || now.Unix()-g.last.Unix() > 15 {
		clear(g.stable)
		clear(g.recovery)
	}
	var first protectionRow
	var action string
	var sources []controlSource
	for pass := 0; pass < 2; pass++ {
		var e error
		sources, e = a.observeAll(ctx)
		if e != nil {
			return fail(e)
		}
		if ctx.Err() != nil || outsideWindow(now, a.now(), 12*time.Second) {
			return fail(noSnapshot)
		}
		g.last = a.now()
		before := len(g.excluded)
		g.checkAccess(sources)
		rows := g.decide(sources, g.last)
		if len(g.excluded) > before && a.state.save(exclusionKey, g.excluded) != nil {
			return fail(noSnapshot)
		}
		if g.overrideOverflow {
			g.disable("")
			return fail(errors.New("Protection disabled. A manual restart could not be saved as an exclusion. Review the queues before rearming."))
		}
		if len(g.held) > 4096 {
			g.disable("")
			return fail(errors.New("Protection history full. Review control permissions."))
		}
		message := ""
		for _, s := range sources {
			if s.Kind == "sab" && s.Queue.Processing && message == "" {
				message = processingWait
			}
			if s.Offline {
				message = "One client is unavailable. Only the verified independent drive remains protected."
			}
			if s.Drive.Pinned || s.Temp != nil && s.Temp.Pinned {
				message = "Container bind unverified. Commands blocked for this drive."
			}
		}
		g.publish(rows, message)
		next, op := chooseAction(rows, resume)
		if op == "" {
			if resume != "" {
				return notReady
			}
			return nil
		}
		if pass == 0 {
			first, action = next, op
			// Capture before the final queue read, so a coincident manual pause
			// cannot become the baseline of a new recovery lease.
			if op == "Pause" && g.mode[next.Kind] == "managed" {
				if client := g.clients[next.Kind]; client != nil {
					if mark, ok := g.access.stamp(client.p); ok {
						first.pauseAccess = mark
					}
				}
			}
			expanded := allDrives(sources)
			for _, part := range next.Parts {
				if !a.preflight(ctx, expanded, part.pool) {
					return fail(notReady)
				}
			}
			continue
		}
		if first.Token != next.Token || first.route != next.route || action != op {
			return fail(notReady)
		}
		next.pauseAccess = first.pauseAccess
		first = next
	}
	if ctx.Err() != nil || generation != g.epoch.Load() {
		return fail(notReady)
	}
	for _, s := range sources {
		if s.Kind == first.Kind {
			if !queueMode(s.Mode) && s.Mode != "pause" || action == "Submit" && !queueMode(s.Mode) || action == "Auto resume" && !g.sameAccess(s, first) || s.Queue.Blocked {
				return fail(notReady)
			}
			if a.now().Sub(s.Drive.Good) > 5*time.Second {
				select {
				case a.target(s.Drive.ID).wake <- struct{}{}:
				default:
				}
				return fail(notReady)
			}
			return a.perform(ctx, first, s, action, sources)
		}
	}
	return fail(notReady)
}

// A credential can be replaced while another peer is being observed or
// while the intent is committed. Check every writer sharing either pool.
func (g *controller) approvalsCurrent(s controlSource, sources []controlSource) bool {
	for _, peer := range sources {
		if !s.shares(peer) {
			continue
		}
		l := g.clients[peer.Kind]
		if l == nil || peer.Offline {
			return false
		}
		if _, fp, err := l.secret(); err != nil || fp != peer.Client {
			return false
		}
	}
	return true
}

func (a *App) perform(ctx context.Context, r protectionRow, s controlSource, op string, sources []controlSource) error {
	g := a.guard
	client := g.clients[r.Kind]
	key, fp, e := client.secret()
	if e != nil || fp != r.client || ctx.Err() != nil {
		return notReady
	}
	auto := op == "Auto resume"
	if auto && (!r.AutoResume || !r.ready || !g.mayRecover(s, r)) {
		return notReady
	}
	var before accessStamp
	var private bool
	if op == "Pause" && s.Mode == "managed" && !s.Queue.IncompleteIdentity && r.job.Active && r.job.Eligible && !r.job.Unknown && !g.excluded[r.Token] {
		before, private = g.access.stamp(client.p)
		private = private && before == r.pauseAccess
	}
	entry := actionEntry{ID: randomID(), At: a.now().UTC(), Kind: r.Kind, Client: fp, Token: r.Token, Source: a.serverName(), Pool: r.pool, Revision: s.revision(client.p), Before: r.Status, Need: r.Need, Available: r.Available, Reason: r.Reason, Action: op, Result: "Pending"}
	if len(r.Parts) > 1 {
		entry.TempPool = s.Temp.Pool
		// Retain the figures and stage roles only, never private drive labels.
		entry.Available = 0
		for _, part := range r.Parts {
			entry.Parts = append(entry.Parts, budgetPart{Role: part.Role, Need: part.Need, Available: part.Available})
		}
	}
	previous := g.receipts
	remaining := previous
	if op == "Submit" {
		var ok bool
		remaining, ok = g.withoutReceipt(r.Token)
		if !ok {
			return notReady
		}
	}
	log := append([]actionEntry{entry}, g.history[:min(99, len(g.history))]...)
	if a.state.saveCommand(log, remaining) != nil {
		g.disable("")
		g.publish(nil, "Journal unavailable. No command sent.")
		return noSnapshot
	}
	g.history, g.receipts = log, remaining
	if !g.approvalsCurrent(s, sources) || !a.routeCurrent(sources, r) || ctx.Err() != nil || a.ctx.Err() != nil || auto && !g.sameAccess(s, r) {
		delete(g.recovery, r.Token)
		g.history[0].Result = "Cancelled"
		if a.state.saveCommand(g.history, previous) == nil {
			g.receipts = previous
		} else {
			g.history[0].Result = "Uncertain"
			g.disable("")
		}
		return notReady
	}
	id, stamp := r.job.ID, r.job.Stamp
	if op == "Submit" {
		id, e = client.submit(ctx, key, r.file)
	} else {
		e = client.toggle(ctx, key, id, op == "Resume" || auto)
	}
	var observed remoteJob
	if e == nil {
		observed, e = client.confirm(ctx, key, id, stamp, op != "Pause")
		if e == nil && op == "Submit" && (observed.Name != r.Name || r.Kind == "sab" && observed.ProcessingMode != "0") {
			e = noSnapshot
		}
	}
	g.history[0].Result = "Confirmed"
	if e != nil {
		g.history[0].Result = "Uncertain"
	}
	if a.state.save(journalKey, g.history) != nil || e != nil {
		g.history[0].Result = "Uncertain"
		g.disable("")
		g.publish(nil, "Unconfirmed action. Check the client before rearming.")
		return reviewRequired
	}
	switch op {
	case "Pause":
		g.held[r.Token] = r.Kind
		delete(g.recovery, r.Token)
		if private && observed.Paused && !observed.Active && observed.Eligible && !observed.Unknown && observed.ID == r.job.ID && observed.Stamp == r.job.Stamp && !g.excluded[r.Token] && len(g.excluded) < exclusionLimit && ctx.Err() == nil {
			if mark, ok := g.access.stamp(client.p); ok && mark == before {
				g.recovery[r.Token] = recoveryLease{mark: mark, kind: r.Kind, route: r.route, revision: s.recoveryRevision(client.p), paused: observed}
			}
		}
	case "Resume", "Auto resume":
		delete(g.recovery, r.Token)
		delete(g.held, r.Token)
	case "Submit":
		g.admitted(r, a.now())
		for i, f := range g.waiting {
			if f == r.file {
				g.waiting = append(g.waiting[:i:i], g.waiting[i+1:]...)
				break
			}
		}
	}
	delete(g.stable, r.Token)
	g.publish(nil, "Confirmed. Rechecking capacity and both queues…")
	return nil
}

// Every alias of the affected pool must still match the final plan,
// including after the SQLite commit. Never spend a stale peer reading.
func (a *App) poolCurrent(sources []controlSource, pool string) bool {
	matched := false
	now := a.now()
	for _, s := range sources {
		if s.Drive.Pool != pool {
			continue
		}
		matched = true
		v := a.target(s.Drive.ID).view(now)
		if v.Pinned || v.Pool != pool || v.binding != s.Drive.binding || v.Checked != s.Drive.Checked || v.Checked != v.Good || now.Before(v.Good) || now.Sub(v.Good) > 5*time.Second || now.Unix()-v.Good.Unix() > 5 || v.State != s.Drive.State {
			return false
		}
	}
	return matched
}

// Request a new sample before every prospective action, even one second
// after a poll. Reuse the single-flight worker so blocked calls never stack.
func (a *App) refreshPool(ctx context.Context, sources []controlSource, pool string) bool {
	type request struct {
		checked  time.Time
		sequence uint64
	}
	pending := map[*target]request{}
	for _, s := range sources {
		if s.Drive.Pool != pool {
			continue
		}
		t := a.target(s.Drive.ID)
		if _, already := pending[t]; already {
			continue
		}
		t.mu.Lock()
		pending[t] = request{s.Drive.Checked, t.started + 1}
		t.mu.Unlock()
		select {
		case t.wake <- struct{}{}:
		default:
		}
	}
	if len(pending) == 0 {
		return true
	}
	timer := time.NewTimer(4200 * time.Millisecond)
	defer timer.Stop()
	poll := time.NewTicker(50 * time.Millisecond)
	defer poll.Stop()
	for len(pending) > 0 {
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return false
		case <-poll.C:
			for t, want := range pending {
				t.mu.Lock()
				done := t.completed >= want.sequence
				v := t.lockedView(a.now())
				t.mu.Unlock()
				if done && v.Checked.After(want.checked) {
					if !v.Good.Equal(v.Checked) || v.Pinned || v.Pool != pool {
						return false
					}
					delete(pending, t)
				}
			}
		}
	}
	return true
}
