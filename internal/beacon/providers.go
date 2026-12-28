package beacon

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Deployment entries use secret files. Web connections use a separate
// validation, storage and transport path, then share these API checks.
var topicRE = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")
var apiVersionRE = regexp.MustCompile("^2[.][0-9]+([.][0-9]+)?$")

func (p Provider) Valid() bool {
	u, e := url.Parse(p.URL)
	if e != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(p.URL, "?#") || strings.HasSuffix(p.URL, "/") {
		return false
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	if p.web == nil && u.Scheme != "https" && !(u.Scheme == "http" && (ip.IsLoopback() || ip.IsPrivate())) {
		return false
	}
	if p.SecretFile != "" && (!filepath.IsAbs(p.SecretFile) || filepath.Clean(p.SecretFile) != p.SecretFile || strings.ContainsAny(p.SecretFile, "\x00\r\n")) {
		return false
	}
	switch p.Kind {
	case "ntfy":
		return topicRE.MatchString(p.Topic)
	case "qb":
		return (p.web != nil || p.SecretFile != "") && validLabel(p.Username) && filepath.IsAbs(p.Prefix) && filepath.Clean(p.Prefix) == p.Prefix
	case "sab":
		return p.web != nil || p.SecretFile != ""
	}
	return false
}

type link struct {
	delivery           atomic.Pointer[topicResult]
	approval           atomic.Uint64
	mu                 sync.Mutex
	p                  Provider
	client             *http.Client
	verified           time.Time
	confirmed          bool // ntfy receipt for this health test and credential fingerprint
	fingerprint, saved string
	status             string
	last               time.Time
	jobs               []Job
	failures           int
	next               time.Time
}
type LinkInfo struct {
	Kind, Status, Volume string
	Last                 time.Time
	BufferGB             uint64 `json:",omitempty"`
	TempVolume           string `json:",omitempty"`
	PrivateRecovery      bool   `json:",omitempty"`
}

func newLink(p Provider) *link {
	jar, _ := cookiejar.New(nil)
	l := &link{p: p, client: &http.Client{Timeout: 6 * time.Second, Jar: jar, Transport: &http.Transport{MaxResponseHeaderBytes: 32768, IdleConnTimeout: 60 * time.Second, MaxConnsPerHost: 2}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if p.web != nil {
		l.client.Transport.(*http.Transport).DialContext = p.dialService
	}
	return l
}

var retryLater = errors.New("temporary service rejection")
var serviceErr = errors.New("Service check failed. Verify the address, TLS, credentials and supported API.")

func (l *link) secret() (string, string, error) {
	var secret string
	if l.p.web != nil {
		secret = l.p.web.secret
	} else if l.p.SecretFile != "" {
		b, e := readLocal(l.p.SecretFile, 4096, true)
		if e != nil {
			return "", "", serviceErr
		}
		secret = strings.TrimSpace(string(b))
		if secret == "" || strings.ContainsAny(secret, "\x00\r\n") {
			return "", "", serviceErr
		}
	}
	b, _ := json.Marshal(l.p)
	if l.p.web != nil {
		b = append(b, []byte("\x00web/"+l.p.web.pin.String()+"\x00")...)
	}
	return secret, fmt.Sprintf("%x", sha256.Sum256(append(b, secret...))), nil
}
func (l *link) request(ctx context.Context, path, body, contentType, token string) ([]byte, error) {
	method := "GET"
	if contentType != "" {
		method = "POST"
	}
	r, e := http.NewRequestWithContext(ctx, method, l.p.URL+path, strings.NewReader(body))
	if e != nil {
		return nil, serviceErr
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if l.p.Kind == "qb" {
		r.Header.Set("Referer", l.p.URL+"/")
	}
	res, e := l.client.Do(r)
	if e != nil {
		return nil, serviceErr
	}
	defer res.Body.Close()
	if res.StatusCode == 429 || res.StatusCode == 503 {
		return nil, retryLater
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, serviceErr
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	if e != nil || len(b) > 4<<20 {
		return nil, serviceErr
	}
	return b, nil
}
func (l *link) check(ctx context.Context, secret string) ([]Job, error) {
	switch l.p.Kind {
	case "ntfy":
		b, e := l.request(ctx, "/v1/health", "", "", "")
		var health struct{ Healthy bool }
		if e != nil || json.Unmarshal(b, &health) != nil || !health.Healthy {
			return nil, serviceErr
		}
		return nil, nil
	case "qb":
		if e := l.qbSession(ctx, secret); e != nil {
			return nil, e
		}
		ver, e := l.request(ctx, "/api/v2/app/webapiVersion", "", "", "")
		if e != nil || !apiVersionRE.MatchString(strings.TrimSpace(string(ver))) {
			l.client.Jar, _ = cookiejar.New(nil)
			return nil, serviceErr
		}
		b, e := l.request(ctx, "/api/v2/torrents/info?sort=priority", "", "", "")
		var list []struct {
			Name, State string
			Left        *uint64 `json:"amount_left"`
			Total       uint64  `json:"total_size"`
			Save        string  `json:"save_path"`
			Temp        string  `json:"download_path"`
		}
		if e != nil || json.Unmarshal(b, &list) != nil || list == nil || len(list) > 10000 {
			return nil, serviceErr
		}
		var jobs []Job
		for _, j := range list {
			switch j.State {
			case "stoppedUP", "pausedUP", "uploading", "forcedUP", "queuedUP", "stalledUP":
				continue
			case "":
				return nil, serviceErr
			}
			active := j.State != "pausedDL" && j.State != "stoppedDL"
			known := j.State == "downloading" || j.State == "stalledDL" || j.State == "queuedDL" || j.State == "forcedDL" || !active
			n := uint64(0)
			if j.Left != nil {
				n = *j.Left
			}
			mapped := l.p.torrentPaths(j.Save, j.Temp)
			need := map[string]uint64{l.p.Volume: n}
			if id := l.p.TempVolume; id != "" {
				need[l.p.Volume] = j.Total
				if j.Total < n || ^uint64(0)-need[id] < n {
					mapped = false
				} else {
					need[id] += n
				}
			}
			jobs = append(jobs, Job{Client: "qb", Name: j.Name, Status: j.State, Need: need, Active: active, Unknown: !known || !mapped || n == 0})
		}
		return jobs, nil
	case "sab":
		// POST parameters keep the key out of URLs and access logs.
		form := url.Values{"mode": {"queue"}, "output": {"json"}, "apikey": {secret}}
		b, e := l.request(ctx, "/api", form.Encode(), "application/x-www-form-urlencoded", "")
		var resp struct {
			Queue *struct {
				Total   *int `json:"noofslots_total"`
				Matched *int `json:"noofslots"`
				Slots   []struct {
					ID               string `json:"nzo_id"`
					Filename, Status string
				}
			}
		}
		if e != nil || json.Unmarshal(b, &resp) != nil || resp.Queue == nil || resp.Queue.Slots == nil || !completeQueue(resp.Queue.Total, resp.Queue.Matched, len(resp.Queue.Slots), false) {
			return nil, serviceErr
		}
		var jobs []Job
		for _, j := range resp.Queue.Slots {
			if j.ID == "" || j.Status == "" {
				return nil, serviceErr
			}
			// Remaining compressed data does not bound peak repair or output space.
			need := map[string]uint64{l.p.Volume: 0}
			if id := l.p.TempVolume; id != "" {
				need[id] = 0
			}
			jobs = append(jobs, Job{Client: "sab", Name: j.Filename, Status: j.Status, Need: need, Active: j.Status != "Paused", Unknown: true})
		}
		return jobs, nil
	}
	return nil, serviceErr
}
func (p Provider) torrentPaths(save, temp string) bool {
	if !below(p.Prefix, save) {
		return false
	}
	if p.TempVolume != "" {
		return below(p.TempPrefix, temp)
	}
	return temp == "" || temp == save
}
func below(root, path string) bool {
	rel, e := filepath.Rel(root, path)
	return e == nil && filepath.IsLocal(rel) && filepath.Clean(path) == path
}
func (l *link) send(ctx context.Context, secret, title, message string) error {
	body, _ := json.Marshal(map[string]string{"topic": l.p.Topic, "title": title, "message": message})
	b, e := l.request(ctx, "", string(body), "application/json", secret)
	if e != nil {
		return e
	}
	var receipt struct{ ID, Event, Topic string }
	if e != nil || json.Unmarshal(b, &receipt) != nil || !uniqueFields(b, false) || strings.TrimSpace(receipt.ID) == "" || receipt.Event != "message" || receipt.Topic != l.p.Topic {
		return errors.New("Notification was not confirmed by the server.")
	}
	return nil
}
func (l *link) action(ctx context.Context, s *State, server, op string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := "connection/" + l.p.Kind
	if op == "test" || op == "send" || op == "disconnect" {
		l.confirmed = false
	}
	if op == "disconnect" {
		l.approval.Add(1)
		l.saved = ""
		l.jobs = nil
		l.verified = time.Time{}
		l.client.Jar, _ = cookiejar.New(nil)
		return s.save(key, "")
	}
	// Even a failed credential read invalidates an earlier test.
	if op == "test" {
		l.verified = time.Time{}
		l.fingerprint = ""
		l.client.Jar, _ = cookiejar.New(nil)
	}
	secret, fp, e := l.secret()
	if e != nil {
		l.confirmed = false
		return e
	}
	switch op {
	case "test":
		jobs, e := l.check(ctx, secret)
		if e != nil {
			return e
		}
		l.jobs = jobs
		l.fingerprint = fp
		l.verified = time.Now()
		l.last = l.verified
		l.status = "Verified"
		l.failures = 0
		l.next = time.Time{}
	case "save", "send":
		if fp != l.fingerprint || time.Since(l.verified) > 5*time.Minute {
			l.confirmed = false
			return errors.New("Test the connection again before continuing.")
		}
		if op == "send" {
			if l.p.Kind != "ntfy" {
				return serviceErr
			}
			e = l.send(ctx, secret, server+" · DiskBeacon", "Test notification")
			l.confirmed = e == nil
			return e
		}
		if l.p.Kind == "ntfy" && !l.confirmed {
			return errors.New("Send a test notification before saving.")
		}
		if e = s.save(key, fp); e != nil {
			return e
		}
		l.saved = fp
		l.approval.Add(1)
		l.status = "Monitor only"
		if l.p.Kind == "ntfy" {
			l.status = "Alerts enabled"
		}
	default:
		return serviceErr
	}
	return nil
}
func (l *link) refresh(ctx context.Context) {
	if !l.mu.TryLock() {
		return
	}
	defer l.mu.Unlock()
	if l.saved == "" || l.p.Kind == "ntfy" || time.Now().Before(l.next) {
		return
	}
	sec, fp, e := l.secret()
	if e == nil && fp == l.saved {
		l.jobs, e = l.check(ctx, sec)
	} else {
		e = serviceErr
	}
	if e != nil {
		l.jobs = nil
		l.status = "Unavailable"
		l.failures = min(6, l.failures+1)
		l.next = time.Now().Add((30 * time.Second) << l.failures)
		return
	}
	l.failures = 0
	l.last = time.Now()
	l.status = "Monitor only"
}

// Retry explicit temporary rejections only. A timeout after sending could
// already have published the message. Do not retry an ambiguous outcome.
func (l *link) deliverCurrent(ctx context.Context, server string, v View, current func() bool, delay time.Duration) {
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil || !current() {
			return
		}
		e := l.deliver(ctx, server, v, current)
		if !errors.Is(e, retryLater) || attempt == 2 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay << attempt):
		}
	}
}
func (l *link) deliver(ctx context.Context, server string, v View, current func() bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	// A settings request may have held the lock across a retry or a new
	// incident. Recheck under the same lock as disconnect and save.
	if l.saved == "" || v.State == "Recovering" || ctx.Err() != nil || !current() {
		return nil
	}
	sec, fp, e := l.secret()
	state := v.State
	if state == "Normal" {
		state = "Recovered"
	}
	text := v.Reason
	if v.State != "Unavailable" {
		text = strings.TrimSpace(fmt.Sprintf("%s %.2f GB available of %.2f GB.", v.Reason, float64(v.Available)/1e9, float64(v.Total)/1e9))
	}
	if e == nil && fp == l.saved {
		if v.State == newStorage {
			e = l.send(ctx, sec, server+" · New storage detected", "Open DiskBeacon to review available storage.")
		} else {
			e = l.send(ctx, sec, server+" · "+v.Name+" · "+state, text)
		}
	} else {
		e = serviceErr
	}
	l.last = time.Now()
	l.status = "Accepted by server"
	if e != nil {
		l.status = "Delivery unconfirmed"
	}
	if l.p.web != nil {
		l.delivery.Store(&topicResult{l.status, l.last})
	}
	return e
}

func (l *link) qbSession(ctx context.Context, secret string) error {
	u, _ := url.Parse(l.p.URL + "/api/v2/torrents/info")
	if len(l.client.Jar.Cookies(u)) == 0 {
		form := url.Values{"username": {l.p.Username}, "password": {secret}}
		if _, e := l.request(ctx, "/api/v2/auth/login", form.Encode(), "application/x-www-form-urlencoded", ""); e != nil || len(l.client.Jar.Cookies(u)) == 0 {
			return serviceErr
		}
	}
	return nil
}
