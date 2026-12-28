package beacon

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

func localBlock(kind string) bool { return kind == "ext4" || kind == "xfs" }

func bootKey() string {
	if b, err := readLocal("/proc/sys/kernel/random/boot_id", 64, false); err == nil && len(b) == 37 {
		return digest(b)
	}
	return ""
}

func boundOrigin(boot, origin string) string {
	if boot == "" || !validDigest(origin) {
		return ""
	}
	return digest("boot-origin-v1", boot, origin)
}

// Read only kernel-maintained generation counters. Never open a block
// device or enumerate hardware. A partition inherits its parent disk's
// generation. Other layouts and older kernels retain manual confirmation.
func diskSequence(major, minor uint32) uint64 {
	fd, err := unix.Open("/sys", unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0
	}
	defer unix.Close(fd)
	var fs unix.Statfs_t
	if unix.Fstatfs(fd, &fs) != nil || fs.Type != unix.SYSFS_MAGIC {
		return 0
	}
	base := fmt.Sprintf("dev/block/%d:%d/", major, minor)
	return blockGeneration(func(attr string) uint64 {
		f, err := unix.Openat2(fd, base+attr, &unix.OpenHow{
			Flags:   unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NONBLOCK,
			Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_XDEV,
		})
		if err != nil {
			return 0
		}
		defer unix.Close(f)
		var b [32]byte
		n, err := unix.Read(f, b[:])
		if err != nil || n < 2 || n == len(b) || b[n-1] != '\n' {
			return 0
		}
		return generationNumber(string(b[:n-1]))
	})
}

func generationNumber(s string) uint64 {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || strconv.FormatUint(n, 10) != s {
		return 0
	}
	return n
}

func blockGeneration(read func(string) uint64) uint64 {
	if n := read("diskseq"); n != 0 {
		return n
	}
	if read("partition") != 0 {
		return read("../diskseq")
	}
	return 0
}

// This evidence is private and additional to the per-bind token, proof
// and instance. It cannot authorize scans, moves or client commands.
func hostOrigin(e hostEntry, fs unix.Statfs_t, st unix.Statx_t, sequence func(uint32, uint32) uint64) string {
	if !validDigest(e.hostMount) || e.Locked || st.Dev_major == 0 ||
		!(e.Filesystem == "ext4" && fs.Type == unix.EXT4_SUPER_MAGIC || e.Filesystem == "xfs" && fs.Type == unix.XFS_SUPER_MAGIC) {
		return ""
	}
	seal := filesystemSeal(fs, st)
	if seal == "" {
		return ""
	}
	seq := sequence(st.Dev_major, st.Dev_minor)
	if seq == 0 {
		return ""
	}
	return digest("host-origin-v1", e.hostMount, seal, seq)
}

// One worker per monitored path. Verify the fresh inventory on both
// sides of a pinned read outside the manager lock. Never follow a move,
// borrow another drive's evidence or retry a mismatch on every poll.
func (m *driveManager) restoreBind(parent context.Context, old driveChoice, w *driveWatch, attempted *uint64) bool {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	d := m.app.discovery.snapshot(time.Now)
	if !d.Host || d.Unavailable || d.Refreshing || !d.source.live(m.reader) || old.Origin == "" {
		return false
	}
	m.mu.Lock()
	menu, _ := m.menu(d)
	m.mu.Unlock()
	i := slices.IndexFunc(menu.Rows, func(r driveRow) bool { return r.ID == old.ID })
	if i < 0 {
		return false
	}
	row := menu.Rows[i]
	span := d.spans[row.item]
	if row.Mode != "review" || !row.Available || row.item.Filesystem != old.Filesystem || row.Relative != old.Relative || span == 0 || span == *attempted {
		return false
	}
	verified, code := m.verify(ctx, []driveRow{row}, false)
	if code != 200 {
		return false
	}
	*attempted = span
	fresh := verified[0]
	if fresh.Origin != old.Origin || fresh.Proof != old.Proof || fresh.Seal != old.Seal ||
		fresh.Instance == old.Instance && fresh.Hint == old.Hint {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.app.discovery.snapshot(time.Now)
	if ctx.Err() != nil || outsideWindow(start, time.Now(), 3*time.Second) || m.live[old.ID] != w ||
		now.Unavailable || now.Refreshing || now.spans[row.item] != span || now.source != d.source || !now.source.live(m.reader) ||
		slices.ContainsFunc(m.book.Choices, func(c driveChoice) bool {
			return c.ID != old.ID && c.Mode != "archived" && (c.Origin == old.Origin || old.Seal != "" && c.Seal == old.Seal)
		}) {
		return false
	}
	menu, _ = m.menu(now)
	edit := driveEdit{Action: "resume", Revision: menu.Revision, IDs: []string{old.ID}}
	return m.commitLocked(ctx, edit, []driveRow{row}, verified) == 200
}
