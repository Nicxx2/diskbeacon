package beacon

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func privateDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.Chmod(d, 0700); err != nil {
		t.Fatal(err)
	}
	return d
}
func TestS08D02Restart(t *testing.T) {
	d := privateDir(t)
	s, e := openState(d)
	if e != nil {
		t.Fatal(e)
	}
	if s2, e := openState(d); e == nil {
		s2.Close()
		t.Fatal("concurrent instance")
	}
	x := newTarget(volume())
	now := time.Now()
	r := Defaults()
	r.Warning = 11
	if e = s.save("rules/test", r); e != nil {
		t.Fatal(e)
	}
	if s.observe(x.record(now, readGB(2), "")) == nil {
		t.Fatal("event")
	}
	s.Close()
	s, e = openState(d)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	y := newTarget(volume())
	if e = s.load(y); e != nil || y.rules != r {
		t.Fatal(y.rules, e)
	}
	if ev := s.observe(y.record(now.Add(time.Hour), readGB(2), "")); ev != nil {
		t.Fatal("duplicate")
	}
	if v := y.record(now.Add(2*time.Hour), readGB(60), ""); v.State != "Recovering" {
		t.Fatal(v)
	}
	_, evs, h := s.snapshot()
	if len(evs) != 1 || len(h["test"]) != 1 {
		t.Fatal(evs, h)
	}
}
func TestD02RejectNewOrFailedMigration(t *testing.T) {
	for _, stmt := range []string{"PRAGMA user_version=99", "CREATE TABLE events(seq INTEGER)"} {
		d := privateDir(t)
		db, e := sql.Open("sqlite", filepath.Join(d, "diskbeacon.db"))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(stmt); e != nil {
			t.Fatal(e)
		}
		db.Close()
		if s, e := openState(d); e == nil {
			s.Close()
			t.Fatal("accepted bad schema")
		}
		db, e = sql.Open("sqlite", filepath.Join(d, "diskbeacon.db"))
		if e != nil {
			t.Fatal(e)
		}
		var n int
		if e = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='settings'").Scan(&n); e != nil || n != 0 {
			t.Fatal("migration left changes", n, e)
		}
		db.Close()
	}
}
func TestS09ReadOnly(t *testing.T) {
	s, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.db.Exec("PRAGMA query_only=ON"); e != nil {
		t.Fatal(e)
	}
	if s.observe(newTarget(volume()).record(time.Now(), readGB(4), "")) != nil {
		t.Fatal("unsaved event")
	}
	if bad, _, _ := s.snapshot(); !bad {
		t.Fatal("missing warning")
	}
}
func TestR01Unchanged(t *testing.T) {
	s, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	now := time.Now()
	x := newTarget(volume())
	for i := range 500 {
		s.observe(x.record(now.Add(time.Duration(i)*time.Minute), readGB(80), ""))
	}
	var n int
	if e = s.db.QueryRow("SELECT total_changes()").Scan(&n); e != nil || n != 2 {
		t.Fatal("write amplification", n, e)
	}
}

func TestN02NoRepeatedAlerts(t *testing.T) {
	s, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	x := newTarget(volume())
	x.rules.Dwell = 30
	now := time.Now()
	for i, step := range []struct {
		free  uint64
		alert bool
	}{
		{8, true}, {13, false}, {9, false}, {4, true}, {12, false}, {4, false}, {15, false}, {15, true}, {8, true},
	} {
		v := x.record(now.Add(time.Duration(i)*30*time.Second), readGB(step.free), "")
		if (s.observe(v) != nil) != step.alert {
			t.Errorf("sample %d, state %s, expected alert %t", i, v.State, step.alert)
		}
	}
}
func TestStateCannotFollowMonitoredSymlink(t *testing.T) {
	root := t.TempDir()
	v := volume()
	v.Path = filepath.Join(root, "monitored")
	if e := os.Mkdir(v.Path, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(v.Path, filepath.Join(root, "alias")); e != nil {
		t.Fatal(e)
	}
	a, e := New(Config{Server: "test", Volumes: []Volume{v}}, filepath.Join(root, "alias", "state"), "", "test")
	if e == nil {
		a.Close()
		t.Fatal("state path escaped through parent symlink")
	}
	if _, err := os.Stat(filepath.Join(v.Path, "state")); !os.IsNotExist(err) {
		t.Fatal("state directory created inside monitored tree")
	}
}
