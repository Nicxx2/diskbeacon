package beacon

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

type driveEdit struct {
	Action, Revision string
	IDs              []string
	Parent           string   `json:",omitempty"`
	Pick             []string `json:",omitempty"`
	Name             json.RawMessage
	label            string
}

func (in *driveEdit) valid(body []byte) bool {
	if decode(body, in) != nil || !uniqueFields(body, true) || !validDigest(in.Revision) || len(in.IDs) == 0 || len(in.IDs) > 64 {
		return false
	}
	switch in.Action {
	case "monitor", "monitor-folders": // One selection or a batch.
	case "reconnect":
		if len(in.IDs) != 2 {
			return false
		}
	default:
		if len(in.IDs) != 1 {
			return false
		}
	}
	if in.Action == "reconnect" && (!strings.HasPrefix(in.IDs[0], webDrive) || !validDigest(in.IDs[1])) {
		return false
	}
	if in.Parent != "" && (in.Action != "folder-list" || !validParent(in.Parent)) {
		return false
	}
	if in.Action == "inspect-picked" {
		if !validPicks(in.Pick) {
			return false
		}
	} else if in.Pick != nil {
		return false
	}
	if in.Action == "rename" {
		if json.Unmarshal(in.Name, &in.label) != nil {
			return false
		}
		in.label = strings.Trim(in.label, " ")
		return validServerName(in.label)
	}
	return in.Name == nil
}
func (m *driveManager) selection(in driveEdit) ([]driveRow, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	menu, _ := m.menu(m.app.discovery.snapshot(time.Now))
	if menu.Revision != in.Revision {
		return nil, 409
	}
	rows := map[string]driveRow{}
	for _, row := range menu.Rows {
		rows[row.ID] = row
	}
	// A move names the old monitor and a single available destination.
	// Only the latter is probed. Never accept a browser-supplied path.
	if in.Action == "reconnect" {
		old, fresh := rows[in.IDs[0]], rows[in.IDs[1]]
		if !old.Movable || fresh.Mode != "available" || !fresh.Available || old.Filesystem != fresh.Filesystem || fresh.Relative == "System drive" {
			return nil, 409
		}
		if m.live[old.ID] == nil && len(m.live)+len(m.app.targets) >= 64 {
			return nil, 422
		}
		old.item = fresh.item
		return []driveRow{old}, 200
	}
	var selected []driveRow
	for _, id := range in.IDs {
		row, ok := rows[id]
		if !ok {
			return nil, 400
		}
		delete(rows, id)
		switch in.Action {
		case "later":
			if !row.New {
				return nil, 409
			}
		case "monitor", "monitor-folders", "ignore":
			if row.Mode != "available" || in.Action == "monitor-folders" && !row.CanInspect {
				return nil, 400
			}
			if !row.Available {
				return nil, 409
			}
		case "folders", "capacity", "inspect", "cancel", "folder-list", "share-list", "inspect-picked", "inspect-saved":
			if in.Action == "share-list" && (!row.System || row.Relative != "System drive" || !row.Insights) {
				return nil, 400
			}
			if m.reader == "" || row.Mode != "watch" || !canInspect(row.Relative, row.Filesystem) && row.Relative != "System drive" {
				return nil, 400
			}
			if in.Action != "capacity" && in.Action != "cancel" && (!row.Available || !m.app.discovery.snapshot(time.Now).Insights) {
				return nil, 409
			}
			if in.Action != "capacity" && in.Action != "cancel" && (!row.CanInspect || (in.Action == "folders") == row.Insights) {
				return nil, 400
			}
		case "rename", "stop":
			if row.Mode != "watch" && !(row.Mode == "review" && in.Action == "stop") {
				return nil, 400
			}
		case "restore":
			if row.Mode != "ignored" {
				return nil, 400
			}
		case "resume", "new":
			if row.Mode != "paused" && row.Mode != "review" {
				return nil, 400
			}
			if !row.Available {
				return nil, 409
			}
		default:
			return nil, 400
		}
		selected = append(selected, row)
	}
	if in.Action == "monitor-folders" || in.Action == "monitor" || in.Action == "new" || in.Action == "resume" {
		if selected[0].Mode != "review" && len(m.live)+len(m.app.targets)+len(selected) > 64 {
			return nil, 422
		}
	}
	return selected, 200
}

