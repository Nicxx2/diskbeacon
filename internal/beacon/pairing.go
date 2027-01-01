package beacon

import (
	"crypto/subtle"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const (
	pairLifetime      = 15 * time.Minute
	pairFile          = "setup.txt"
	PortainerSetupDir = "/pairing/private"
)

var errPair = errors.New("check the private setup volume and restart the web container")

// A separate volume exposes exactly one short-lived proof to the operator.
// The state directory, database and connection keys never go into this volume.
// Only the process that created the proof can accept it.
type pairing struct {
	dir     *os.File
	started time.Time
	timer   *time.Timer
}

// NewPairedHost is an explicit fresh-install profile. Leave an existing
// account alone even when its original setup volume is no longer available.
func NewPairedHost(dir, version, share string) (*App, error) {
	if !filepath.IsAbs(share) || filepath.Clean(share) != share || !filepath.IsAbs(dir) || below(share, dir) || below(dir, share) {
		return nil, errPair
	}
	a, err := newApp(Config{Server: "Home NAS"}, dir, "", version, true)
	if err != nil {
		return nil, err
	}
	if a.sessions.admin == nil {
		if _, e := os.Lstat(filepath.Join(dir, "admin.key")); !os.IsNotExist(e) {
			a.Close()
			return nil, errors.New("finish setup with the original stack before changing setup methods")
		}
	}
	if err = a.attachHost(appSocket); err == nil && a.sessions.admin == nil {
		err = a.beginPair(share)
	}
	if err != nil {
		a.Close()
		return nil, err
	}
	// This describes the setup method even after the one-time pairing ends.
	// Docker's published port, volume names and overrides still need confirmation.
	a.quickSetup = dir == "/data/state" && share == PortainerSetupDir && os.Getenv("DISKBEACON_CONTAINER") == "1"
	return a, nil
}

func openPairDir(path string) (*os.File, error) {
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{Flags: unix.O_DIRECTORY | unix.O_RDONLY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return nil, errPair
	}
	dir := os.NewFile(uintptr(fd), path)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != uint32(os.Geteuid()) || st.Mode&07777 != 0700 {
		dir.Close()
		return nil, errPair
	}
	return dir, nil
}

func pairCode(path string) (string, error) {
	dir, err := openPairDir(path)
	if err != nil {
		return "", errPair
	}
	defer dir.Close()
	return readPair(dir)
}

func readPair(dir *os.File) (string, error) {
	fd, err := unix.Openat(int(dir.Fd()), pairFile, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NOCTTY, 0)
	if err != nil {
		return "", errPair
	}
	f := os.NewFile(uintptr(fd), pairFile)
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode != unix.S_IFREG|0600 || st.Nlink != 1 || st.Size != 65 || st.Uid != uint32(os.Geteuid()) {
		return "", errPair
	}
	var b [65]byte
	if _, err = f.ReadAt(b[:], 0); err != nil || b[64] != '\n' || !validDigest(string(b[:64])) {
		return "", errPair
	}
	return string(b[:64]), nil
}

// PortainerCode is only for the operator's interactive custom console.
// Never return the code from a web endpoint, startup, health check or log.
func PortainerCode() (string, error) {
	if _, err := unix.IoctlGetTermios(int(os.Stdout.Fd()), unix.TCGETS); err != nil || os.Getpid() == 1 {
		return "", errors.New("use a private interactive console")
	}
	return pairCode(PortainerSetupDir)
}

func (a *App) beginPair(share string) error {
	dir, err := openPairDir(share)
	if err != nil {
		return errPair
	}
	ok := false
	defer func() {
		if !ok {
			dir.Close()
		}
	}()
	fd := int(dir.Fd())
	if unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB) != nil {
		return errPair
	}
	// Refuse to repurpose a populated directory. Replace only a previous
	// private setup file on restart, never follow a link or truncate a target.
	names, err := dir.Readdirnames(3)
	if len(names) > 2 || (err != nil && err != io.EOF) {
		return errPair
	}
	// Validate the whole share before rotating anything. Directory order is
	// unspecified, so a valid-looking setup.txt might precede an unrelated file.
	rotate := false
	for _, name := range names {
		switch name {
		case ".keep":
			var st unix.Stat_t
			if unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW) != nil ||
				st.Mode&unix.S_IFMT != unix.S_IFREG || st.Size != 0 ||
				st.Nlink != 1 || st.Uid != uint32(os.Geteuid()) {
				return errPair
			}
		case pairFile:
			rotate = true
		default:
			return errPair
		}
	}
	if rotate {
		if _, err = readPair(dir); err != nil {
			return errPair
		}
		if unix.Unlinkat(fd, pairFile, 0) != nil {
			return errPair
		}
	}
	n, err := unix.Openat(fd, pairFile, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return errPair
	}
	f := os.NewFile(uintptr(n), pairFile)
	key := randomID()
	_, err = f.WriteString(key + "\n")
	if err == nil {
		err = f.Sync()
	}
	if f.Close() != nil || err != nil || dir.Sync() != nil {
		unix.Unlinkat(fd, pairFile, 0)
		return errPair
	}
	a.key = key
	a.pair = &pairing{dir: dir, started: a.now()}
	a.pair.timer = time.AfterFunc(pairLifetime, func() { a.sessions.Lock(); defer a.sessions.Unlock(); a.retirePair() })
	ok = true
	return nil
}

// Under sessions.Lock. Check both wall time and elapsed time. Expiry cannot
// be undone by setting the clock back or by restoring an old setup file.
func (a *App) pairReady(now time.Time) bool {
	p := a.pair
	if p == nil || p.dir == nil {
		return false
	}
	wall := now.Round(0).Sub(p.started.Round(0))
	if wall < 0 || wall >= pairLifetime || now.Sub(p.started) >= pairLifetime {
		a.retirePair()
		return false
	}
	return true
}

// Consume before creating the account. A write failure needs a new proof.
// Close the descriptor even on cleanup failure so a stale file is inert.
func (a *App) retirePair() bool {
	p := a.pair
	if p == nil || p.dir == nil {
		return false
	}
	p.timer.Stop()
	dir := p.dir
	p.dir = nil
	key := a.key
	a.key = ""
	defer dir.Close()
	live, err := openPairDir(dir.Name())
	if err != nil {
		return false
	}
	defer live.Close()
	first, e1 := dir.Stat()
	second, e2 := live.Stat()
	if e1 != nil || e2 != nil || !os.SameFile(first, second) {
		return false
	}
	current, err := readPair(dir)
	if err != nil || subtle.ConstantTimeCompare([]byte(current), []byte(key)) != 1 {
		return false
	}
	return unix.Unlinkat(int(dir.Fd()), pairFile, 0) == nil && dir.Sync() == nil
}

// Keep a private Portainer exec session visible briefly. Do not read a line
// into memory, refresh the proof or keep a retired pairing alive.
func WaitPairConsole(code string) {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		if waitConsole(os.Stdin, time.Second) {
			return
		}
		current, err := pairCode(PortainerSetupDir)
		if err != nil || current != code {
			return
		}
	}
}

func waitConsole(input *os.File, timeout time.Duration) bool {
	fds := []unix.PollFd{{Fd: int32(input.Fd()), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, int(timeout.Milliseconds()))
	return n > 0 || (err != nil && err != unix.EINTR)
}
