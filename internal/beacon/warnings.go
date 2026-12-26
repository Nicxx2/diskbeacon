package beacon

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// A preference is independent of operator rules. Turning warnings off must
// not pin the current configuration, change a reserve or reset recovery.
func (s *State) loadWarnings(t *target) error {
	var raw json.RawMessage
	if err := s.get("warnings/"+t.v.ID, &raw); err != nil {
		return err
	}
	if raw == nil {
		return nil
	}
	switch string(raw) {
	case "true":
		t.warningsOff = false
	case "false":
		t.warningsOff = true
	default:
		return errors.New("invalid drive warning preference")
	}
	return nil
}

// The target lock is held until the whole change has committed. Reset only
// the notification peak of a muted pressure incident. Keep the sampler's
// safety transition for protection after restart, and keep outages intact.
func (s *State) saveWarnings(id string, enabled bool, rules *Rules) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.attached() {
		return false
	}
	tx, err := s.db.Begin()
	if err != nil {
		s.degraded = true
		return false
	}
	defer tx.Rollback()
	err = put(tx, "warnings/"+id, enabled)
	if err == nil && rules != nil {
		err = put(tx, "rules/"+id, *rules)
	}
	last := s.last[id]
	reset := !enabled && (last.Peak == 1 || last.Peak == 2)
	if err == nil && reset {
		last.Peak = 0
		err = put(tx, "last/"+id, last)
	}
	if err != nil || tx.Commit() != nil {
		s.degraded = true
		return false
	}
	if reset {
		s.last[id] = last
	}
	return true
}

type warningEdit struct {
	ID, Revision string
	Enabled      *bool
	Rules        json.RawMessage
}

func (a *App) serveWarnings(w http.ResponseWriter, req *http.Request, body []byte) {
	var in warningEdit
	var limits *Rules
	if req.URL.RawQuery != "" || decode(body, &in) != nil || !validDigest(in.Revision) || in.Enabled == nil || in.ID == "" {
		problem(w, 400, "Check the drive and warning selection.")
		return
	}
	if in.Rules != nil {
		limits = new(Rules)
		if decode(in.Rules, limits) != nil || !uniqueFields(in.Rules, true) {
			problem(w, 400, "Check the limits.")
			return
		}
	}
	t := a.target(in.ID)
	if strings.HasPrefix(in.ID, webDrive) && a.drives != nil {
		m := a.drives
		m.mu.Lock()
		defer m.mu.Unlock()
		var code int
		var message string
		t, code, message = m.editable(in.ID, limits != nil)
		if code != 200 {
			problem(w, code, message)
			return
		}
	}
	if t == nil {
		problem(w, 404, "Unknown drive.")
		return
	}

	// Only a request changing actual safety rules needs the controller lane.
	// Validate the draft before invalidating an in-flight command, then check
	// the same revision again under the lock after waiting for the lane.
	if limits != nil {
		t.mu.Lock()
		code, msg := t.checkWarningEdit(in, limits, a.now())
		if *limits == t.rules {
			limits = nil
		}
		t.mu.Unlock()
		if code != 200 {
			problem(w, code, msg)
			return
		}
	}
	if limits != nil && !strings.HasPrefix(in.ID, webDrive) {
		a.guard.invalidate()
		a.guard.lane.Lock()
		defer a.guard.lane.Unlock()
		clear(a.guard.stable)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if req.Context().Err() != nil || a.ctx.Err() != nil {
		problem(w, 408, "Save interrupted. Review the current rules.")
		return
	}
	if !a.authenticate(w, req, body) {
		return
	}
	code, msg := a.applyWarningsLocked(t, in, limits)
	if code != 200 {
		problem(w, code, msg)
		return
	}
	respond(w, 200, true)
}

func (t *target) checkWarningEdit(in warningEdit, r *Rules, now time.Time) (int, string) {
	if in.Revision != t.rulesRevision {
		return 409, "Rules changed elsewhere. Reopen Rules to review the latest settings."
	}
	v := t.lockedView(now)
	if t.awaitingIdentity() || v.Good.IsZero() || v.State == "Stale" || t.obs.Problem != "" {
		return 409, "Wait for a verified reading before editing warnings."
	}
	if r != nil {
		if err := r.Validate(t.obs.Total); err != nil {
			return 400, err.Error()
		}
	}
	return 200, ""
}
func (a *App) applyWarningsLocked(t *target, in warningEdit, r *Rules) (int, string) {
	if code, msg := t.checkWarningEdit(in, r, a.now()); code != 200 {
		return code, msg
	}
	if r == nil && t.warningsOff != *in.Enabled {
		return 200, ""
	}
	if !a.state.saveWarnings(t.v.ID, *in.Enabled, r) {
		return 503, "Settings could not be saved. Check local state."
	}
	t.warningsOff = !*in.Enabled
	t.rulesRevision = randomID()
	if r != nil {
		t.installRules(*r)
	}
	return 200, ""
}

// Publish in the same order as edits. A sample taken under an obsolete
// preference cannot reopen an incident or enqueue an old alert.
func (s *State) publish(t *target, v View) *Event {
	t.mu.Lock()
	if v.RulesRevision != t.rulesRevision {
		t.mu.Unlock()
		return nil
	}
	s.mu.Lock()
	t.mu.Unlock()
	defer s.mu.Unlock()
	return s.observeLocked(v)
}
