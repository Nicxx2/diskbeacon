package beacon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestS47PrivateRefresh(t *testing.T) {
	r := fixtureReader(t)
	host, own, _ := r.tables()
	delete(own, "/sources/mnt/Backup")
	var exits atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &mountRefresh{path: filepath.Join(privateDir(t), "refresh.json"), ctx: ctx, started: time.Now(), stop: func() { exits.Add(1) }}
	r.refresh = m
	r.probe = func(hostEntry) (hostResult, error) { panic("discovery touched a drive") }
	key := func() string {
		rows, limited, err := r.catalog()
		if err != nil {
			t.Fatal(err)
		}
		return refreshKey(rows, limited)
	}
	if key() != "" {
		t.Fatal("unshared location requested a restart")
	}
	own["/sources/mnt"] = mountRow{"42", "1", "8:1", "/mnt", "/sources/mnt", "ext4"}
	// Prefer the refreshable path over an inaccessible alias on the same device.
	host["/Archive"] = mountRow{"99", "1", "8:2", "/", "/Archive", "xfs"}
	k := key()
	if !validDigest(k) {
		t.Fatal("missing eligible mount")
	}
	if v, err := r.answer("verify"); err != nil || v.Refreshing || m.pending != "" {
		t.Fatal("selection caused a restart")
	}
	r.scanning.Lock()
	m.confirm(r, k)
	r.scanning.Unlock()
	if exits.Load() != 0 {
		t.Fatal("interrupted a live scan")
	}
	for range 4 {
		out, e := r.answer("list")
		if e != nil || !out.Refreshing || !out.Items[1].Locked {
			t.Fatal("unverified mount advertised as ready")
		}
	}
	own["/sources/mnt/Backup"] = mountRow{"43", "42", "8:2", "/", "/sources/mnt/Backup", "xfs"}
	m.confirm(r, k)
	if exits.Load() != 0 || key() != "" {
		t.Fatal("bind arrived, restart still requested")
	}
	delete(own, "/sources/mnt/Backup")
	host["/unknown"] = mountRow{}
	m.confirm(r, k)
	if exits.Load() != 0 || key() != "" {
		t.Fatal("incomplete inventory")
	}
	delete(host, "/unknown")
	tables := r.tables
	r.tables = func() (mountTable, mountTable, error) { return nil, nil, noInventory }
	m.confirm(r, k)
	r.tables = tables
	if exits.Load() != 0 {
		t.Fatal("outage interpreted as a drive")
	}
	m.confirm(r, k)
	m.confirm(r, k)
	if exits.Load() != 1 || !m.blocked {
		t.Fatal("unbounded restart")
	}
	info, err := os.Stat(m.path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unprotected retry record")
	}
	b, err := os.ReadFile(m.path)
	if err != nil || strings.Contains(string(b), "Backup") || strings.Contains(string(b), "8:2") {
		t.Fatal("names persisted")
	}
	again := &mountRefresh{path: m.path, ctx: ctx}
	if _, ok := again.next(k, time.Now().Unix()+7200); ok {
		t.Fatal("permanent failure loop")
	}
	cancel()
	if m.consider(r, k) {
		t.Fatal("cancelled reader restarted")
	}
}

func TestS48RefreshBudget(t *testing.T) {
	m := &mountRefresh{path: filepath.Join(privateDir(t), "refresh.json")}
	const now int64 = 100000
	for i := range int64(3) {
		h, ok := m.next(randomID(), now+60*i)
		if !ok || !m.record(h) {
			t.Fatal("valid refresh denied")
		}
		if _, ok := m.next(randomID(), now+60*i+59); ok {
			t.Fatal("no debounce")
		}
	}
	for _, at := range []int64{now - 1, now + 180, now + 3599} {
		if _, ok := m.next(randomID(), at); ok {
			t.Fatal("burst or clock regression")
		}
	}
	if h, ok := m.next(randomID(), now+3600); !ok || len(h.Attempts) != 3 {
		t.Fatal("no recovery")
	}
	for _, bad := range []string{"", "{}", "null", strings.Repeat("x", 513)} {
		if os.WriteFile(m.path, []byte(bad), 0600) != nil {
			t.Fatal("fixture")
		}
		if _, ok := m.next(randomID(), now+7200); ok {
			t.Fatal("invalid budget accepted")
		}
	}
	if os.Remove(m.path) != nil || os.Symlink("missing", m.path) != nil {
		t.Fatal("fixture symlink")
	}
	if _, ok := m.next(randomID(), now); ok {
		t.Fatal("symlink accepted")
	}
}

