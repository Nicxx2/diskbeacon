package beacon

import (
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

type auth struct {
	sync.Mutex
	admin  *administrator
	tokens map[string]time.Time
	failed int
	reset  time.Time
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, msg string) {
	respond(w, status, map[string]string{"error": msg})
}

// Only the stack author has the random setup code created offline. The
// stack carries its SHA-256 verifier. The local operator retains recovery.
func (a *App) acceptSetup(key string) bool {
	if len(key) != 64 {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(key), []byte(a.key)) == 1 {
		return true
	}
	if a.setupVerifier == "" || !validDigest(key) {
		return false
	}
	sum, err := hex.DecodeString(a.setupVerifier)
	return err == nil && subtle.ConstantTimeCompare(sum, setupDigest(key)) == 1
}
func (a *App) authenticate(w http.ResponseWriter, r *http.Request, body []byte) bool {
	if a.state == nil {
		return true
	}
	s := &a.sessions
	s.Lock()
	defer s.Unlock()
	now := a.now()
	for k, end := range s.tokens {
		if !now.Before(end) {
			delete(s.tokens, k)
		}
	}
	if (r.URL.Path == "/api/login" || r.URL.Path == "/api/setup") && r.Method == "POST" {
		if now.After(s.reset) {
			s.failed = 0
			s.reset = now.Add(time.Minute)
		}
		if s.failed >= 8 {
			problem(w, 429, "Too many attempts. Try again in a minute.")
			return false
		}
		if r.URL.Path == "/api/setup" {
			if s.admin != nil {
				problem(w, 409, "An administrator already exists. Reload to sign in.")
				return false
			}
			if a.pair != nil && !a.pairReady(now) {
				problem(w, 410, "Setup expired. Restart the DiskBeacon web container in Portainer and use the new code.")
				return false
			}
			var in struct{ Key, Username, Password string }
			if decode(body, &in) != nil || len(a.key) != 64 || !a.acceptSetup(in.Key) {
				s.failed++
				problem(w, 401, "Invalid setup code. Check the code on your server.")
				return false
			}
			if !idPattern.MatchString(in.Username) || !validPassword(in.Password) || a.acceptSetup(in.Password) || in.Password == a.setupVerifier {
				problem(w, 400, "Choose a valid username and a separate password of 12 to 128 characters.")
				return false
			}
			u := newAdministrator(in.Username, in.Password)
			u.SetupDigest = setupDigest(in.Key)
			// No administrator session exists yet. Publish only after the claim commits.
			profile := *a.profile.Load()
			profile.Welcome = true
			profile.Revision = randomID()
			if a.pair != nil && (!a.pairReady(a.now()) || !a.retirePair()) {
				problem(w, 410, "Setup is no longer available. Restart the DiskBeacon web container and use the new code.")
				return false
			}
			if a.state.createAdministrator(u, &profile) != nil {
				problem(w, 503, "Unable to save the account. Check local storage and restart.")
				return false
			}
			a.profile.Store(&profile)
			s.admin = &u
			a.key, a.setupVerifier = "", ""
		} else {
			var in struct{ Username, Password string }
			if decode(body, &in) != nil || s.admin == nil || !validPassword(in.Password) || !s.admin.matches(in.Username, in.Password) {
				s.failed++
				problem(w, 401, "Invalid username or password.")
				return false
			}
		}
		s.failed = 0
		if len(s.tokens) >= 32 {
			for token := range s.tokens {
				delete(s.tokens, token)
				break
			}
		}
		token := randomID()
		s.tokens[token] = now.Add(8 * time.Hour)
		http.SetCookie(w, &http.Cookie{Name: "db_session", Value: token, Path: "/api/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
		respond(w, 200, true)
		return false
	}
	c, e := r.Cookie("db_session")
	if e != nil || !s.tokens[c.Value].After(now) {
		info := map[string]any{"error": "Sign in to continue.", "setup": s.admin == nil}
		if s.admin == nil && a.pair != nil {
			info["pairing"] = "expired"
			if a.pairReady(now) {
				info["pairing"] = "ready"
			}
		}
		respond(w, 401, info)
		return false
	}
	if r.URL.Path == "/api/logout" && r.Method == "POST" {
		delete(s.tokens, c.Value)
		http.SetCookie(w, &http.Cookie{Name: "db_session", Path: "/api/", Secure: r.TLS != nil, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		respond(w, 200, true)
		return false
	}
	return true
}

// Local non-browser clients may omit Origin and Fetch Metadata. Browser
// requests must match the actual origin, without trusting forwarding headers.
func sameOrigin(r *http.Request) bool {
	for _, h := range []string{"Origin", "X-DiskBeacon", "Sec-Fetch-Site", "Content-Type"} {
		if len(r.Header.Values(h)) > 1 {
			return false
		}
	}
	if r.Header.Get("X-DiskBeacon") != "1" {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	origin := r.Header.Get("Origin")
	return origin == "" || origin == scheme+r.Host
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:")
	path := r.URL.Path
	if r.Method == "GET" {
		switch path {
		case "/healthz":
			respond(w, 200, map[string]bool{"ok": true})
			return
		case "/", "/app.js", "/style.css", "/icon.svg":
			name := path[1:]
			if name == "" {
				name = "index.html"
			}
			b, e := assets.ReadFile("web/" + name)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "style.css": "text/css", "app.js": "text/javascript", "icon.svg": "image/svg+xml"}[name])
			w.Write(b)
			return
		}
	}
	if a.state == nil {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "localhost" && !net.ParseIP(host).IsLoopback() {
			problem(w, 403, "Only local hostnames are permitted.")
			return
		}
	}
	if !sameOrigin(r) {
		problem(w, 403, "Same-origin access required.")
		return
	}
	var body []byte
	if r.Method == "POST" {
		if a.state == nil {
			problem(w, 403, "Read-only session.")
			return
		}
		var e error
		if path == "/api/stage" {
			if !a.authenticate(w, r, nil) {
				return
			}
			body, e = io.ReadAll(http.MaxBytesReader(w, r.Body, 1500000))
		} else {
			limit := int64(8192)
			if path == "/api/settings/connection" || path == "/api/settings/warnings" {
				// Allow up to 64 drive IDs and their individual rule revisions.
				limit = 16 << 10
			}
			body, e = io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		}
		if e != nil || r.Header.Get("Content-Type") != "application/json" {
			problem(w, 400, "Invalid request.")
			return
		}
	}
	if !a.authenticate(w, r, body) {
		return
	}
	if path == "/api/settings/server" && a.state != nil && (r.Method == "GET" || r.Method == "POST") {
		a.serveServerSettings(w, r, body)
		return
	}
	if r.Method == "GET" && path == "/api/dashboard" {
		d := a.dashboard()
		if ids := r.Header.Values("X-DiskBeacon-History"); len(ids) == 1 && len(ids[0]) <= 128 && a.state != nil {
			d.Trend = a.state.trendFor(d, ids[0], d.AsOf)
		}
		respond(w, 200, d)
		return
	}
	if r.Method == "GET" && path == "/api/providers" && a.state != nil {
		options := []map[string]string{}
		for _, p := range a.cfg.Providers {
			options = append(options, map[string]string{"Kind": p.Kind, "URL": p.URL, "Volume": p.Volume})
		}
		respond(w, 200, options)
		return
	}
	if r.Method != "POST" {
		http.NotFound(w, r)
		return
	}
	if path == "/api/settings/connection" {
		a.serveWebConnection(w, r, body)
		return
	}
	if path == "/api/settings/warnings" {
		a.serveWarnings(w, r, body)
		return
	}
	if path == "/api/settings/drives" {
		if a.drives == nil {
			http.NotFound(w, r)
			return
		}
		a.drives.serve(w, r, body)
		return
	}
	if path == "/api/discovery/refresh" {
		if a.discovery == nil {
			http.NotFound(w, r)
			return
		}
		if r.URL.RawQuery != "" || decode(body, &struct{}{}) != nil {
			problem(w, 400, "Refresh does not take any settings.")
			return
		}
		if !a.discovery.request(time.Now()) {
			problem(w, 429, "Storage discovery recently ran or is in progress. Try again in a moment.")
			return
		}
		respond(w, 202, true)
		return
	}
	if path == "/api/control" || path == "/api/stage" {
		var in controlInput
		if decode(body, &in) != nil || (path == "/api/stage") != (in.Action == "stage") {
			problem(w, 400, "Invalid protection request.")
			return
		}
		if e := a.control(r.Context(), in); e != nil {
			problem(w, 409, e.Error())
			return
		}
		respond(w, 200, true)
		return
	}
	var input struct {
		ID, Action string
		Rules      Rules
	}
	if decode(body, &input) != nil {
		problem(w, 400, "Invalid settings.")
		return
	}
	if path == "/api/rules" && strings.HasPrefix(input.ID, webDrive) {
		if a.drives == nil {
			http.NotFound(w, r)
			return
		}
		a.drives.rules(w, input.ID, input.Rules)
		return
	}
	if path == "/api/rules" || path == "/api/connection" && input.ID != "ntfy" {
		a.guard.invalidate()
		a.guard.lane.Lock()
		defer a.guard.lane.Unlock()
		clear(a.guard.stable)
	}
	if path == "/api/connection" {
		for _, l := range a.links {
			if l.p.Kind == input.ID {
				// The immediate command veto above remains in force. Only a
				// committed client change can discard holds and staged work.
				// Disconnect revokes the live approval even if persistence fails.
				e := l.action(r.Context(), a.state, a.serverName(), input.Action)
				if input.ID != "ntfy" && (input.Action == "disconnect" || input.Action == "save" && e == nil) {
					a.guard.disable("")
				}
				if e != nil {
					problem(w, 400, "Connection failed. Check the endpoint, credentials, permissions and API version, then retest.")
					return
				}
				respond(w, 200, true)
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	t := a.target(input.ID)
	if t == nil {
		problem(w, 404, "Unknown volume.")
		return
	}
	var e error
	switch path {
	case "/api/rules":
		e = a.change(t, input.Rules)
	case "/api/scan":
		e = a.scan(t)
	case "/api/cancel":
		a.scans.stop(t.v.ID)
	default:
		http.NotFound(w, r)
		return
	}
	if e != nil {
		problem(w, 400, e.Error())
		return
	}
	respond(w, 200, true)
}
