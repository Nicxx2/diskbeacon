package beacon

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

const serverProfileKey = "server-profile"

// One row in the existing private settings table. The installation ID is
// never sent to the browser or used to identify a drive or a client.
// An explicit empty override means follow the deployment on every start.
type serverProfile struct {
	Version      int
	ID, Revision string
	Override     *string
	Welcome      bool `json:",omitempty"`
}

type serverSettings struct {
	Name, Default, Revision string
	Custom                  bool
}

func validServerName(name string) bool {
	if !validLabel(name) || strings.TrimSpace(name) != name {
		return false
	}
	for _, r := range name {
		if r == utf8.RuneError || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}

func (a *App) loadServerProfile() error {
	var raw json.RawMessage
	if e := a.state.get(serverProfileKey, &raw); e != nil {
		return e
	}
	var p serverProfile
	if raw == nil {
		p = serverProfile{Version: 1, ID: randomID(), Revision: randomID(), Override: new(string)}
		if e := a.state.save(serverProfileKey, p); e != nil {
			return e
		}
	} else if decode(raw, &p) != nil || p.Version != 1 || !validDigest(p.ID) || !validDigest(p.Revision) || p.ID == p.Revision ||
		(p.Welcome && a.sessions.admin == nil) || p.Override == nil || (*p.Override != "" && !validServerName(*p.Override)) {
		return errors.New("invalid server settings, restore a matching private backup")
	}
	a.profile.Store(&p)
	return nil
}

func (a *App) serverName() string {
	return a.profileName(a.profile.Load())
}

func (a *App) profileName(p *serverProfile) string {
	if p != nil && *p.Override != "" {
		return *p.Override
	}
	return a.cfg.Server
}

type serverChange struct {
	action, revision, name string
}

func serverEdit(body []byte) (serverChange, bool) {
	var in struct {
		Action, Revision string
		Name             json.RawMessage
	}
	if decode(body, &in) != nil || !validDigest(in.Revision) {
		return serverChange{}, false
	}
	change := serverChange{action: in.Action, revision: in.Revision}
	if in.Name == nil {
		return change, in.Action == "reset" || in.Action == "finish"
	}
	if (in.Action != "rename" && in.Action != "finish") || json.Unmarshal(in.Name, &change.name) != nil {
		return serverChange{}, false
	}
	change.name = strings.Trim(change.name, " ")
	return change, validServerName(change.name)
}

// Serialize the revision check and save with State writes. Dashboard,
// notification and audit readers only load immutable, committed snapshots.
func (a *App) serverSettings(change serverChange) (serverSettings, int) {
	s := a.state
	s.mu.Lock()
	defer s.mu.Unlock()
	p := a.profile.Load()
	if p == nil || !s.attached() {
		return serverSettings{}, 503
	}
	if change.revision != "" {
		finish := change.action == "finish"
		if change.revision != p.Revision || (finish && !p.Welcome) {
			return serverSettings{}, 409
		}
		if finish || change.name != *p.Override {
			next := *p
			next.Revision = randomID()
			// Skipping or confirming the configured name must keep following it.
			if !finish || (change.name != "" && change.name != a.profileName(p)) {
				next.Override = &change.name
			}
			if finish {
				next.Welcome = false
			}
			if e := put(s.db, serverProfileKey, next); e != nil {
				s.degraded = true
				return serverSettings{}, 503
			}
			p = &next
			a.profile.Store(p)
		}
	}
	return serverSettings{Name: a.serverName(), Default: a.cfg.Server, Revision: p.Revision, Custom: *p.Override != ""}, 200
}

func (a *App) serveServerSettings(w http.ResponseWriter, r *http.Request, body []byte) {
	var change serverChange
	if r.Method == http.MethodPost {
		var ok bool
		change, ok = serverEdit(body)
		if !ok {
			problem(w, 400, "Enter a visible server name up to 120 bytes without control characters.")
			return
		}
	}
	result, status := a.serverSettings(change)
	switch status {
	case 200:
		if change.action == "finish" && a.drives != nil {
			a.drives.enableNotices()
		}
		respond(w, status, result)
	case 409:
		problem(w, status, "The server name changed elsewhere. Reopen settings to review the new name.")
	default:
		problem(w, status, "Server settings are unavailable. Check local storage and restart DiskBeacon.")
	}
}