func TestS49FolderPermission(t *testing.T) {
	t.Run("masked-local-mount", func(t *testing.T) {
		r := fixtureReader(t)
		host, own, _ := r.tables()
		const p = "/srv/dev-disk-by-uuid-synthetic"
		host[p] = mountRow{"27", "1", "8:27", "/", p, "ext4"}
		own["/sources"+p] = mountRow{"28", "1", "8:27", "/", "/sources" + p, "ext4"}
		rows, limited, err := r.catalog()
		if err != nil || limited {
			t.Fatal("masked catalog")
		}
		for _, row := range rows {
			if row.path != "/sources"+p {
				continue
			}
			if row.Locked || row.Name != "Storage "+digest(p)[:8] || !canInspect(row.Name, row.Filesystem) {
				t.Fatal("verified masked local drive could not opt into a scan")
			}
			if canInspect(row.Name, "cifs") || canInspect(row.Name, "unknown") {
				t.Fatal("unsupported masked drive")
			}
			for _, name := range []string{"Other storage 12345678", "Storage abcdefg0", "Storage 1234", "Storage 12345678/child"} {
				if canInspect(name, "ext4") {
					t.Fatal("invalid masked drive")
				}
			}
			return
		}
		t.Fatal("missing masked mount")
	})
	r := fixtureReader(t)
	r.insights = true
	sock := runFixtureReader(t, r)
	dir := privateDir(t)
	start := func() *App {
		a, err := New(Config{Server: "Lab"}, dir, "", "dev")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(a.Close)
		if err = a.attachHost(sock); err != nil {
			t.Fatal(err)
		}
		a.sessions.tokens["test"] = time.Now().Add(time.Hour)
		a.Start()
		waitForDrive(t, func() bool { return len(a.dashboard().Management.Rows) == 3 })
		return a
	}
	a := start()
	d := a.dashboard()
	sys, local, locked := d.Management.Rows[0], d.Management.Rows[1], d.Management.Rows[2]
	if sys.CanInspect || !local.CanInspect || locked.CanInspect || canInspect("media/NAS", "nfs4") || canInspect("mnt-copy", "ext4") {
		t.Fatal("wrong capability")
	}
	settingsCall(a, drivesURL, driveBody(d, "monitor-folders", sys.ID, local.ID), 400, t)
	settingsCall(a, drivesURL, driveBody(d, "monitor-folders", locked.ID), 400, t)
	driveAction(t, a, "monitor-folders", local.ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) > 0 })
	d = a.dashboard()
	id := d.Volumes[0].ID
	if !d.Management.Rows[0].Insights || len(d.Scans) > 0 || d.Scanning != "" || len(d.Connections) > 0 || !d.Volumes[0].WarningsOff {
		t.Fatal("implicit activity")
	}
	settingsCall(a, drivesURL, driveBody(d, "folders", local.ID), 400, t)
	settingsCall(a, drivesURL, driveBody(d, "inspect", local.ID), 400, t)
	settingsCall(a, "/api/scan", "{\"ID\":\""+id+"\"}", 404, t)
	a.Close()
	a = start()
	waitForDrive(t, func() bool { return a.dashboard().Volumes[0].Available > 0 })
	d = a.dashboard()
	if !d.Management.Rows[0].Insights || len(d.Scans) > 0 {
		t.Fatal("restart changed consent")
	}
	driveAction(t, a, "capacity", id)
	settingsCall(a, drivesURL, driveBody(d, "inspect", id), 409, t)
	settingsCall(a, drivesURL, driveBody(a.dashboard(), "inspect", id), 400, t)
	driveAction(t, a, "folders", id)
	a.drives.mu.Lock()
	w := a.drives.live[id]
	w.t.mu.Lock()
	w.t.tr.State = "Critical"
	w.t.mu.Unlock()
	a.drives.mu.Unlock()
	settingsCall(a, drivesURL, driveBody(a.dashboard(), "inspect", id), 423, t)
	a.scans.mu.Lock()
	a.scans.results[id] = Scan{ID: id}
	a.scans.complete[id] = Scan{ID: id}
	a.scans.mu.Unlock()
	driveAction(t, a, "stop", id)
	driveAction(t, a, "resume", id)
	if a.dashboard().Management.Rows[0].Insights || len(a.dashboard().Scans) > 0 {
		t.Fatal("revoked names or grant reused")
	}
}

