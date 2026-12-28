package beacon

import (
	"maps"
	"slices"
	"time"
)

// A location is a hint for the inbox only. It never authenticates a device.
// Zero means seen, -1 means pending, a positive value defers the prompt.
type locationInbox struct {
	Seen map[string]int64
}

func locationKey(name, fs string) string { return digest("notice", name, fs) }
func (b *locationInbox) valid() bool {
	if b == nil {
		return true
	}
	if b.Seen == nil || len(b.Seen) > 256 {
		return false
	}
	for k, at := range b.Seen {
		if !validDigest(k) || at < -1 || at > 253402300799 {
			return false
		}
	}
	return true
}
func (b *locationInbox) due(x location, now time.Time) bool {
	if b == nil {
		return false
	}
	when := b.Seen[locationKey(x.Name, x.Filesystem)]
	return when != 0 && (when <= now.Unix() || when > now.Add(day).Unix())
}

func (m *driveManager) enableNotices() {
	m.mu.Lock()
	m.tracking = true
	m.mu.Unlock()
	m.observeLocations()
}

// Called once per published inventory, never by a dashboard GET. Only a
// complete, stable list may establish the baseline or announce arrivals.
func (m *driveManager) observeLocations() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.tracking || m.app.ctx.Err() != nil {
		return
	}
	d := m.app.discovery.snapshot(time.Now)
	if d.Checking || d.Checked.IsZero() || d.Unavailable || d.Limited || d.Refreshing {
		return
	}
	menu, _ := m.menu(d)
	seen := map[string]int64{}
	if m.book.Inbox != nil {
		seen = maps.Clone(m.book.Inbox.Seen)
	}
	present := map[string]bool{}
	var batch []location
	for _, row := range menu.Rows {
		if row.Mode != "available" || !row.Available {
			continue
		}
		key := locationKey(row.Relative, row.Filesystem)
		present[key] = true
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = 0
		if m.book.Inbox != nil {
			seen[key] = -1
			batch = append(batch, row.item)
		}
	}
	if m.book.Inbox != nil && maps.Equal(seen, m.book.Inbox.Seen) {
		return
	}
	// Bound remembered absent locations even on hosts with high mount churn.
	if len(seen) > 256 {
		for _, key := range slices.Sorted(maps.Keys(seen)) {
			if !present[key] {
				delete(seen, key)
			}
			if len(seen) <= 256 {
				break
			}
		}
	}
	if len(seen) > 256 {
		return
	}
	next := m.book
	next.Inbox = &locationInbox{Seen: seen}
	if m.app.state.save(m.key, next) != nil {
		return
	}
	m.book = next
	if len(batch) == 0 {
		return
	}
	for _, c := range m.app.web.current() {
		if c.spec.Kind != "ntfy" || c.ctx.Err() != nil || !slices.Contains(c.spec.Fields.Events, newStorage) {
			continue
		}
		// At most one waiting summary. No replay to a future subscription.
		select {
		case <-c.discovered:
		default:
		}
		select {
		case c.discovered <- batch:
		default:
		}
	}
}

const newStorage = "NewStorage"

func (a *App) sendDiscovery(c *webConnection, batch []location) {
	c.link.deliverCurrent(c.ctx, a.serverName(), View{State: newStorage}, func() bool {
		m := a.drives
		if m == nil || a.web.current()[c.key] != c {
			return false
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		d := a.discovery.snapshot(time.Now)
		if d.Unavailable || d.Limited || d.Refreshing || d.Checking {
			return false
		}
		menu, _ := m.menu(d)
		for _, row := range menu.Rows {
			if row.New && slices.Contains(batch, row.item) {
				return true
			}
		}
		return false
	}, time.Second)
}