// Selection uses fresh metadata on both sides of the descriptor checks.
// Bound slow verifications without letting one stuck drive block all others.
// A timeout never commits. The worker holds its slot until the syscall returns.
func (m *driveManager) verify(ctx context.Context, rows []driveRow, grant bool) ([]driveChoice, int) {
	for _, row := range rows {
		if _, busy := m.busy.Load(row.Relative); busy {
			return nil, 429
		}
	}
	select {
	case m.verifying <- struct{}{}:
	default:
		return nil, 429
	}
	result := make(chan []driveChoice, 1)
	go func() {
		current := func() bool {
			if ctx.Err() != nil {
				return false
			}
			if grant {
				out, err := readerCall(m.reader, "verify")
				if err != nil || !out.Insights || out.Refreshing {
					return false
				}
				for _, row := range rows {
					expected := hostItem{Token: row.item.ref, Name: row.item.Name, Filesystem: row.item.Filesystem}
					if !slices.Contains(out.Items, expected) || row.boundary == "" || out.Scopes[row.item.ref] != row.boundary || row.System && out.System != row.scope {
						return false
					}
				}
				return true
			}
			items, limited, err := m.app.discovery.read()
			if err != nil || limited && rows[0].Movable {
				return false
			}
			for _, row := range rows {
				if !slices.Contains(items, row.item) || row.Movable && slices.ContainsFunc(items, func(x location) bool { return x.Name == row.Relative }) {
					return false
				}
			}
			return true
		}
		var choices []driveChoice
		if current() {
			for _, row := range rows {
				if ctx.Err() != nil {
					break
				}
				c := driveChoice{ID: webDrive + randomID(), Relative: row.item.Name, Filesystem: row.item.Filesystem, Mode: "watch", QuietStart: true}
				r, k, why := m.check(c, row.item)
				if why != "" {
					break
				}
				c.Proof, c.Instance, c.Hint, c.Seal = r.rootProof, k, m.hint(row.item), r.seal
				c.Origin = r.origin
				choices = append(choices, c)
			}
		}
		if len(choices) != len(rows) || !current() {
			choices = nil
		}
		<-m.verifying
		result <- choices
	}()
	select {
	case <-ctx.Done():
		return nil, 408
	case choices := <-result:
		if choices == nil {
			return nil, 412
		}
		return choices, 200
	}
}
func (m *driveManager) commit(ctx context.Context, in driveEdit, rows []driveRow, verified []driveChoice) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.commitLocked(ctx, in, rows, verified)
}

