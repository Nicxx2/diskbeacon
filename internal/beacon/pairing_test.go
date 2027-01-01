package beacon

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func paired(t *testing.T, dir, share string) (*App, string) {
	t.Helper()
	a, err := NewPairedHost(dir, "dev", share)
	if err != nil {
		t.Fatal(err)
	}
	code, err := pairCode(share)
	if err != nil || !validDigest(code) || code != a.key {
		a.Close()
		t.Fatal("missing code")
	}
	return a, code
}

func claimPair(a *App, code string) int {
	return accountRequest(a, "setup", map[string]string{"Key": code, "Username": "owner", "Password": randomID()}).Code
}

func TestU46PrivatePairing(t *testing.T) {
	dir, share := privateDir(t), privateDir(t)
	a, old := paired(t, dir, share)
	a.Close()
	a, key := paired(t, dir, share)
	if key == old || claimPair(a, old) != 401 {
		t.Fatal("previous code reused")
	}
	if _, err := os.Stat(filepath.Join(dir, "admin.key")); !os.IsNotExist(err) {
		t.Fatal("extra setup channel")
	}
	b := accountRequest(a, "dashboard", nil)
	if b.Code != 401 || !strings.Contains(b.Body.String(), `"pairing":"ready"`) || strings.Contains(b.Body.String(), key) {
		t.Fatal("unsafe setup status")
	}
	fields := map[string]string{"Key": key, "Password": key, "Username": "owner"}
	if accountRequest(a, "setup", fields).Code != 400 {
		t.Fatal("setup code as password")
	}
	winner := make(chan int, 2)
	for range 2 {
		go func() { winner <- claimPair(a, key) }()
	}
	first, second := <-winner, <-winner
	if first+second != 609 || (first != 200 && second != 200) || a.key != "" || !a.profile.Load().Welcome {
		t.Fatal(first, second)
	}
	if _, err := os.Stat(filepath.Join(share, "setup.txt")); !os.IsNotExist(err) {
		t.Fatal("proof survived claim")
	}
	a.Close()
	data, err := os.ReadFile(filepath.Join(dir, "diskbeacon.db"))
	if err != nil || bytes.Contains(data, []byte(key)) {
		t.Fatal("stored plain proof")
	}
	bapp, err := NewPairedHost(dir, "dev", share)
	if err != nil {
		t.Fatal(err)
	}
	defer bapp.Close()
	if claimPair(bapp, key) != 409 || bapp.key != "" || bapp.sessions.admin == nil {
		t.Fatal("reopened setup")
	}
	if _, err := pairCode(share); err == nil {
		t.Fatal("new file after claim")
	}
}

