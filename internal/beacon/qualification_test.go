package beacon

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestD07LostDatabase(t *testing.T) {
	for _, fault := range []string{"missing", "truncated", "unversioned", "foreign", "orphan-key"} {
		t.Run(fault, func(t *testing.T) {
			dir := privateDir(t)
			path := filepath.Join(dir, "diskbeacon.db")
			if fault == "orphan-key" {
				if _, err := adminKey(dir, ""); err != nil {
					t.Fatal(err)
				}
			} else {
				s, err := openState(dir)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.createAdministrator(newAdministrator("owner", randomID()), nil); err != nil {
					t.Fatal(err)
				}
				s.Close()
				switch fault {
				case "missing":
					err = os.Rename(path, path+".offline")
				case "truncated":
					err = os.Truncate(path, 0)
				case "unversioned", "foreign":
					if fault == "foreign" {
						if err = os.Rename(path, path+".offline"); err != nil {
							t.Fatal(err)
						}
					}
					var db *sql.DB
					db, err = sql.Open("sqlite", path)
					if err != nil {
						t.Fatal(err)
					}
					if fault == "unversioned" {
						_, err = db.Exec("PRAGMA user_version=0")
					} else {
						_, err = db.Exec("CREATE TABLE unrelated(n INTEGER)")
					}
					db.Close()
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			before, _ := os.ReadFile(path)
			if a, err := New(Config{Server: "fixture"}, dir, "", "test"); err == nil {
				a.Close()
				t.Fatal("damaged state accepted as a fresh installation")
			}
			after, err := os.ReadFile(path)
			if string(before) != string(after) || ((fault == "missing" || fault == "orphan-key") && !os.IsNotExist(err)) {
				t.Fatal("database created or rewritten during recovery")
			}
		})
	}
}

func TestD08DetachedState(t *testing.T) {
	for _, name := range []string{"instance.lock", "diskbeacon.db", "directory"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(privateDir(t), "state")
			s, err := openState(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			path := filepath.Join(dir, name)
			if name == "directory" {
				path = dir
			}
			if err = os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			if name == "directory" {
				err = os.Mkdir(path, 0700)
			} else {
				err = os.WriteFile(path, nil, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if name == "instance.lock" {
				if other, err := openState(dir); err == nil {
					other.Close()
					t.Error("second controller acquired replaced lock")
				}
			}
			s.observe(newTarget(volume()).record(time.Now(), readGB(60), ""))
			if bad, _, _ := s.snapshot(); !bad {
				t.Error("state replacement missed")
			}
			if s.save("example", 1) == nil || s.saveCommand([]actionEntry{{Action: "Pause"}}, nil) == nil {
				t.Fatal("journal still writable after replacement")
			}
		})
	}
}

func TestD09LiveTruncate(t *testing.T) {
	dir := filepath.Join(privateDir(t), "test state %20 + α")
	s, err := openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v := newTarget(volume()).record(time.Now(), readGB(60), "")
	s.observe(v)
	if err := os.Truncate(filepath.Join(dir, "diskbeacon.db"), 0); err != nil {
		t.Fatal(err)
	}
	// An unchanged sample normally causes no database access.
	s.observe(v)
	if bad, _, _ := s.snapshot(); !bad {
		t.Fatal("live truncation missed during unchanged observation")
	}
	if s.saveCommand([]actionEntry{{Action: "Pause"}}, nil) == nil {
		t.Fatal("journal accepted after live truncation")
	}
}

// DELETE journals require EXTRA to sync the directory after unlinking
// a committed journal. Connection-local pragmas must survive a reconnect.
func TestD10DurableCommit(t *testing.T) {
	s, err := openState(privateDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, phase := range []string{"initial", "replacement"} {
		var sync, timeout int
		var mode string
		if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if err := s.db.QueryRow("PRAGMA synchronous").Scan(&sync); err != nil {
			t.Fatal(err)
		}
		if err := s.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
			t.Fatal(err)
		}
		if mode != "delete" || sync != 3 || timeout != 1000 {
			t.Errorf("%s connection mode=%s synchronous=%d timeout=%d", phase, mode, sync, timeout)
		}
		s.db.SetMaxIdleConns(0)
		s.db.SetMaxIdleConns(1)
	}
}

// A command can arrive between directory checks, before an observation
// has published a storage problem. The intent write is a separate gate.
func TestD12DetachedCommand(t *testing.T) {
	f := &fakeTorrent{version: "v5.0.4", state: "stalledDL"}
	a, dir := fakeApp(t, f)
	defer a.Close()
	if err := a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "instance.lock")
	if err := os.Rename(lock, lock+".disconnected"); err != nil {
		t.Fatal(err)
	}
	if a.tick(a.ctx, "") == nil || f.writes.Load() != 0 || !a.state.degraded || len(a.guard.mode) != 0 {
		t.Fatal("lost lock did not disarm the controller before dispatch")
	}
	if err := os.Rename(lock+".disconnected", lock); err != nil {
		t.Fatal(err)
	}
	if a.control(a.ctx, controlInput{Kind: "qb", Action: "pause"}) == nil || f.writes.Load() != 0 {
		t.Fatal("restoring the file silently cleared a state failure")
	}
}

// A corrupt page outside the tables needed at startup must also fail the
// integrity check. Do not repair or reset a damaged database on the fly.
func TestD13DamagedPage(t *testing.T) {
	dir := privateDir(t)
	s, err := openState(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	if _, err := s.db.Exec("CREATE TABLE fixture(n INTEGER)"); err != nil {
		t.Fatal(err)
	}
	var page, size int64
	if err := s.db.QueryRow("PRAGMA page_size").Scan(&size); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT rootpage FROM sqlite_master WHERE name='fixture'").Scan(&page); err != nil {
		t.Fatal(err)
	}
	if size < 512 || page < 2 {
		t.Fatal("missing fixture page")
	}
	s.Close()
	s = nil
	path := filepath.Join(dir, "diskbeacon.db")
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt([]byte{0}, (page-1)*size)
	if closeErr := file.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	damaged, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened, err := openState(dir); err == nil {
		reopened.Close()
		t.Fatal("corrupt unused page accepted")
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(damaged) {
		t.Fatal("rewrote damaged state")
	}
}
