package beacon

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// The original "ntfy" key is a stable destination too. No rewrite, network
// call or new encryption key is needed to open an older installation.
const maxTopics = 8
const newTopic = "new"

type topicInfo struct {
	ID, Name, Server, Revision string
	Drives, Events             []string
	Disabled, Review           bool
	Status                     string
	Last                       time.Time
}
type topicResult struct {
	status string
	at     time.Time
}

func topicKey(k string) bool {
	return k == "ntfy" || strings.HasPrefix(k, "ntfy-") && validDigest(strings.TrimPrefix(k, "ntfy-"))
}
func (book liveConnections) topicIDs() []string {
	var ids []string
	for k, c := range book {
		if c.spec.Kind == "ntfy" {
			ids = append(ids, k)
		}
	}
	slices.Sort(ids)
	return ids
}

func (s connectionSpec) label() string {
	if s.Name == "" {
		return "Alerts"
	}
	return s.Name
}

func (book liveConnections) topics() []topicInfo {
	var list []topicInfo
	for _, k := range book.topicIDs() {
		c := book[k]
		f := c.spec.Fields
		x := topicInfo{ID: k, Name: c.spec.label(), Revision: c.revision, Disabled: c.spec.Disabled, Review: c.alerts == nil, Drives: f.Drives, Events: f.Events}
		if u, e := endpoint(f.URL); e == nil {
			x.Server = u.Host
		}
		if last := c.link.delivery.Load(); last != nil {
			x.Status, x.Last = last.status, last.at
		}
		list = append(list, x)
	}
	return list
}

// Case, default ports and equivalent IP spellings do not create new
// destinations. Topic names and reverse-proxy paths are case sensitive.
func (s connectionSpec) destination() string {
	u, e := endpoint(s.Fields.URL)
	if e != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if ip, e := netip.ParseAddr(host); e == nil {
		host = ip.Unmap().String()
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "http" {
			port = "80"
		} else {
			port = "443"
		}
	}
	return digest(u.Scheme, host, port, u.Path, s.Topic)
}

func (book liveConnections) checkTopic(k string, s connectionSpec) error {
	if !validLabel(s.label()) || !cleanField(s.Name, 80) || strings.TrimSpace(s.Name) != s.Name ||
		s.Name != "" && (s.Name == s.Topic || s.Name == s.Secret) {
		return errors.New("Choose a short display name different from your private details.")
	}
	n := 0
	for id, c := range book {
		if id == k || c.spec.Kind != "ntfy" {
			continue
		}
		n++
		if s.destination() == c.spec.destination() {
			return errors.New("That topic is already saved. Edit its drives and alerts instead.")
		}
		if strings.EqualFold(s.label(), c.spec.label()) {
			return errors.New("Choose a different display name for this topic.")
		}
	}
	if n >= maxTopics {
		return errors.New("You can save up to eight topics.")
	}
	return nil
}

// Explicit IDs scope every mutation. An old single-topic client can only
// operate on its original slot when there are no other destinations.
func (book liveConnections) editKey(in connectionRequest) (string, error) {
	if in.Kind != "ntfy" {
		if in.ID != "" || in.Name != "" {
			return "", invalidConnection
		}
		return in.Kind, nil
	}
	if in.ID == "" {
		if in.Keep || in.Name != "" {
			return "", invalidConnection
		}
		for _, id := range book.topicIDs() {
			if id != "ntfy" || book[id].spec.Disabled {
				return "", staleDraft
			}
		}
		return "ntfy", nil
	}
	if in.ID == newTopic {
		if len(book.topicIDs()) >= maxTopics && in.Action != "cancel" {
			return "", errors.New("You can save up to eight topics.")
		}
	} else if !topicKey(in.ID) || book[in.ID] == nil {
		return "", staleDraft
	}
	return in.ID, nil
}

func (a *App) connectionSession(session string) bool {
	a.sessions.Lock()
	defer a.sessions.Unlock()
	return a.sessions.tokens[session].After(a.now())
}

// One explicit check per slot. Never hold the settings lock over a remote
// request. Other destinations, storage sampling and delivery remain independent.
func (a *App) remoteCheck(ctx context.Context, k, session string, l *link, action string) error {
	w := &a.web
	if !a.connectionSession(session) {
		return staleDraft
	}
	w.checking[k] = true
	w.mu.Unlock()
	defer func() { w.mu.Lock(); delete(w.checking, k) }()
	return l.action(ctx, nil, a.serverName(), action)
}

func (a *App) topicAction(ctx context.Context, session, k, action string, c *webConnection) error {
	if c == nil || !a.connectionSession(session) {
		return staleDraft
	}
	s := c.spec
	if action == "disable" && !s.Disabled {
		s.Disabled = true
	} else {
		if a.validateConnection(s, true) != nil || c.spec.Binding != a.connectionBinding(s.Fields) || c.alerts == nil {
			return staleDraft
		}
		switch action {
		case "enable":
			if !s.Disabled || a.validateConnection(s, false) != nil {
				return staleDraft
			}
			s.Disabled = false
		case "probe":
			// Use a separate link. A one-off saved test cannot approve a draft,
			// change the active route, or resume automatic alerts.
			l := a.connectionLink(s)
			defer l.client.CloseIdleConnections()
			if a.remoteCheck(ctx, k, session, l, "test") != nil || ctx.Err() != nil {
				c.link.delivery.Store(&topicResult{"Connection test failed", time.Now()})
				return serviceErr
			}
			if a.remoteCheck(ctx, k, session, l, "send") != nil || ctx.Err() != nil {
				c.link.delivery.Store(&topicResult{"Test unconfirmed", time.Now()})
				return errors.New("Test unconfirmed. Check the topic and access token.")
			}
			c.link.delivery.Store(&topicResult{"Test accepted by server", time.Now()})
			return nil
		default:
			return staleDraft
		}
	}
	a.web.forget(k)
	return a.commitConnection(ctx, k, &s, nil)
}