func (m *driveManager) commitLocked(ctx context.Context, in driveEdit, rows []driveRow, verified []driveChoice) int {
	if ctx.Err() != nil || m.app.ctx.Err() != nil {
		return 408
	}
	d := m.app.discovery.snapshot(time.Now)
	if len(verified) != 0 && d.Host && !d.source.live(m.reader) {
		return 409
	}
	menu, _ := m.menu(d)
	if menu.Revision != in.Revision {
		return 409
	}
	if in.Action == "inspect" || in.Action == "inspect-picked" || in.Action == "inspect-saved" || in.Action == "cancel" {
		return m.report(in, rows[0])
	}
	next := m.book
	next.Choices = slices.Clone(next.Choices)
	next.Revision = randomID()
	row := rows[0]
	var before, after driveChoice
	if next.Inbox != nil {
		next.Inbox = &locationInbox{Seen: maps.Clone(next.Inbox.Seen)}
		for _, r := range rows {
			if r.Mode == "available" || in.Action == "reconnect" {
				key := locationKey(r.item.Name, r.item.Filesystem)
				if _, known := next.Inbox.Seen[key]; known {
					next.Inbox.Seen[key] = 0
				}
				if in.Action == "later" {
					next.Inbox.Seen[key] = m.app.now().Add(day).Unix()
				}
			}
		}
	}
	if in.Action == "later" {
		if m.app.state.save(m.key, next) != nil {
			return 503
		}
		m.book = next
		return 200
	}
	if row.Mode == "available" {
		// A replaced ignored mount is a new choice, never silently ignored.
		next.Choices = slices.DeleteFunc(next.Choices, func(old driveChoice) bool {
			return old.Mode == "ignored" && slices.ContainsFunc(rows, func(r driveRow) bool { return old.Relative == r.Relative })
		})
		if in.Action == "ignore" {
			next.Choices = append(next.Choices, driveChoice{ID: webDrive + randomID(), Relative: row.Relative, Filesystem: row.Filesystem, Mode: "ignored", Instance: m.hint(row.item)})
		}
	} else {
		i := slices.IndexFunc(next.Choices, func(c driveChoice) bool { return c.ID == row.ID })
		if i < 0 {
			return 409
		}
		c := &next.Choices[i]
		// A missing counter alone proves neither continuity nor replacement.
		if (in.Action == "new" || in.Action == "resume") && c.sameBinding(verified[0]) &&
			c.Origin != "" && verified[0].Origin == "" {
			return 424
		}
		switch in.Action {
		case "capacity", "stop", "resume", "new", "reconnect":
			c.System, c.Picked, c.Tree = "", "", ""
		}
		switch in.Action {
		case "folders":
			if !c.sameBinding(verified[0]) || c.originMismatch(verified[0]) {
				return 412
			}
			c.Insights = true
			c.System, c.Picked, c.Tree = row.scope, "", row.boundary
			verified = nil
		case "capacity":
			c.Insights = false
		case "rename":
			c.Name = in.label
		case "restore":
			next.Choices = slices.Delete(next.Choices, i, i+1)
		case "stop":
			c.Insights = false
			c.Mode = "paused"
		case "resume", "reconnect":
			fresh := verified[0]
			if !m.canResume(*c, fresh) {
				return 412
			}
			before = m.book.Choices[i]
			c.Insights = false
			c.Mode, c.Instance, c.Hint = "watch", fresh.Instance, fresh.Hint
			c.Proof, c.Seal, c.Relative = fresh.Proof, fresh.Seal, fresh.Relative
			c.Origin = fresh.Origin
			after = *c
			verified = nil
		case "new":
			if c.sameBinding(verified[0]) && !c.originMismatch(verified[0]) {
				return 406
			}
			c.Insights = false
			c.Mode = "archived"
		}
	}
	if in.Action == "monitor-folders" {
		for i := range verified {
			verified[i].Insights = true
			verified[i].System = rows[i].scope
			verified[i].Tree = rows[i].boundary
		}
	}
	if in.Action == "reconnect" {
		next.Choices = slices.DeleteFunc(next.Choices, func(c driveChoice) bool { return c.Mode == "ignored" && c.Relative == after.Relative })
	}
	next.Choices = append(next.Choices, verified...)
	if len(next.Choices) > 128 {
		return 422
	}
	// Construct all workers before saving, start them only after a durable save.
	additions := map[string]*driveWatch{}
	for _, c := range next.Choices {
		if c.Mode != "watch" || m.configured(c.Relative) {
			continue
		}
		if slices.Contains(verified, c) {
			t := newTarget(m.volume(c))
			t.expectedRoot = c.Proof
			t.warningsOff = c.QuietStart
			additions[c.ID] = &driveWatch{t: t, hint: c.Hint}
			continue
		}
		if c.ID != after.ID {
			continue
		}
		w, err := m.load(before)
		if err != nil {
			return 503
		}
		w.t.v = m.volume(c)
		w.t.expectedRoot = c.Proof
		w.hint = c.Hint
		additions[c.ID] = w
	}
	if ctx.Err() != nil {
		return 408
	}
	if after.ID != "" {
		if m.app.state.saveReconnect(m.key, next, after) != nil {
			return 503
		}
	} else if m.app.state.save(m.key, next) != nil {
		return 503
	}
	m.book = next
	if in.Action == "capacity" || in.Action == "folders" || in.Action == "stop" || in.Action == "reconnect" || row.Mode == "review" {
		m.app.scans.forget(row.ID)
	}
	if in.Action == "stop" || in.Action == "reconnect" || row.Mode == "review" {
		if w := m.live[row.ID]; w != nil && w.cancel != nil {
			w.cancel()
		}
		delete(m.live, row.ID)
	}
	for _, c := range next.Choices {
		if w := additions[c.ID]; w != nil {
			m.live[c.ID] = w
			m.launch(c, w)
		}
	}
	return 200
}
func (m *driveManager) serve(w http.ResponseWriter, r *http.Request, body []byte) {
	var in driveEdit
	if r.URL.RawQuery != "" || !in.valid(body) {
		problem(w, 400, "Check the drive selection and name.")
		return
	}
	rows, status := m.selection(in)
	var verified []driveChoice
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	if status == 200 && (in.Action == "monitor-folders" || in.Action == "folders" || in.Action == "monitor" || in.Action == "resume" || in.Action == "reconnect" || in.Action == "new") {
		verified, status = m.verify(ctx, rows, in.Action == "folders" || in.Action == "monitor-folders")
		if status == 200 && !m.app.authenticate(w, r, body) {
			return
		}
	}
	if status == 200 && (in.Action == "folder-list" || in.Action == "share-list") {
		list, code := m.folderList(ctx, in, rows[0])
		if code == 200 {
			if m.app.authenticate(w, r, body) {
				if in.Action == "share-list" {
					list.review.Standard = list.review.Standard && m.app.quickSetup
					respond(w, 200, list.review)
					return
				}
				if rows[0].Selected > 0 && in.Parent == "" {
					list.Saved = strings.Split(rows[0].picked, ",")
				}
				respond(w, 200, list)
			}
			return
		}
		status = code
	}
	if status == 200 {
		status = m.commit(ctx, in, rows, verified)
	}
	switch status {
	case 200:
		respond(w, 200, true)
	case 400:
		problem(w, 400, "Check the drive selection and try again.")
	case 406:
		problem(w, 409, "This is the same mount. Resume monitoring to keep its history.")
	case 408:
		problem(w, 408, "The check timed out. Check the drive connection and try again.")
	case 409:
		problem(w, 409, "Drives changed. Review the current list and try again.")
	case 412:
		if in.Action == "resume" || in.Action == "reconnect" {
			problem(w, 409, "Couldn’t confirm the original drive. Check its location and refresh storage. For a replacement, start a new monitor.")
		} else {
			problem(w, 409, "Could not verify the selected storage. Check the mount and refresh the list.")
		}
	case 422:
		problem(w, 422, "Drive limit reached. Up to 64 monitors and 128 saved choices are supported.")
	case 423:
		problem(w, 423, "Wait for a healthy reading above critical before scanning.")
	case 424:
		problem(w, 409, "Drive identity check unavailable. Refresh storage and try again.")
	case 429:
		problem(w, 429, "A drive check is still running. Try again later.")
	default:
		problem(w, 503, "Drive settings could not be saved. Check local storage.")
	}
}
