package beacon

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestF18NestedSelection(t *testing.T) {
	id := randomID()
	child := id + "." + randomID()[:32]
	raw, _ := json.Marshal(map[string]any{"IDs": []string{"one"}, "Action": "folder-list", "Parent": id, "Revision": randomID()})
	var in driveEdit
	if !in.valid(raw) {
		t.Error("Opening an eligible subfolder is unsupported")
	}
	if validPicks([]string{id, child}) || !validPicks([]string{child}) || validPicks([]string{id + "." + strings.Repeat("x", 32)}) {
		t.Error("Missing strict, non-overlapping nested selections")
	}
}

func TestF22SelectionLimits(t *testing.T) {
	q := folderRequest{Token: randomID(), Instance: randomID(), Boundary: randomID()}
	st := unix.Statx_t{Ino: 23, Mnt_id: 17, Mask: unix.STATX_CTIME}
	st.Ctime.Sec = 99
	before := folderID(q, "Movies", st)
	st.Ctime.Sec++
	if before == folderID(q, "Movies", st) {
		t.Error("reused inode without birth time")
	}
	st.Mask |= unix.STATX_BTIME
	st.Btime.Sec = 42
	before = folderID(q, "Movies", st)
	st.Ctime.Sec++
	if before != folderID(q, "Movies", st) {
		t.Error("ordinary directory writes invalidated birth evidence")
	}
	denied := Scan{Partial: true, Folders: []Folder{{Name: "Movies/"}, {Name: "Photos/"}}, Skipped: 2}
	b, _ := json.Marshal(denied)
	if _, ok := validFolderReply(b); !ok {
		t.Error("two denied roots lost their skipped count")
	}
	denied.Skipped++
	b, _ = json.Marshal(denied)
	if _, ok := validFolderReply(b); ok {
		t.Error("impossible skipped count")
	}
	var ids []string
	for range 17 {
		ids = append(ids, randomID()+strings.Repeat("."+randomID()[:32], 4))
	}
	if validPicks(ids) || !validPicks(ids[:16]) {
		t.Error("nested request budget")
	}
	for _, invalid := range []folderRequest{{Pick: []string{}}, {Parent: before}, {List: true, Parent: ids[0]}} {
		var selection folderSelection
		if selection.resolve(t.Context(), -1, invalid, hostEntry{}, unix.Statfs_t{}, nil, false) {
			t.Error("empty, misplaced or too deep selection became a wider request")
		}
	}
}

func TestF19FileComparison(t *testing.T) {
	old := Scan{At: time.Now(), Files: []Folder{{Name: "Studio/clip", Bytes: 1024}}}
	next := Scan{At: old.At.Add(time.Second), Files: []Folder{{Name: "Studio/clip", Bytes: 4096}}}
	compareScan(&next, old)
	for _, bad := range []Scan{{At: old.At, Partial: true, Files: old.Files}, {At: old.At, Files: old.Files, Identity: "other"}, {At: next.At, Files: old.Files}} {
		sample := Scan{At: next.At, Files: []Folder{{Name: "Studio/clip", Bytes: 4096}}}
		compareScan(&sample, bad)
		if sample.Files[0].Previous != nil || !sample.Compared.IsZero() {
			t.Fatal("mismatched file baseline")
		}
	}
	if next.persistent().Files != nil {
		t.Fatal("saved file names")
	}
	if next.Files[0].Previous == nil || *next.Files[0].Previous != 1024 {
		t.Error("Largest file growth is missing")
	}
}