func TestF10FolderBoundary(t *testing.T) {
	root := privateDir(t)
	sub := filepath.Join(root, "Projects")
	if os.Mkdir(sub, 0700) != nil {
		t.Fatal("mkdir")
	}
	if os.WriteFile(filepath.Join(sub, "a"), make([]byte, 131072), 0600) != nil || os.Link(filepath.Join(sub, "a"), filepath.Join(sub, "b")) != nil || os.Symlink("../", filepath.Join(sub, "link")) != nil {
		t.Fatal("fixture")
	}
	fd, err := unix.Open(root, unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	scan := func(ctx context.Context, n int) Scan {
		return walkMetadata(ctx, fd, Scan{Folders: []Folder{}}, n, true, func() bool { return true })
	}
	s := scan(context.Background(), 100)
	if !s.Partial || s.Skipped != 1 || len(s.Files) != 1 || len(s.Folders) != 1 || s.Folders[0].Bytes != s.Files[0].Bytes || !strings.HasPrefix(s.Files[0].Name, "Projects/") {
		t.Fatal("unbounded walk or hardlink counted twice")
	}
	if !scan(context.Background(), 1).Partial {
		t.Fatal("no entry limit")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if scan(ctx, 100).Entries != 0 {
		t.Fatal("cancel ignored")
	}
	b, _ := json.Marshal(s)
	if _, ok := validFolderReply(b); !ok {
		t.Fatal("valid reply refused")
	}
	for _, n := range []string{"", "/data", "a/../b", "../", "x//y", "a/./b", "a\nb", strings.Repeat("a", 513)} {
		s.Files[0].Name = n
		b, _ := json.Marshal(s)
		if _, ok := validFolderReply(b); ok {
			t.Fatal("unsafe name")
		}
	}
	if _, ok := validFolderReply(make([]byte, replyLimit+1)); ok {
		t.Fatal("oversized message")
	}
	var top Scan
	for i := range 300 {
		top.largest(nil, "a", uint64(i+1))
	}
	if len(top.Files) != 10 || top.Files[9].Bytes != 291 {
		t.Fatal("top ten")
	}
}
func TestS50DockerNamespaces(t *testing.T) {
	const ns = "61 1 0:4 net:[4026532136] /var/run/docker/netns/test rw - nsfs nsfs rw\n"
	rows, err := parseTable(strings.NewReader(namespace + ns + mountLine(62, 1, "8:1", "/", "/mnt/Archive", "ext4")))
	if err != nil || len(rows) != 4 || hostCandidate(rows["/var/run/docker/netns/test"]) || !hostCandidate(rows["/mnt/Archive"]) {
		t.Fatal("Docker namespace hid real drives")
	}
	for _, bad := range []string{"net:[]", "net:[-1]", "net:[0]", "net:[01]", "net:[xx]", "net:[1]/file", "net:[1]x", "other:[1]", "../file", "net:[18446744073709551616]"} {
		if _, err := parseTable(strings.NewReader(namespace + strings.Replace(ns, "net:[4026532136]", bad, 1))); err == nil {
			t.Fatal("invalid namespace accepted")
		}
	}
	if _, err := parseTable(strings.NewReader(namespace + strings.Replace(ns, "- nsfs", "- ext4", 1))); err == nil {
		t.Fatal("relative filesystem root allowed")
	}
}

func TestS51PrivateCgroup(t *testing.T) {
	const projected = "32 1 0:29 /../.. /sys/fs/cgroup rw,relatime - cgroup2 none rw\n"
	table, err := parseTable(strings.NewReader(namespace + projected))
	if err != nil || len(table) != 3 || hostCandidate(table["/sys/fs/cgroup"]) {
		t.Fatal("private cgroup namespace hid host storage")
	}
	for _, bad := range []string{strings.Replace(projected, "cgroup2", "ext4", 1), strings.Replace(projected, "/sys/fs/cgroup", "/mnt/test", 1), strings.Replace(projected, "/../..", "/../file", 1), strings.Replace(projected, "/../..", "/foo/../..", 1)} {
		if _, err := parseTable(strings.NewReader(namespace + bad)); err == nil {
			t.Fatal("non-canonical path accepted")
		}
	}
}
