package beacon

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Keep password verification independent of volume polling. Version the KDF
// separately from the SQLite schema so parameters can change in a later build.
const passwordScheme = "pbkdf2-hmac-sha256-600000"

type administrator struct {
	Username, Scheme string
	Salt, Hash       []byte
	// A one-way fingerprint of the random 256-bit setup code. Never
	// authenticate with it. Older schema-2 accounts have no fingerprint.
	SetupDigest []byte `json:",omitempty"`
}

func (u administrator) valid() bool {
	return idPattern.MatchString(u.Username) && u.Scheme == passwordScheme && len(u.Salt) == 16 && len(u.Hash) == 32 &&
		(len(u.SetupDigest) == 0 || len(u.SetupDigest) == sha256.Size)
}

func passwordHash(password string, salt []byte) []byte {
	// All KDF parameters and the salt length are fixed, including for stored data.
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		panic("invalid fixed PBKDF2 parameters")
	}
	return key
}
func validPassword(s string) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= 12 && n <= 128 && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n\x00")
}
func newAdministrator(name, password string) administrator {
	var salt [16]byte
	rand.Read(salt[:])
	return administrator{Username: name, Scheme: passwordScheme, Salt: salt[:], Hash: passwordHash(password, salt[:])}
}

func setupDigest(code string) []byte {
	sum := sha256.Sum256([]byte(code))
	return sum[:]
}
func (u administrator) matches(name, password string) bool {
	ok := subtle.ConstantTimeCompare(passwordHash(password, u.Salt), u.Hash)
	return ok == 1 && name == u.Username
}

// The state directory lock excludes other instances. Store the record and
// the first-run marker in one transaction with the schema bump. A key-only
// binary must refuse to open claimed state.
func (s *State) createAdministrator(u administrator, profile *serverProfile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.attached() || !u.valid() {
		return errors.New("cannot initialise account")
	}
	payload, e := json.Marshal(u)
	if e != nil {
		return e
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT INTO settings(k,payload) VALUES('administrator',?)", string(payload)); e != nil {
		return e
	}
	if profile != nil {
		if e = put(tx, serverProfileKey, profile); e != nil {
			return e
		}
	}
	if _, e = tx.Exec("PRAGMA user_version=2"); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *State) readAdministrator() (*administrator, error) {
	var ver int
	if e := s.db.QueryRow("PRAGMA user_version").Scan(&ver); e != nil {
		return nil, e
	}
	var u administrator
	var payload string
	e := s.db.QueryRow("SELECT payload FROM settings WHERE k='administrator'").Scan(&payload)
	if ver == 1 && errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil || ver != 2 || json.Unmarshal([]byte(payload), &u) != nil || !u.valid() {
		return nil, errors.New("invalid administrator state, restore a matching private backup")
	}
	return &u, nil
}

// SetupCode is for the local administrator's terminal only. Do not start a
// second instance, create files, migrate state or expose this through HTTP.
func SetupCode(dir string) (string, error) {
	abs, e := filepath.Abs(dir)
	if e != nil {
		return "", e
	}
	// Even a read-only connection can meet the first sampler's commit.
	// Configure the busy timeout on every connection before the first read.
	uri := url.URL{Scheme: "file", Path: filepath.Join(abs, "diskbeacon.db"), RawQuery: "mode=ro&_pragma=busy_timeout%282000%29"}
	db, e := sql.Open("sqlite", uri.String())
	if e != nil {
		return "", e
	}
	defer db.Close()
	u, e := (&State{db: db}).readAdministrator()
	if e != nil {
		return "", e
	}
	if u != nil {
		return "", errors.New("administrator already configured")
	}
	return adminKey(abs, filepath.Join(abs, "admin.key"))
}

// ResetPassword is only called by the offline maintenance command. Access to
// the private state directory is the recovery authority. Never reopen setup.
func ResetPassword(dir, password string) (string, error) {
	if !validPassword(password) {
		return "", errors.New("choose a password of 12 to 128 characters")
	}
	abs, e := filepath.Abs(dir)
	if e != nil {
		return "", e
	}
	for _, name := range []string{"diskbeacon.db", "instance.lock"} {
		st, err := os.Lstat(filepath.Join(abs, name))
		if err != nil || !st.Mode().IsRegular() {
			return "", errors.New("provide an existing DiskBeacon data directory")
		}
	}
	state, e := openState(abs)
	if e != nil {
		return "", e
	}
	defer state.Close()
	user, e := state.readAdministrator()
	if e != nil {
		return "", e
	}
	if user == nil {
		return "", errors.New("complete initial setup first")
	}
	if len(user.SetupDigest) == 0 {
		// Older installations may still have the generated code. Do not
		// create a replacement or require a retired external key to exist.
		path := filepath.Join(abs, "admin.key")
		if code, err := adminKey(abs, path); err == nil {
			user.SetupDigest = setupDigest(code)
		} else if !os.IsNotExist(err) {
			return "", errors.New("cannot verify original setup file, check private state")
		}
	}
	if subtle.ConstantTimeCompare(user.SetupDigest, setupDigest(password)) == 1 {
		return "", errors.New("choose a password different from the one-time setup code")
	}
	next := newAdministrator(user.Username, password)
	next.SetupDigest = user.SetupDigest
	if e = state.save("administrator", next); e != nil {
		return "", e
	}
	return user.Username, nil
}
