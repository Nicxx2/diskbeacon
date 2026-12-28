package beacon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// This namespace cannot be used in a deployment Volume or provider mapping.
const webDrive = "web:"
const verifyDrive = "Mount changed. Check the original drive in Manage drives."

type driveChoice struct {
	Tree                                 string `json:",omitempty"`
	Picked                               string `json:",omitempty"`
	Origin                               string `json:",omitempty"`
	Seal                                 string `json:",omitempty"`
	System                               string `json:",omitempty"`
	Insights                             bool   `json:",omitempty"`
	ID, Relative, Filesystem, Name, Mode string
	Proof, Instance, Hint                string
	QuietStart                           bool `json:",omitempty"`
}
type driveBook struct {
	Inbox    *locationInbox `json:",omitempty"`
	Version  int
	Revision string
	Choices  []driveChoice
}
type driveRow struct {
	New                                  bool `json:",omitempty"`
	Movable                              bool `json:",omitempty"`
	System                               bool `json:",omitempty"`
	scope, boundary                      string
	Selected                             int `json:",omitempty"`
	picked                               string
	Granted                              bool   `json:",omitempty"`
	ScanBlock                            string `json:",omitempty"`
	CanInspect                           bool   `json:",omitempty"`
	Insights                             bool   `json:",omitempty"`
	ID, Name, Relative, Filesystem, Mode string
	Available                            bool
	item                                 location
}
type driveMenu struct {
	Revision string
	Rows     []driveRow
}
type driveWatch struct {
	t            *target
	hint         string
	scanBoundary string
	cancel       context.CancelFunc
}
type driveManager struct {
	tracking               bool
	reader                 string
	mu                     sync.Mutex
	app                    *App
	root, key, nonce, boot string
	book                   driveBook
	live                   map[string]*driveWatch
	started                bool
	inspect                func(Volume) (Reading, string, string)
	verifying              chan struct{}
	inspectItem            func(location) (Reading, string, string)
	busy                   sync.Map
}

func (c driveChoice) valid() bool {
	if c.Tree != "" && (!c.Insights || !validDigest(c.Tree)) || c.Picked != "" && (c.Tree == "" || !validPicks(strings.Split(c.Picked, ","))) {
		return false
	}
	if c.Origin != "" && (!validDigest(c.Origin) || !localBlock(c.Filesystem) || c.Mode == "ignored") {
		return false
	}
	if !strings.HasPrefix(c.ID, webDrive) || !validDigest(strings.TrimPrefix(c.ID, webDrive)) ||
		!filepath.IsLocal(c.Relative) || c.Relative == "." || filepath.Clean(c.Relative) != c.Relative ||
		!safeMountName(c.Relative) || !(mountRow{root: "/", kind: c.Filesystem}).eligible() ||
		(c.Name != "" && !validServerName(c.Name)) || !validDigest(c.Instance) || c.Seal != "" && (!validDigest(c.Seal) || !portable(c.Filesystem) || c.Mode == "ignored") {
		return false
	}
	switch c.Mode {
	case "watch", "paused", "archived":
		return validDigest(c.Proof) && validDigest(c.Hint)
	case "ignored":
		return c.Proof == "" && c.Name == "" && c.Hint == ""
	}
	return false
}
func newDriveManager(a *App, root string) (*driveManager, error) {
	m := &driveManager{app: a, root: root, key: "drives/" + digest(root), nonce: randomID(), live: make(map[string]*driveWatch), verifying: make(chan struct{}, 4)}
	m.boot = m.nonce
	if boot := bootKey(); boot != "" {
		m.boot = boot
	}
	m.inspect = m.probe
	m.book = driveBook{Version: 1, Revision: randomID(), Choices: []driveChoice{}}
	var raw json.RawMessage
	if e := a.state.get(m.key, &raw); e != nil {
		return nil, e
	}
	if raw == nil {
		return m, nil
	}
	invalid := errors.New("invalid drive settings, restore a matching private backup")
	var book driveBook
	if decode(raw, &book) != nil || !uniqueFields(raw, true) || book.Version != 1 || !validDigest(book.Revision) || book.Choices == nil || len(book.Choices) > 128 || !book.Inbox.valid() {
		return nil, invalid
	}
	seen, paths := map[string]bool{}, map[string]bool{}
	for _, c := range book.Choices {
		if !c.valid() || c.Origin != "" && root != hostScope || seen[c.ID] || c.System != "" && (!c.Insights || c.Relative != "System drive" || !validDigest(c.System)) ||
			c.Insights && (root != hostScope || c.Mode != "watch" || !scanCapability(c.Relative, c.Filesystem, c.System)) {
			return nil, invalid
		}
		seen[c.ID] = true
		if c.Mode == "archived" {
			continue
		}
		if paths[c.Relative] {
			return nil, invalid
		}
		paths[c.Relative] = true
		// An explicit deployment entry always wins, even when it is offline.
		if c.Mode == "watch" {
			if m.configured(c.Relative) {
				continue
			}
			// Later deployments can add more explicit monitors. Let the
			// operator resume overflow choices when a slot is available.
			if len(m.live)+len(a.targets) >= 64 {
				continue
			}
			w, err := m.load(c)
			if err != nil {
				return nil, invalid
			}
			m.live[c.ID] = w
		}
	}
	m.book = book
	return m, nil
}
func (m *driveManager) configured(relative string) bool {
	path := filepath.Join(m.root, relative)
	return slices.ContainsFunc(m.app.cfg.Volumes, func(v Volume) bool { return v.Path == path })
}
func (m *driveManager) volume(c driveChoice) Volume {
	return Volume{ID: c.ID, Name: c.Relative, Path: filepath.Join(m.root, c.Relative), RequireMount: true}
}
func (m *driveManager) load(c driveChoice) (*driveWatch, error) {
	t := newTarget(m.volume(c))
	t.warningsOff = c.QuietStart
	s := m.app.state
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(t); err != nil || t.expectedRoot != "" && t.expectedRoot != c.Proof {
		return nil, errors.New("stored identity mismatch")
	}
	t.expectedRoot = c.Proof
	return &driveWatch{t: t, hint: c.Hint}, nil
}

