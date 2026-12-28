package beacon

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"
)

type Event struct {
	Time              time.Time
	ID, State, Reason string
	Available         uint64
	Peak              int
}
type Point struct {
	Time             time.Time
	Available, Total uint64
}
type State struct {
	db              *sql.DB
	lock, directory *os.File
	identities      [3]unix.Stat_t
	mu              sync.Mutex
	last            map[string]Event
	mounts          map[string]mountBinding
	history, daily  map[string][]Point
	recent          []Event
	degraded        bool
}

func openState(dir string) (*State, error) {
	// Do not create state via an indirect path into a monitored tree.
	if strings.ContainsAny(dir, "?#") {
		return nil, errors.New("invalid database directory")
	}
	parent, e := unix.Openat2(unix.AT_FDCWD, filepath.Dir(dir), &unix.OpenHow{Flags: unix.O_DIRECTORY | unix.O_PATH | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if e != nil {
		return nil, errors.New("state parent must exist without symlinks")
	}
	defer unix.Close(parent)
	if e := unix.Mkdirat(parent, filepath.Base(dir), 0700); e != nil && e != unix.EEXIST {
		return nil, e
	}
	d, err := os.Lstat(dir)
	if err != nil || !d.IsDir() || d.Mode().Perm()&0077 != 0 {
		return nil, errors.New("state must be a private directory with mode 0700")
	}
	// Hold the directory as well as the legacy file lock. Recreating the
	// lock file must not create another controller for this directory.
	fd, e := unix.Openat2(parent, filepath.Base(dir), &unix.OpenHow{Flags: unix.O_DIRECTORY | unix.O_RDONLY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if e != nil {
		return nil, errors.New("cannot open private state directory")
	}
	directory := os.NewFile(uintptr(fd), dir)
	keep := false
	defer func() {
		if !keep {
			directory.Close()
		}
	}()
	if unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB) != nil {
		return nil, errors.New("state directory already in use or locking unavailable")
	}
	var dbStat unix.Stat_t
	existing, remnants := false, false
	for _, name := range []string{"diskbeacon.db", "diskbeacon.db-journal", "diskbeacon.db-shm", "diskbeacon.db-wal", "instance.lock", "admin.key"} {
		var st unix.Stat_t
		e := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
		if e == unix.ENOENT {
			continue
		}
		if e != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 {
			return nil, errors.New("state files must be private regular files")
		}
		if name == "diskbeacon.db" {
			existing, dbStat = true, st
		} else {
			remnants = true
		}
	}
	if (!existing && remnants) || (existing && dbStat.Size == 0) {
		return nil, errors.New("missing or empty state database, verify storage and restore a matching private backup")
	}
	lock, e := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, e
	}
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		lock.Close()
		return nil, errors.New("state directory already in use")
	}
	if !existing {
		// Exclusive creation distinguishes a new install from an existing
		// zero-byte database. SQLite must never recreate a vanished file.
		file, err := unix.Openat(fd, "diskbeacon.db", unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
		if err != nil {
			lock.Close()
			return nil, err
		}
		e = unix.Fstat(file, &dbStat)
		unix.Close(file)
		if e != nil {
			lock.Close()
			return nil, e
		}
	}
	s := &State{lock: lock, directory: directory, last: map[string]Event{}, mounts: map[string]mountBinding{}, history: map[string][]Point{}, daily: map[string][]Point{}, recent: []Event{}}
	s.identities[2] = dbStat
	if unix.Fstat(fd, &s.identities[0]) != nil || unix.Fstat(int(lock.Fd()), &s.identities[1]) != nil || !s.sameFiles(!existing) {
		lock.Close()
		return nil, errors.New("state directory changed during startup")
	}
	// With DELETE journals, EXTRA also flushes the directory after SQLite
	// unlinks a committed journal. FULL alone can lose an acknowledged
	// decision on power loss. Apply both pragmas to every new connection.
	options := url.Values{"mode": {"rw"}, "_pragma": {"busy_timeout(1000)", "synchronous(EXTRA)"}}
	uri := url.URL{Scheme: "file", Path: filepath.Join(dir, "diskbeacon.db"), RawQuery: options.Encode()}
	db, e := sql.Open("sqlite", uri.String())
	if e != nil {
		lock.Close()
		return nil, e
	}
	s.db = db
	db.SetMaxOpenConns(1)
	keep = true
	if e = s.init(!existing); e != nil {
		s.Close()
		return nil, e
	}
	return s, nil
}
func (s *State) Close() { s.db.Close(); s.lock.Close(); s.directory.Close() }

// Caller holds mu or is opening the store. A detached state volume
// requires operator review even if the old paths later come back.
func (s *State) attached() bool { return s.sameFiles(false) }

// Check the private store on explicit scan requests, including requests from
// stale tabs. A detached store stays degraded until the operator restores it.
func (s *State) scanReady() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.attached()
}

func (s *State) sameFiles(creating bool) bool {
	if s.degraded {
		return false
	}
	for i, path := range [...]string{s.directory.Name(), s.lock.Name(), filepath.Join(s.directory.Name(), "diskbeacon.db")} {
		var now unix.Stat_t
		old := &s.identities[i]
		if unix.Lstat(path, &now) != nil || old.Dev != now.Dev || old.Ino != now.Ino ||
			(i > 0 && now.Nlink != 1) || (i == 0 && now.Mode&0077 != 0) || (i == 2 && !creating && now.Size == 0) {
			s.degraded = true
			return false
		}
	}
	return true
}
func (s *State) init(fresh bool) error {
	var ver int
	if e := s.db.QueryRow("PRAGMA user_version").Scan(&ver); e != nil {
		return e
	}
	if fresh != (ver == 0) {
		return errors.New("unrecognised state database, restore a matching private backup")
	}
	if ver > 2 || ver < 0 {
		return errors.New("newer database schema, restore a compatible backup")
	}
	var mode string
	var syncLevel int
	if s.db.QueryRow("PRAGMA journal_mode").Scan(&mode) != nil || mode != "delete" ||
		s.db.QueryRow("PRAGMA synchronous").Scan(&syncLevel) != nil || syncLevel != 3 {
		return errors.New("private state needs SQLite DELETE journaling and synchronous EXTRA")
	}
	if !fresh {
		var result string
		if err := s.db.QueryRow("PRAGMA quick_check(1)").Scan(&result); err != nil || result != "ok" {
			return errors.New("state integrity check failed, restore a matching private backup")
		}
	}
	if ver == 0 {
		tx, e := s.db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		_, e = tx.Exec("CREATE TABLE settings (k TEXT PRIMARY KEY, payload TEXT NOT NULL); CREATE TABLE events(seq INTEGER PRIMARY KEY, payload TEXT NOT NULL); PRAGMA user_version=1")
		if e != nil {
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
	}
	rows, e := s.db.Query("SELECT payload FROM events ORDER BY seq DESC LIMIT 200")
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var event Event
		var data []byte
		if e = rows.Scan(&data); e != nil {
			return e
		}
		if e = json.Unmarshal(data, &event); e != nil {
			return e
		}
		s.recent = append(s.recent, event)
	}
	return rows.Err()
}
func (s *State) get(key string, val any) error {
	var b []byte
	e := s.db.QueryRow("SELECT payload FROM settings WHERE k=?", key).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	return json.Unmarshal(b, val)
}

type execer interface {
	Exec(string, ...any) (sql.Result, error)
}

func put(db execer, key string, val any) error {
	b, e := json.Marshal(val)
	if e != nil {
		return e
	}
	_, e = db.Exec("INSERT INTO settings(k,payload) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET payload=excluded.payload", key, string(b))
	return e
}
func (s *State) save(key string, val any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.attached() {
		return errors.New("state offline")
	}
	if e := put(s.db, key, val); e != nil {
		s.degraded = true
		return e
	}
	return nil
}
func (s *State) load(t *target) error {
	var last Event
	var points []Point
	id := t.v.ID
	for _, kv := range []struct {
		k string
		v any
	}{{"rules/", &t.rules}, {"last/", &last}, {"history/", &points}} {
		if e := s.get(kv.k+id, kv.v); e != nil {
			return e
		}
	}
	if e := t.rules.Validate(0); e != nil {
		return e
	}
	if err := s.loadWarnings(t); err != nil {
		return err
	}
	var enrolled mountBinding
	if e := s.get("mount/"+id, &enrolled); e != nil {
		return e
	}
	if enrolled != (mountBinding{}) {
		if !validDigest(enrolled.Marker) || !validDigest(enrolled.Identity) {
			return errors.New("invalid enrolled mount")
		}
		if enrolled.Marker == digest("") {
			t.expectedRoot = enrolled.Identity
		} else if t.v.Marker == "" || enrolled.Marker == digest(t.v.Marker) {
			t.expected = enrolled.Identity
		}
		s.mounts[id] = enrolled
	}
	if err := s.loadDaily(id); err != nil {
		return err
	}
	s.history[id] = points
	s.last[id] = last
	if last.State != "" && last.State != "Normal" {
		t.tr.State = last.State
	}
	return nil
}
func (s *State) snapshot() (bool, []Event, map[string][]Point) {
	s.mu.Lock()
	defer s.mu.Unlock()
	history := make(map[string][]Point)
	for k, h := range s.history {
		history[k] = h
	}
	return s.degraded, s.recent, history
}

const historyPeriod = 7 * 24 * time.Hour

// History is chronological and immutable once published. Trim dashboard
// slices without rewriting an idle disk or modifying a concurrent snapshot.
func visiblePoints(points []Point, now time.Time) []Point {
	cutoff := now.Add(-historyPeriod)
	first := sort.Search(len(points), func(i int) bool { return points[i].Time.After(cutoff) })
	end := sort.Search(len(points), func(i int) bool { return points[i].Time.After(now) })
	return points[first:end]
}

// Unchanged capacity never causes periodic database writes. A wall clock
// correction must not block new samples until a future timestamp catches up.
func (s *State) observe(v View) *Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.observeLocked(v)
}
func (s *State) observeLocked(v View) *Event {
	if !s.attached() {
		return nil
	}
	h := s.history[v.ID]
	add := v.State != "Unavailable" && v.State != "Stale" && v.Total > 0
	rollback := add && len(h) > 0 && v.Good.Before(h[len(h)-1].Time)
	if rollback {
		// Only replace the invalid future tail in the next committed snapshot.
		h = h[:sort.Search(len(h), func(i int) bool { return h[i].Time.After(v.Good) })]
	}
	if len(h) > 0 {
		p := h[len(h)-1]
		add = add && v.Good.Sub(p.Time) >= 15*time.Minute && (p.Available != v.Available || p.Total != v.Total)
	}
	prev := s.last[v.ID]
	// A muted pressure sample keeps either zero or the outstanding outage
	// peak. Re-arm on the next fresh reading, never on a settings write.
	pressure := v.State == "Critical" || v.State == "Warning"
	change := prev.State != v.State || pressure && !v.WarningsOff && (prev.Peak == 0 || prev.Peak == 3)
	enroll := v.binding.Identity != "" && v.binding != s.mounts[v.ID] && v.State != "Unavailable" && v.State != "Stale"
	if !add && !rollback && !change && !enroll {
		return nil
	}
	tx, e := s.db.Begin()
	if e != nil {
		s.degraded = true
		return nil
	}
	defer tx.Rollback()
	// Keep the incident high-water mark through jitter and restarts.
	level := map[string]int{"Warning": 1, "Critical": 2, "Unavailable": 3}[v.State]
	// Unreachable storage says nothing about free space. On its return
	// alert once for real pressure, even across a restart or recovery jitter.
	prior := prev.Peak
	if prior == 3 && pressure && !v.WarningsOff {
		prior = 0
	}
	alert := level > prior || v.State == "Normal" && prior != 0
	peak := max(prior, level)
	if v.State == "Normal" {
		peak = 0
	}
	ev := Event{v.Checked.UTC(), v.ID, v.State, v.Reason, v.Available, peak}
	logEvent := change && (prev.State != "" || v.State != "Normal")
	// Even when muted, persist the true state for safety after restart.
	// Keep outage detection and its eventual recovery, but never invent
	// a recovery for an incident which the user chose not to receive.
	if v.WarningsOff && pressure {
		ev.Peak = prior
		if prior != 3 {
			ev.Peak = 0
		}
		logEvent = false
	} else if (v.State == "Recovering" || v.State == "Normal") && prior == 0 {
		logEvent = false
	}
	// Fold yesterday into the daily archive on the next changed reading.
	// A corrected clock must also retire any future tail, even on an
	// unchanged reading. Publish both slices only after the commit.
	daily := s.daily[v.ID]
	if rollback || add && len(h) > 0 && midnight(h[len(h)-1].Time) != midnight(v.Good) {
		daily = dailyPoints(daily, h, v.Good, true)
		if !slices.Equal(daily, s.daily[v.ID]) {
			e = put(tx, "daily/"+v.ID, daily)
		}
	}
	if add {
		first := max(0, len(h)-671)
		for first < len(h) && v.Good.Sub(h[first].Time) >= historyPeriod {
			first++
		}
		h = append(append([]Point{}, h[first:]...), Point{v.Good.UTC(), v.Available, v.Total})
	}
	if e == nil && (add || rollback) {
		e = put(tx, "history/"+v.ID, h)
	}
	if e == nil && enroll {
		e = put(tx, "mount/"+v.ID, v.binding)
	}
	if e == nil && change {
		e = put(tx, "last/"+v.ID, ev)
	}
	if e == nil && logEvent {
		b, _ := json.Marshal(ev)
		_, e = tx.Exec("INSERT INTO events(payload) VALUES (?)", string(b))
		if e == nil {
			_, e = tx.Exec("DELETE FROM events WHERE seq <= (SELECT MAX(seq)-200 FROM events)")
		}
	}
	if e != nil || tx.Commit() != nil {
		s.degraded = true
		return nil
	}
	if add || rollback {
		s.daily[v.ID] = daily
		s.history[v.ID] = h
	}
	if enroll {
		s.mounts[v.ID] = v.binding
	}
	s.last[v.ID] = ev
	if !logEvent {
		return nil
	}
	s.recent = append([]Event{ev}, s.recent[:min(len(s.recent), 199)]...)
	if !alert {
		return nil
	}
	return &ev
}
