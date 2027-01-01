package beacon

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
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

type warningRef struct{ ID, Revision string }
type warningEdit struct {
	ID, Revision             string
	Enabled                  *bool
	Rules                    json.RawMessage
	Also                     []warningRef
	CopyWarnings, CopyTiming bool
}

type warningChange struct {
	t       *target
	enabled bool
	rules   *Rules
}

// Every target lock stays held until the transaction and in-memory update
// finish. Reset pressure notification peaks only after a successful commit.
func (s *State) saveWarnings(changes []warningChange) bool {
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
	reset := map[string]Event{}
	for _, change := range changes {
		id := change.t.v.ID
		err = put(tx, "warnings/"+id, change.enabled)
		if err == nil && change.rules != nil {
			err = put(tx, "rules/"+id, *change.rules)
		}
		if last := s.last[id]; err == nil && !change.enabled && (last.Peak == 1 || last.Peak == 2) {
			last.Peak = 0
			err = put(tx, "last/"+id, last)
			reset[id] = last
		}
		if err != nil {
			break
		}
	}
	if err != nil || tx.Commit() != nil {
		s.degraded = true
		return false
	}
	for id, last := range reset {
		s.last[id] = last
	}
	return true
}

func (a *App) serveWarnings(w http.ResponseWriter, req *http.Request, body []byte) {
	var in warningEdit
	if req.URL.RawQuery != "" || decode(body, &in) != nil || !uniqueFields(body, true) || in.Enabled == nil ||
		len(in.Also) > 63 || (in.Also != nil && len(in.Also) == 0) ||
		(len(in.Also) == 0 && (in.CopyTiming || in.CopyWarnings)) ||
		(in.Rules == nil && (in.CopyTiming || len(in.Also) > 0 && !in.CopyWarnings)) {
		problem(w, 400, "Check the drive and warning selection.")
		return
	}
	var limits *Rules
	if in.Rules != nil {
		limits = new(Rules)
		if decode(in.Rules, limits) != nil || !uniqueFields(in.Rules, true) {
			problem(w, 400, "Check the limits.")
			return
		}
	}
	refs := append([]warningRef{{in.ID, in.Revision}}, in.Also...)
	sort.Slice(refs, func(i, j int) bool { return refs[i].ID < refs[j].ID })
	managed := false
	for i, r := range refs {
		if r.ID == "" || !validDigest(r.Revision) || i > 0 && refs[i-1].ID == r.ID {
			problem(w, 400, "Check the drive and warning selection.")
			return
		}
		managed = managed || strings.HasPrefix(r.ID, webDrive)
	}

	// Validate before interrupting protection. Never wait for its lane while
	// holding the drive manager or a target. Resolve all identities again on
	// entry to the lane, including any drive removed during the wait.
	apply := func(lane bool) bool {
		if managed && a.drives != nil {
			a.drives.mu.Lock()
			defer a.drives.mu.Unlock()
		}
		targets := make([]*target, len(refs))
		for i, r := range refs {
			t := a.target(r.ID)
			if strings.HasPrefix(r.ID, webDrive) && a.drives != nil {
				var code int
				var message string
				t, code, message = a.drives.editable(r.ID, limits != nil)
				if code != 200 {
					problem(w, code, message)
					return false
				}
			}
			if t == nil {
				problem(w, 404, "Unknown drive.")
				return false
			}
			targets[i] = t
		}
		for _, t := range targets {
			t.mu.Lock()
			defer t.mu.Unlock()
		}
		if req.Context().Err() != nil || a.ctx.Err() != nil {
			problem(w, 408, "Save interrupted. Review the current rules.")
			return false
		}
		if !a.authenticate(w, req, body) {
			return false
		}
		now := a.now()
		changes := make([]warningChange, 0, len(refs))
		needsLane := false
		for i, ref := range refs {
			t := targets[i]
			enabled := *in.Enabled
			r := limits
			if ref.ID != in.ID {
				if !in.CopyWarnings {
					enabled = !t.warningsOff
				}
				if r != nil && !in.CopyTiming {
					local := *r
					local.Dwell, local.Interval = t.rules.Dwell, t.rules.Interval
					r = &local
				}
			}
			if code, msg := t.checkWarningEdit(warningEdit{Revision: ref.Revision}, r, now); code != 200 {
				problem(w, code, msg)
				return false
			}
			if r != nil && *r == t.rules {
				r = nil
			}
			if r == nil && enabled != t.warningsOff {
				continue
			}
			changes = append(changes, warningChange{t, enabled, r})
			if r != nil && !strings.HasPrefix(ref.ID, webDrive) {
				needsLane = true
			}
		}
		if needsLane && !lane {
			return true
		}
		if len(changes) > 0 && !a.state.saveWarnings(changes) {
			problem(w, 503, "Settings could not be saved. Check local state.")
			return false
		}
		for _, change := range changes {
			t := change.t
			t.warningsOff = !change.enabled
			t.rulesRevision = randomID()
			if change.rules != nil {
				t.installRules(*change.rules)
			}
		}
		respond(w, 200, true)
		return false
	}
	if apply(false) {
		a.guard.invalidate()
		a.guard.lane.Lock()
		defer a.guard.lane.Unlock()
		clear(a.guard.stable)
		apply(true)
	}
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
