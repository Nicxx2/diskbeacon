package beacon

import (
	"errors"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

// A second, location-independent comparison for explicit reconnection.
// These counters already came from the pinned descriptor. FSID is neither
// a hardware ID nor guaranteed unique. Never use it to pick a drive.
func filesystemSeal(s unix.Statfs_t, st unix.Statx_t) string {
	switch s.Type {
	case unix.EXT4_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC:
	default:
		return ""
	}
	if s.Fsid == (unix.Fsid{}) || st.Mask&(unix.STATX_BTIME|unix.STATX_INO) != unix.STATX_BTIME|unix.STATX_INO ||
		st.Ino == 0 || st.Btime.Sec <= 0 || st.Btime.Nsec >= 1e9 {
		return ""
	}
	return digest("root-v1", s.Type, s.Fsid, st.Ino, st.Btime)
}

func portable(kind string) bool { return kind == "ext4" || kind == "xfs" || kind == "btrfs" }

// Compare the binding separately from the optional device evidence.
// Older monitors may have no filesystem seal or recorded origin.
func (old driveChoice) sameBinding(fresh driveChoice) bool {
	return old.Hint == fresh.Hint && old.Instance == fresh.Instance && old.Proof == fresh.Proof &&
		old.Relative == fresh.Relative && old.Filesystem == fresh.Filesystem && (old.Seal == "" || old.Seal == fresh.Seal)
}

// A hint binds the reader token to this boot. Across reboots or mount
// changes the origin can legitimately differ. Within the same hint a
// previously recorded origin must agree, even if the instance was reused.
func (old driveChoice) originMismatch(fresh driveChoice) bool {
	return old.Hint == fresh.Hint && old.Origin != "" && old.Origin != fresh.Origin
}

// A confirmation may rebind a selected web monitor only. No path search,
// client mapping, hardware lookup or automatic transfer on a partial match.
func (m *driveManager) canResume(old, fresh driveChoice) bool {
	if old.Filesystem != fresh.Filesystem || old.originMismatch(fresh) || old.Seal != "" && old.Seal != fresh.Seal {
		return false
	}
	exact := old.Proof == fresh.Proof && old.Relative == fresh.Relative
	if exact && old.Instance == fresh.Instance && old.Hint == fresh.Hint {
		return true
	}
	if old.Seal != "" && slices.ContainsFunc(m.book.Choices, func(c driveChoice) bool {
		return c.ID != old.ID && c.Mode != "archived" && c.Seal == old.Seal
	}) {
		return false
	}
	if exact {
		return true
	}
	return old.Seal != "" && portable(old.Filesystem) && old.Relative != "System drive" && fresh.Relative != "System drive"
}

// Commit the updated mount binding and location together, even if power is
// lost before the first sample. Never rebind operator-configured targets.
func (s *State) saveReconnect(key string, next driveBook, c driveChoice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.attached() {
		return errors.New("state offline")
	}
	binding := mountBinding{digest(""), c.Proof}
	tx, err := s.db.Begin()
	if err == nil {
		defer tx.Rollback()
		if err = put(tx, key, next); err == nil {
			err = put(tx, "mount/"+c.ID, binding)
		}
		if err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		s.degraded = true
		return err
	}
	s.mounts[c.ID] = binding
	return nil
}

// Published maps are immutable and bounded by the current inventory. A
// disappearance, failure or expired inventory ends continuity, even if
// all mount identifiers look identical when the location comes back.
func (d *discovery) track(items []location, now time.Time) {
	spans := make(map[location]uint64, len(items))
	d.sequence++
	for _, item := range items {
		since := d.view.spans[item]
		if since == 0 || outsideWindow(d.view.Checked, now, discoveryInterval+time.Minute) {
			since = d.sequence
		}
		spans[item] = since
	}
	d.view.spans = spans
}

func (m *driveManager) current(w *driveWatch, v View) bool {
	d := m.app.discovery.snapshot(time.Now)
	return !d.Unavailable && slices.ContainsFunc(d.Items, func(x location) bool {
		return x.Name == w.t.v.Name && m.hint(x) == w.hint && v.span == d.spans[x]
	})
}