func TestF20FolderNavigation(t *testing.T) {
	dir := privateDir(t)
	for _, p := range []string{"One", "Two", "One/Images", "Two/Images", "Two/Images/Sub", "One/.hidden", "One/private"} {
		if err := os.Mkdir(dir+"/"+p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../Two", dir+"/One/Redirect"); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	var meta unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID, &meta) != nil {
		t.Fatal("metadata")
	}
	q := folderRequest{Token: randomID(), Instance: randomID(), Boundary: randomID()}
	mount := fmt.Sprint(meta.Mnt_id)
	roots, _, err := folderOptions(t.Context(), fd, q, mount)
	if err != nil || len(roots) != 2 {
		t.Fatal("roots")
	}
	sub := func(i int) string {
		q.Parent = roots[i].ID
		subfd, err := unix.Openat(fd, roots[i].path, unix.O_PATH|unix.O_DIRECTORY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer unix.Close(subfd)
		rows, limited, err := folderOptions(t.Context(), subfd, q, mount)
		if err != nil || len(rows) != 1 || rows[0].Name != "Images" || limited {
			t.Fatal("private entries")
		}
		if !strings.HasPrefix(rows[0].ID, q.Parent+".") || strings.Contains(rows[0].ID, "Images") {
			t.Fatal("wrong parent")
		}
		return rows[0].ID
	}
	first, second := sub(0), sub(1)
	if !validPicks([]string{first, second}) || validPicks([]string{first, roots[0].ID}) || validPicks([]string{first, first}) {
		t.Fatal("overlap")
	}
	id := first
	for range 3 {
		id += "." + randomID()[:32]
	}
	if !validSelector(id) || validParent(id) || validSelector(id+"."+randomID()[:32]) {
		t.Fatal("picker depth")
	}
	if os.Rename(dir+"/One/Images", dir+"/Old") != nil || os.Mkdir(dir+"/One/Images", 0700) != nil || sub(0) == first {
		t.Fatal("replacement")
	}
	if os.Rename(dir+"/One/Images", dir+"/One/New") != nil || os.Symlink("../Old", dir+"/One/Images") != nil {
		t.Fatal("link fixture")
	}
	var st unix.Statx_t
	if unix.Statx(fd, "One/Images", unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BASIC_STATS, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFLNK {
		t.Fatal("link missing")
	}
	child, err := unix.Openat(fd, "One", unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(child)
	choices, _, err := folderOptions(t.Context(), child, q, mount)
	if err != nil || slices.ContainsFunc(choices, func(c candidate) bool { return c.ID == first || c.Name == "Images" }) {
		t.Fatal("link selectable")
	}
}

func TestF21ScanProgress(t *testing.T) {
	data, _ := json.Marshal(Scan{Entries: 512, Folders: []Folder{}, At: time.Now()})
	frame := func(n uint32) []byte { return binary.BigEndian.AppendUint32([]byte{'+'}, n) }
	seen := 0
	ctx := withProgress(t.Context(), func(count int) bool { seen = count; return true })
	if s, ok := readScanStream(ctx, bytes.NewReader(append(frame(256), data...))); !ok || s.Entries != 512 || seen != 256 {
		t.Fatal("progress lost")
	}
	for _, header := range [][]byte{frame(0), frame(1), frame(768), frame(2_000_128), append(frame(256), frame(256)...), append(frame(512), frame(256)...), {'+', 1}} {
		if _, ok := readScanStream(t.Context(), bytes.NewReader(append(header, data...))); ok {
			t.Fatal("invalid progress")
		}
	}
	b := bytes.Repeat([]byte{0}, 1024)
	if _, ok := readScanStream(t.Context(), bytes.NewReader(b)); ok {
		t.Fatal("malformed reply")
	}
}

func startScanFixture(t *testing.T, socket, dir string) *App {
	t.Helper()
	a, err := New(Config{Server: "Lab"}, dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if a.attachHost(socket) != nil {
		a.Close()
		t.Fatal("attach")
	}
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	a.Start()
	waitForDrive(t, func() bool { return len(a.dashboard().Management.Rows) == 1 })
	return a
}

func TestS75ScanPreferences(t *testing.T) {
	r := systemReader(t, 11, true, "")
	dir := privateDir(t)
	socket := runFixtureReader(t, r)
	a := startScanFixture(t, socket, dir)
	defer func() {
		if a != nil {
			a.Close()
		}
	}()
	driveAction(t, a, "monitor-folders", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	row := a.dashboard().Management.Rows[0]
	m := a.drives
	picked := randomID() + "." + randomID()[:32]
	m.mu.Lock()
	ok := m.rememberPick(row, []string{picked})
	m.mu.Unlock()
	if !ok {
		t.Fatal("save")
	}
	a.Close()
	a = nil
	a = startScanFixture(t, socket, dir)
	// Saved choices can appear before the first capacity check releases the drive.
	// Wait for that reading before changing the scope and requesting access again.
	waitForDrive(t, func() bool {
		d := a.dashboard()
		return d.Management.Rows[0].Selected == 1 && len(d.Volumes) == 1 && d.Volumes[0].ID == row.ID && d.Volumes[0].Total != 0
	})
	d := a.dashboard()
	wire, _ := json.Marshal(d)
	if bytes.Contains(wire, []byte(picked)) || len(d.Scans) != 0 || d.Scanning != "" {
		t.Fatal("private choices or automatic walk")
	}
	a.discovery.mu.Lock()
	a.discovery.view.scopes = map[string]string{row.item.ref: randomID()}
	a.discovery.mu.Unlock()
	blocked := a.dashboard()
	if x := blocked.Management.Rows[0]; x.Insights || x.Selected != 0 {
		t.Fatal("changed boundary retained access")
	}
	settingsCall(a, drivesURL, driveBody(blocked, "inspect-saved", row.ID), 400, t)
	driveAction(t, a, "capacity", row.ID)
	refreshInventory(t, a)
	driveAction(t, a, "folders", row.ID)
	after := a.dashboard()
	if x := after.Management.Rows[0]; !x.Insights || x.Selected != 0 {
		t.Fatal("revoked selection returned")
	}
	settingsCall(a, drivesURL, driveBody(after, "inspect-saved", row.ID), 409, t)
}

// The real reader requires a read-only mount. Simulate only its successful
// metadata reply so the application, socket and SQLite write all run here.
func scanFixtureSocket(t *testing.T, beforeReply func()) string {
	t.Helper()
	r := systemReader(t, 11, true, "")
	path := fixtureSocket(t)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		ln.Close()
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { ln.Close(); <-done })
	serve := func(c net.Conn) {
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		var first [1]byte
		if _, err := io.ReadFull(c, first[:]); err != nil {
			return
		}
		if first[0] != '@' {
			rest, err := io.ReadAll(io.LimitReader(c, 64))
			if err != nil {
				return
			}
			id := string(first[:]) + string(rest)
			if id == "ping" {
				io.WriteString(c, "ready")
				return
			}
			if out, e := r.answer(id); e == nil {
				json.NewEncoder(c).Encode(out)
			}
			return
		}
		var size uint16
		if binary.Read(c, binary.BigEndian, &size) != nil || size > 4096 {
			return
		}
		b := make([]byte, size)
		var q folderRequest
		if _, err := io.ReadFull(c, b); err != nil || !parseFolderRequest(b, &q) {
			return
		}
		if beforeReply != nil {
			beforeReply()
		}
		if q.Review {
			c.Write([]byte(`{"Paths":["/Archive/Photos"],"Standard":true}`))
			return
		}
		result := Scan{Entries: 1, Folders: []Folder{{Name: "Sample/", Bytes: 4096}}}
		if q.List {
			result = Scan{Options: []folderOption{{Name: "Sample", ID: randomID()}}}
		}
		reply, _ := json.Marshal(result)
		c.Write(reply)
	}
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			serve(c)
		}
	}()
	return path
}

func TestS78ShareReview(t *testing.T) {
	dir, socket := privateDir(t), scanFixtureSocket(t, nil)
	a := startScanFixture(t, socket, dir)
	defer func() {
		if a != nil {
			a.Close()
		}
	}()
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	id := a.dashboard().Management.Rows[0].ID
	body := func() string { return driveBody(a.dashboard(), "share-list", id) }
	settingsCall(a, drivesURL, body(), 400, t)
	driveAction(t, a, "folders", id)
	before := a.dashboard()
	settingsCall(a, drivesURL, body(), 401, t, func(r *http.Request) { r.Header.Del("Cookie") })
	settingsCall(a, drivesURL, strings.TrimSuffix(body(), "}")+`,"Paths":["/Other"]}`, 400, t)
	settingsCall(a, drivesURL, strings.TrimSuffix(body(), "}")+`,"Parent":"`+randomID()+`"}`, 400, t)
	raw := settingsCall(a, drivesURL, body(), 200, t)
	if !strings.Contains(raw, `"/Archive/Photos"`) || strings.Contains(raw, "Sample") || !strings.Contains(raw, `"Standard":false`) {
		t.Fatal("missing explicit share review")
	}
	after := a.dashboard()
	b, _ := json.Marshal(after)
	if after.Management.Revision != before.Management.Revision || after.Scanning != "" || len(after.Scans) != 0 || bytes.Contains(b, []byte("/Archive/Photos")) {
		t.Fatal("review changed settings, exposed a share or started a scan")
	}
	a.Close()
	a = nil
	a = startScanFixture(t, socket, dir)
	waitForDrive(t, func() bool {
		d := a.dashboard()
		return len(d.Volumes) == 1 && d.Volumes[0].Total != 0 && d.Management.Rows[0].Insights
	})
	if settingsCall(a, drivesURL, body(), 200, t) != raw {
		t.Fatal("fresh review after restart")
	}
	a.quickSetup = true
	if got := settingsCall(a, drivesURL, body(), 200, t); got != strings.Replace(raw, `"Standard":false`, `"Standard":true`, 1) {
		t.Fatal("standard pairing and verified reader required for a full preview")
	}
	driveAction(t, a, "capacity", id)
	settingsCall(a, drivesURL, driveBody(before, "share-list", id), 409, t)
	settingsCall(a, drivesURL, body(), 400, t)
}

func TestF24ScanChoiceWriteFailure(t *testing.T) {
	for _, mode := range []string{"select", "clear"} {
		t.Run(mode, func(t *testing.T) {
			socket, dir := scanFixtureSocket(t, nil), privateDir(t)
			a := startScanFixture(t, socket, dir)
			defer func() {
				if a != nil {
					a.Close()
				}
			}()
			driveAction(t, a, "monitor-folders", a.dashboard().Management.Rows[0].ID)
			waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
			id := a.dashboard().Management.Rows[0].ID
			pick := randomID() + "." + randomID()[:32]
			scan := func(selected bool, status int) {
				d := a.dashboard()
				body := driveBody(d, "inspect", id)
				if selected {
					b, _ := json.Marshal(map[string]any{"Revision": d.Management.Revision, "Action": "inspect-picked", "IDs": []string{id}, "Pick": []string{pick}})
					body = string(b)
				}
				settingsCall(a, drivesURL, body, status, t)
				waitForDrive(t, func() bool { return a.dashboard().Scanning == "" })
			}
			clear := mode == "clear"
			scan(clear, 200)
			d := a.dashboard()
			previous := d.Management.Rows[0].picked
			if got := d.Scans[id]; got.Partial || got.ID != id || got.At.IsZero() || got.Entries != 1 || clear && previous != pick || !clear && previous != "" {
				t.Fatal("initial scan or choice missing")
			}
			// Expire only the first cooldown, then reject the next settings write.
			expireScanCooldown(a, id)
			if _, err := a.state.db.Exec("CREATE TRIGGER blocked BEFORE INSERT ON settings WHEN NEW.k='" + a.drives.key + "' BEGIN SELECT RAISE(ABORT,'disk offline'); END"); err != nil {
				t.Fatal(err)
			}
			before := time.Now().UTC()
			scan(!clear, 200)
			failed := a.dashboard()
			got := failed.Scans[id]
			if !failed.Degraded || !got.Partial || !strings.Contains(got.Message, "save") || len(got.Folders) != 0 || failed.Management.Rows[0].picked != previous {
				t.Fatal("failed save exposed results or changed the selection")
			}
			if got.At.Before(before) || got.At.After(time.Now()) || got.ID != id {
				t.Error("missing scan time or drive ID")
			}
			a.scans.mu.Lock()
			baseline := a.scans.complete[id]
			a.scans.mu.Unlock()
			if baseline.Partial || !baseline.At.Equal(d.Scans[id].At) {
				t.Error("failed save replaced the comparison baseline")
			}
			scan(!clear, 429)
			expireScanCooldown(a, id)
			scan(!clear, 503)
			settingsCall(a, drivesURL, driveBody(a.dashboard(), "folder-list", id), 503, t)
			driveAction(t, a, "cancel", id)
			if _, err := a.state.db.Exec("DROP TRIGGER blocked"); err != nil {
				t.Fatal(err)
			}
			a.Close()
			a = nil
			a = startScanFixture(t, socket, dir)
			waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
			restored := a.dashboard()
			row := restored.Management.Rows[0]
			if row.ID != id || row.picked != previous || !row.Insights || restored.Scanning != "" || len(restored.Scans) != 0 {
				t.Fatal("restart changed the saved selection or scanned without consent")
			}
			scan(!clear, 200)
			recovered := a.dashboard()
			if recovered.Scans[id].Partial || recovered.Scans[id].Entries != 1 || recovered.Management.Rows[0].picked == previous {
				t.Fatal("could not update choice after recovery")
			}
		})
	}
}

func expireScanCooldown(a *App, id string) {
	a.scans.mu.Lock()
	defer a.scans.mu.Unlock()
	last := a.scans.results[id]
	last.At = last.At.Add(-time.Minute)
	a.scans.results[id] = last
}

func TestF25ScanBaselineWriteFailure(t *testing.T) {
	v := volume()
	v.Path = t.TempDir()
	r := scanFixtureReading(t, v)
	dir := privateDir(t)
	cfg := Config{Server: "Lab", Volumes: []Volume{v}}
	a, err := New(cfg, dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if a != nil {
			a.Close()
		}
	}()
	run := func() Scan {
		t.Helper()
		if err := a.scan(a.targets[0]); err != nil {
			t.Fatal(err)
		}
		waitForDrive(t, func() bool { return a.dashboard().Scanning == "" })
		return a.dashboard().Scans[v.ID]
	}
	a.targets[0].record(time.Now(), r, "")
	first := run()
	if first.At.IsZero() || first.Partial {
		t.Fatal("baseline missing")
	}
	expireScanCooldown(a, v.ID)
	if _, err := a.state.db.Exec("CREATE TRIGGER blocked BEFORE INSERT ON settings WHEN NEW.k LIKE 'scan/%' BEGIN SELECT RAISE(ABORT,'disk offline'); END"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(v.Path+"/Sample", 0700); err != nil {
		t.Fatal(err)
	}
	got := run()
	if !a.dashboard().Degraded || !got.Partial || !strings.Contains(got.Message, "save") || got.ID != v.ID || got.At.IsZero() || !got.Compared.IsZero() || len(got.Folders) != 0 {
		t.Error("unsaved scan looks complete or lost its failure context")
	}
	a.scans.mu.Lock()
	baseline := a.scans.complete[v.ID]
	a.scans.mu.Unlock()
	if !baseline.At.Equal(first.At) {
		t.Error("unsaved scan became the comparison baseline")
	}
	expireScanCooldown(a, v.ID)
	if err := a.scan(a.targets[0]); err == nil {
		t.Error("accepted a scan with degraded state")
		waitForDrive(t, func() bool { return a.dashboard().Scanning == "" })
	}
	if _, err := a.state.db.Exec("DROP TRIGGER blocked"); err != nil {
		t.Fatal(err)
	}
	a.Close()
	a, err = New(cfg, dir, "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	a.targets[0].record(time.Now(), r, "")
	if !a.dashboard().Scans[v.ID].At.Equal(first.At) {
		t.Fatal("durable baseline lost")
	}
	expireScanCooldown(a, v.ID)
	if s := run(); s.Partial || !s.Compared.Equal(first.At) || len(s.Folders) != 1 {
		t.Fatal("recovery failed to compare against the original baseline")
	}
}

// Dropping private state access after the request also blocks publication
// when the choice is unchanged and no settings write would be necessary.
func TestF26ScanStateDetachment(t *testing.T) {
	for _, action := range []string{"inspect", "folder-list", "share-list"} {
		t.Run(action, func(t *testing.T) {
			dir := privateDir(t)
			socket := scanFixtureSocket(t, func() {
				if err := os.Chmod(dir, 0750); err != nil {
					t.Error(err)
				}
			})
			a := startScanFixture(t, socket, dir)
			defer a.Close()
			driveAction(t, a, "monitor-folders", a.dashboard().Management.Rows[0].ID)
			waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
			id := a.dashboard().Management.Rows[0].ID
			if action == "folder-list" || action == "share-list" {
				settingsCall(a, drivesURL, driveBody(a.dashboard(), action, id), 503, t)
			} else {
				driveAction(t, a, action, id)
				waitForDrive(t, func() bool { return a.dashboard().Scanning == "" })
				s := a.dashboard().Scans[id]
				if !s.Partial || s.At.IsZero() || len(s.Folders) != 0 {
					t.Error("late report exposed after losing state access")
				}
			}
			if !a.dashboard().Degraded {
				t.Error("lost state access was not detected")
			}
		})
	}
}