// Use the non-recycled mount ID when available. Scope it to the boot.
// Older kernels must be confirmed again after a process restart.
func (m *driveManager) probe(v Volume) (Reading, string, string) {
	fd, r, why := openVolume(v)
	if why != "" {
		return Reading{}, "", why
	}
	defer unix.Close(fd)
	var st unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID_UNIQUE, &st) == nil && st.Mask&unix.STATX_MNT_ID_UNIQUE != 0 && st.Mnt_id != 0 {
		return r, digest(m.boot, st.Mnt_id), ""
	}
	return r, digest(m.nonce, r.Identity), ""
}
func (m *driveManager) check(c driveChoice, item location) (Reading, string, string) {
	if item.Name != c.Relative || item.ref == "" || item.Filesystem != c.Filesystem {
		return Reading{}, "", verifyDrive
	}
	// Cancellation cannot interrupt a stuck kernel call. Keep the path
	// occupied until it really returns, even across stop and resume.
	if _, busy := m.busy.LoadOrStore(c.Relative, true); busy {
		return Reading{}, "", "A drive check is still running"
	}
	defer m.busy.Delete(c.Relative)
	var r Reading
	var k, why string
	if m.inspectItem != nil {
		r, k, why = m.inspectItem(item)
	} else {
		r, k, why = m.inspect(m.volume(c))
	}
	if why != "" {
		return Reading{}, "", why
	}
	if k == "" || !validDigest(r.rootProof) || !strings.HasPrefix(r.Identity, item.ref+"/") {
		return Reading{}, "", verifyDrive
	}
	if !portable(item.Filesystem) {
		r.seal = ""
	}
	if r.origin != "" {
		if m.reader == "" || !validDigest(r.origin) || !localBlock(item.Filesystem) {
			return Reading{}, "", verifyDrive
		}
		if m.boot == m.nonce {
			r.origin = ""
		} else {
			r.origin = boundOrigin(m.boot, r.origin)
		}
	}
	if r.seal != "" && !validDigest(r.seal) {
		return Reading{}, "", verifyDrive
	}
	return r, digest(k), ""
}
func (m *driveManager) sample(c driveChoice) (Reading, string) {
	d := m.app.discovery.snapshot(time.Now)
	if d.Unavailable {
		return Reading{}, "Storage discovery unavailable"
	}
	if d.Host && !d.source.live(m.reader) {
		return Reading{}, "Waiting for the storage reader."
	}
	for _, item := range d.Items {
		if item.Name != c.Relative {
			continue
		}
		if m.hint(item) != c.Hint {
			return Reading{}, verifyDrive
		}
		r, k, why := m.check(c, item)
		if why != "" {
			return Reading{}, why
		}
		after := m.app.discovery.snapshot(time.Now)
		if after.Unavailable || d.Host && !d.source.live(m.reader) || !slices.Contains(after.Items, item) || d.spans[item] != after.spans[item] {
			return Reading{}, "Storage changed during check"
		}
		if k != c.Instance || r.rootProof != c.Proof || c.Seal != "" && r.seal != c.Seal || c.Origin != "" && c.Origin != r.origin {
			return Reading{}, verifyDrive
		}
		r.span = d.spans[item]
		return r, ""
	}
	return Reading{}, "Mount unavailable. Check the connection and refresh storage."
}