func TestU47PairBoundaries(t *testing.T) {
	for _, name := range []string{"expiry", "backwards", "attempts", "write", "changed", "remove", "detached"} {
		t.Run(name, func(t *testing.T) {
			dir, share := privateDir(t), privateDir(t)
			a, key := paired(t, dir, share)
			expected := 410
			switch name {
			case "expiry", "backwards":
				now := a.pair.started.Add(pairLifetime)
				if name == "backwards" {
					now = a.pair.started.Add(-time.Nanosecond)
				}
				a.now = func() time.Time { return now }
			case "attempts":
				for range 8 {
					if claimPair(a, randomID()) != 401 {
						t.Fatal("failed attempt")
					}
				}
				if claimPair(a, key) != 429 {
					t.Fatal("missing rate limit")
				}
				now := a.pair.started.Add(2 * time.Minute)
				a.now = func() time.Time { return now }
				if claimPair(a, key) != 200 {
					t.Fatal("locked out after cooldown")
				}
				a.Close()
				return
			case "write":
				if _, err := a.state.db.Exec("PRAGMA query_only=ON"); err != nil {
					t.Fatal(err)
				}
				expected = 503
			case "detached":
				if os.Rename(share, filepath.Join(privateDir(t), "old")) != nil || os.Mkdir(share, 0700) != nil {
					t.Fatal("replace directory")
				}
			case "changed", "remove":
				path := filepath.Join(share, "setup.txt")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if name == "changed" {
					if err := os.WriteFile(path, []byte(randomID()+"\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if got := claimPair(a, key); got != expected || a.sessions.admin != nil || len(a.sessions.tokens) != 0 {
				t.Fatal("unsafe claim", got)
			}
			if claimPair(a, key) != 410 {
				t.Fatal("expired proof accepted")
			}
			a.Close()
			b, fresh := paired(t, dir, share)
			defer b.Close()
			if fresh == key || claimPair(b, key) != 401 || claimPair(b, fresh) != 200 {
				t.Fatal("failed renewal")
			}
		})
	}
}

func TestS69PairIsolation(t *testing.T) {
	dir, share := privateDir(t), privateDir(t)
	reject := func(path string) {
		t.Helper()
		a, e := NewPairedHost(dir, "dev", path)
		if e == nil {
			a.Close()
			t.Fatal("accepted unsafe path")
		}
	}
	reject(dir)
	reject(filepath.Join(share, "absent"))
	if os.Chmod(share, 0755) != nil {
		t.Fatal("chmod")
	}
	reject(share)
	if os.Chmod(share, 0700) != nil {
		t.Fatal("chmod")
	}
	link := filepath.Join(privateDir(t), "link")
	if os.Symlink(share, link) != nil {
		t.Fatal("link")
	}
	reject(link)
	path := filepath.Join(share, "setup.txt")
	target := filepath.Join(privateDir(t), "sentinel")
	if os.WriteFile(target, []byte("do not change"), 0600) != nil || os.Symlink(target, path) != nil {
		t.Fatal("sentinel")
	}
	reject(share)
	if os.Remove(path) != nil || os.Link(target, path) != nil {
		t.Fatal("hard link")
	}
	reject(share)
	if data, e := os.ReadFile(target); e != nil || string(data) != "do not change" {
		t.Fatal("modified unrelated file")
	}
	if os.Remove(path) != nil {
		t.Fatal("remove")
	}
	a, key := paired(t, dir, share)
	defer a.Close()
	if b, err := NewPairedHost(privateDir(t), "dev", share); err == nil {
		b.Close()
		t.Fatal("shared pairing authority")
	}
	if claimPair(a, key) != 200 {
		t.Fatal("interfered with active owner")
	}
}

func TestU49PairRecovery(t *testing.T) {
	dir, share := privateDir(t), privateDir(t)
	legacy, err := NewHost(dir, "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	old := legacy.key
	legacy.Close()
	if a, err := NewPairedHost(dir, "dev", share); err == nil {
		a.Close()
		t.Fatal("replaced existing unclaimed setup")
	}
	if original, err := SetupCode(dir); err != nil || original != old {
		t.Fatal("changed original setup method")
	}
	dir = privateDir(t)
	// A hard stop can leave a well-formed file on disk. A stopped backup
	// never needs a copy of the setup volume to preserve an account.
	path := filepath.Join(share, pairFile)
	if os.WriteFile(path, []byte(old+"\n"), 0600) != nil {
		t.Fatal("stale file fixture")
	}
	a, key := paired(t, dir, share)
	if key == old || claimPair(a, old) != 401 || claimPair(a, key) != 200 {
		t.Fatal("stale file after restart")
	}
	a.Close()
	backup, err := os.ReadFile(filepath.Join(dir, "diskbeacon.db"))
	if err != nil {
		t.Fatal(err)
	}
	restored := privateDir(t)
	if os.WriteFile(filepath.Join(restored, "diskbeacon.db"), backup, 0600) != nil {
		t.Fatal("restore")
	}
	b, err := NewPairedHost(restored, "dev", filepath.Join(share, "absent"))
	if err != nil {
		t.Fatal(err)
	}
	if claimPair(b, key) != 409 || b.pair != nil || b.sessions.admin.Username != "owner" {
		t.Fatal("restored account reopened")
	}
	if _, err := b.state.db.Exec("DELETE FROM settings WHERE k='administrator'"); err != nil {
		t.Fatal(err)
	}
	b.Close()
	if bad, err := NewPairedHost(restored, "dev", share); err == nil {
		bad.Close()
		t.Fatal("damaged administrator state reopened")
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("published proof for damaged state")
	}
}

func TestS76PairDirectory(t *testing.T) {
	for _, kind := range []string{"extra-first", "extra-last", "marker-data", "marker-link", "marker-dir", "marker-hardlink", "empty-marker"} {
		t.Run(kind, func(t *testing.T) {
			share := privateDir(t)
			code := filepath.Join(share, pairFile)
			marker := filepath.Join(share, ".keep")
			other := filepath.Join(privateDir(t), "empty")
			old := randomID() + "\n"
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			extra := func() { must(os.WriteFile(filepath.Join(share, "unrelated"), nil, 0600)) }
			if kind == "extra-first" {
				extra()
			}
			must(os.WriteFile(code, []byte(old), 0600))
			switch kind {
			case "extra-last":
				extra()
			case "marker-data":
				must(os.WriteFile(marker, []byte("existing"), 0600))
			case "marker-dir":
				must(os.Mkdir(marker, 0700))
			case "marker-link", "marker-hardlink":
				must(os.WriteFile(other, nil, 0600))
				if kind == "marker-link" {
					must(os.Symlink(other, marker))
				} else {
					must(os.Link(other, marker))
				}
			case "empty-marker":
				must(os.WriteFile(marker, nil, 0644))
			}
			a, err := NewPairedHost(privateDir(t), "dev", share)
			if err == nil {
				defer a.Close()
			}
			got, readErr := os.ReadFile(code)
			if kind == "empty-marker" {
				if err != nil || readErr != nil || string(got) == old || string(got) != a.key+"\n" {
					t.Fatal("valid restart failed")
				}
				return
			}
			if err == nil {
				t.Error("accepted a non-private setup directory")
			}
			if readErr != nil || string(got) != old {
				t.Error("modified a rejected directory")
			}
		})
	}
}

func TestPrivateConsoleBound(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if waitConsole(r, 10*time.Millisecond) {
		t.Fatal("timeout treated as input")
	}
	if _, err = w.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	if !waitConsole(r, time.Second) {
		t.Fatal("Enter did not release console")
	}
	var b [1]byte
	r.Read(b[:])
	w.Close()
	if !waitConsole(r, time.Second) {
		t.Fatal("closed console did not exit")
	}
}
