package beacon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Docker takes a private snapshot of the selected trees when starting the
// reader. A clean exit lets unless-stopped reacquire them, without a Docker
// socket, a writable propagated submount or a restart of the web process.
type mountRefresh struct {
	mu      sync.Mutex
	ctx     context.Context
	stop    context.CancelFunc
	path    string
	started time.Time
	pending string
	blocked bool
}

type refreshHistory struct {
	Last     string
	Attempts []int64
}

// Only a missing bind below an explicitly shared tree can benefit from a
// restart. Ignore the reader's own ephemeral mount IDs in the retry key.
func refreshKey(rows []hostEntry, limited bool) string {
	if limited {
		return ""
	}
	var keys []string
	for _, row := range rows {
		if row.Locked && row.refreshKey != "" {
			keys = append(keys, row.refreshKey)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	slices.Sort(keys)
	return digest(strings.Join(keys, ""))
}

func (m *mountRefresh) next(key string, now int64) (refreshHistory, bool) {
	var h refreshHistory
	info, err := os.Lstat(m.path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 512 {
			return h, false
		}
		data, e := os.ReadFile(m.path)
		if e != nil || json.Unmarshal(data, &h) != nil || !validDigest(h.Last) || len(h.Attempts) == 0 || len(h.Attempts) > 3 || h.Last == key {
			return h, false
		}
	} else if !os.IsNotExist(err) {
		return h, false
	}
	next := refreshHistory{Last: key}
	var last int64
	for _, at := range h.Attempts {
		if at <= last || at > now || now-at < 60 {
			return h, false
		}
		last = at
		if now-at < 3600 {
			next.Attempts = append(next.Attempts, at)
		}
	}
	if len(next.Attempts) >= 3 {
		return h, false
	}
	next.Attempts = append(next.Attempts, now)
	return next, true
}

func (m *mountRefresh) record(h refreshHistory) bool {
	f, e := os.CreateTemp(filepath.Dir(m.path), ".refresh-*")
	if e != nil {
		return false
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(h)
	if e == nil {
		e = f.Sync()
	}
	return f.Close() == nil && e == nil && os.Rename(f.Name(), m.path) == nil
}

func (m *mountRefresh) consider(r *hostReader, key string) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending != "" {
		return key != "" && key == m.pending
	}
	if key == "" || m.blocked || m.ctx.Err() != nil {
		return false
	}
	if _, ok := m.next(key, time.Now().Unix()); !ok {
		return false
	}
	m.pending = key
	// Coalesce a burst, wait out Docker's successful-start window and
	// re-read both mount tables. Never exit for a transient or partial list.
	delay := max(4*time.Second, time.Until(m.started.Add(12*time.Second)))
	time.AfterFunc(delay, func() { m.confirm(r, key) })
	return true
}

func (m *mountRefresh) confirm(r *hostReader, key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pending = ""
	if m.ctx.Err() != nil || key == "" || m.blocked {
		return
	}
	// A late addition must not interrupt a deliberate scan on another drive.
	if !r.scanning.TryLock() {
		return
	}
	defer r.scanning.Unlock()
	rows, limited, err := r.catalog()
	if err != nil || refreshKey(rows, limited) != key {
		return
	}
	h, ok := m.next(key, time.Now().Unix())
	if !ok {
		return
	}
	m.blocked = true
	if m.record(h) && m.ctx.Err() == nil {
		m.stop()
	}
}