func (m *driveManager) wakeChanged() {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.app.discovery.snapshot(time.Now)
	for _, w := range m.live {
		v := w.t.view(time.Now())
		current := m.current(w, v)
		// A scan boundary can change independently of the capacity mount.
		// Never revive an old report when a blocked share becomes visible again.
		clean := slices.ContainsFunc(d.Items, func(x location) bool {
			return x.Name == w.t.v.Name && d.scanBlock(x) == "" && (w.scanBoundary == "" || w.scanBoundary == d.scopes[x.ref])
		})
		if !current || !clean {
			m.app.scans.forget(v.ID)
			w.scanBoundary = ""
		}
		if v.State == "Unavailable" || v.State == "Stale" || !current {
			if slices.ContainsFunc(d.Items, func(x location) bool { return x.Name == w.t.v.Name && !needsAccess(x) }) {
				select {
				case w.t.wake <- struct{}{}:
				default:
				}
			}
		}
	}
}
func (m *driveManager) start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.started = true
	for _, c := range m.book.Choices {
		if w := m.live[c.ID]; w != nil {
			m.launch(c, w)
		}
	}
}
func (m *driveManager) launch(c driveChoice, w *driveWatch) {
	if !m.started || w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(m.app.ctx)
	w.cancel = cancel
	m.app.wg.Go(func() {
		select {
		case <-ctx.Done():
			return
		case <-m.app.discovery.ready:
		}
		var attempted uint64
		w.t.loop(ctx, func(Volume) (Reading, string) { return m.sample(c) }, time.Now, 4*time.Second, func(v View) {
			if v.State == "Unavailable" && v.Reason == verifyDrive && c.Origin != "" && m.restoreBind(ctx, c, w, &attempted) {
				return
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if ctx.Err() == nil && m.live[c.ID] == w {
				if v.State == "Critical" || v.State == "Unavailable" {
					m.app.scans.stop(v.ID)
				}
				if v.State == "Unavailable" || m.current(w, v) {
					m.app.publishReading(w.t, v)
				}
			}
		})
	})
}

func (m *driveManager) hint(item location) string { return digest(m.boot, item.Filesystem, item.ref) }

// Called under mu. A revision binds edits to the exact choices and
// inventory shown. Refreshed timestamps alone do not invalidate edits.
func (m *driveManager) menu(d discoveryView) (driveMenu, []location) {
	menu := driveMenu{Rows: []driveRow{}}
	items := make(map[string]location)
	var refs []string
	var spans []uint64
	for _, x := range d.Items {
		items[x.Name] = x
		refs = append(refs, x.ref)
		spans = append(spans, d.spans[x])
	}
	for _, c := range m.book.Choices {
		if c.Mode == "archived" || m.configured(c.Relative) {
			continue
		}
		x, present := items[c.Relative]
		if present && needsAccess(x) {
			present = false
		}
		if c.Mode == "ignored" && present && m.hint(x) != c.Instance {
			continue
		}
		delete(items, c.Relative)
		name := c.Name
		if name == "" {
			name = c.Relative
		}
		mode := c.Mode
		if mode == "watch" {
			if w := m.live[c.ID]; w == nil {
				mode = "paused"
			} else if present && !d.Unavailable && (m.hint(x) != c.Hint || w.t.view(time.Now()).Reason == verifyDrive) {
				mode = "review"
			}
		}
		ready := present && !d.Unavailable
		scope := d.scopeKey(c.Relative)
		block := d.scanBlock(x)
		can := ready && mode == "watch" && block == "" && scanCapability(c.Relative, c.Filesystem, scope)
		granted := can && c.Insights && c.System == scope && (c.Tree == "" || c.Tree == d.scopes[x.ref])
		count := 0
		if granted && c.Picked != "" {
			count = strings.Count(c.Picked, ",") + 1
		}
		menu.Rows = append(menu.Rows, driveRow{ID: c.ID, Name: name, Relative: c.Relative, Filesystem: c.Filesystem, Mode: mode,
			Movable:   c.Seal != "" && c.Relative != "System drive" && !d.Unavailable && !d.Limited && x.Name == "",
			Available: ready, System: scope != "", scope: scope, CanInspect: can, Granted: c.Insights, ScanBlock: block, boundary: d.scopes[x.ref],
			Insights: granted, Selected: count, picked: c.Picked, item: x})
	}
	available := []location{}
	for _, x := range d.Items {
		if _, ok := items[x.Name]; !ok || m.configured(x.Name) {
			continue
		}
		available = append(available, x)
		id := digest(m.nonce, x.Name, x.Filesystem, x.ref)
		mode := "available"
		if needsAccess(x) {
			mode = "access"
		}
		ready := !d.Unavailable && !needsAccess(x)
		menu.Rows = append(menu.Rows, driveRow{New: ready && !d.Limited && !d.Refreshing && m.book.Inbox.due(x, m.app.now()), ID: id, Name: x.Name, Relative: x.Name, Filesystem: x.Filesystem, Mode: mode,
			Available: ready, System: d.scopeKey(x.Name) != "", scope: d.scopeKey(x.Name), CanInspect: ready && d.scanBlock(x) == "", boundary: d.scopes[x.ref], item: x})
	}
	menu.Revision = digest(m.nonce, m.book.Revision, d.Unavailable, d.Limited, d.system, d.scopes, d.Items, refs, spans, menu.Rows)
	return menu, available
}

// Append only after computing the configured clients' protection plan.
// Never feed a browser selection into scan roots, alerts or client budgets.
func (a *App) appendDrives(d *dashboard) {
	visible := map[string]bool{}
	allowed := map[string]bool{}
	if m := a.drives; m != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		menu, items := m.menu(*d.Discovery)
		d.Management = &menu
		d.Discovery.Items = items
		for _, row := range menu.Rows {
			w := m.live[row.ID]
			if w == nil {
				continue
			}
			v := w.t.view(time.Now())
			v.Name, v.Path, v.Pool, v.Managed = row.Name, row.Relative, "", true
			if row.Available && v.span != d.Discovery.spans[row.item] && v.State != "Unavailable" {
				v.State, v.Reason = "Unavailable", "Waiting for a fresh drive check."
			}
			if row.Available && m.hint(row.item) != w.hint {
				v.State, v.Reason = "Unavailable", verifyDrive
			}
			if !row.Available || v.State == "Unavailable" || v.State == "Stale" || v.Good.IsZero() {
				if !row.Available {
					v.State = "Unavailable"
					v.Reason = "Mount unavailable. Refresh storage or check its connection."
					switch {
					case d.Discovery.Offline:
						v.Reason = "Storage reader offline. Check that the reader is running."
					case d.Discovery.Unavailable:
						v.Reason = "Storage list out of date. Waiting for a fresh check."
					case needsAccess(row.item):
						v.Reason = "Drive detected. Check the reader’s read-only access."
					}
				}
				v.Capacity = Capacity{}
				v.Good = time.Time{}
			} else {
				visible[row.ID] = true
				allowed[row.ID] = row.Insights && d.Scans[row.ID].boundary == row.boundary && !d.Scans[row.ID].At.After(time.Now())
			}
			d.Volumes = append(d.Volumes, v)
		}
	}
	hidden := func(id string) bool { return strings.HasPrefix(id, webDrive) && !visible[id] }
	for id := range d.Scans {
		if strings.HasPrefix(id, webDrive) {
			if !allowed[id] {
				delete(d.Scans, id)
				continue
			}
			report := d.Scans[id]
			report.Identity = ""
			d.Scans[id] = report
		}
	}
	for id := range d.History {
		if hidden(id) {
			delete(d.History, id)
		}
	}
	if slices.ContainsFunc(d.Events, func(e Event) bool { return hidden(e.ID) }) {
		d.Events = slices.DeleteFunc(slices.Clone(d.Events), func(e Event) bool { return hidden(e.ID) })
	}
}
func (m *driveManager) rules(w http.ResponseWriter, id string, r Rules) {
	status, msg := m.changeRules(id, r)
	if status == 200 {
		respond(w, 200, true)
	} else {
		problem(w, status, msg)
	}
}
func (m *driveManager) changeRules(id string, r Rules) (int, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, code, msg := m.editable(id, false)
	if code != 200 {
		return code, msg
	}
	if err := m.app.change(t, r); err != nil {
		return 400, err.Error()
	}
	return 200, ""
}

// Called under the manager lock. A paused or unverified selection has
// no editable target, even if an old browser tab still knows its ID.
func (m *driveManager) editable(id string, repair bool) (*target, int, string) {
	watch := m.live[id]
	if watch == nil {
		return nil, 404, "Unknown drive."
	}
	v := watch.t.view(time.Now())
	d := m.app.discovery.snapshot(time.Now)
	present := slices.ContainsFunc(d.Items, func(item location) bool {
		return v.span == d.spans[item] && m.hint(item) == watch.hint && filepath.Join(m.root, item.Name) == watch.t.v.Path
	})
	// A resized filesystem with valid identity can have limits larger
	// than its new capacity. Only a verified edit supplying new limits
	// can correct this. checkWarningEdit rechecks the live observation.
	invalid := v.State == "Unavailable" && !(repair && v.Total > 0 && v.Rules.Validate(v.Total) != nil)
	if !present || m.app.ctx.Err() != nil || v.Good.IsZero() || invalid || v.State == "Stale" || d.Unavailable {
		return nil, 409, "Wait for a verified reading before editing rules."
	}
	return watch.t, 200, ""
}
