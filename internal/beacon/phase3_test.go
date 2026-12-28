package beacon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestS73ScanBoundaries(t *testing.T) {
	r := systemReader(t, 11, true, duplicateMount("/run/other"))
	host, own, _ := r.tables()
	list := func() hostResult {
		h, err := r.answer("verify")
		if err != nil || !h.Limited || !h.validScopes() {
			t.Fatal("broken inventory")
		}
		return h
	}
	h := list()
	token := h.Items[0].Token
	q := folderRequest{Token: token, System: h.System, Boundary: h.Scopes[token]}
	if q.System == "" || !r.matchesScan(q) {
		t.Fatal("safe limited scope blocked")
	}
	check := func(expected string) {
		h := list()
		if h.System != "" || h.SystemIssue != expected || r.matchesScan(q) || len(h.Scopes) != 0 {
			t.Fatal("stale scope accepted", expected)
		}
	}
	r.system = false
	check("off")
	r.system = true
	r.insights = false
	check("")
	r.insights = true
	host["/srv"] = mountRow{}
	check("conflict")
	delete(host, "/srv")
	host["/srv/inside"] = mountRow{"31", "1", "8:9", "/", "/srv/inside", "ext4"}
	check("conflict")
	own["/sources/srv/inside"] = mountRow{"32", "12", "8:9", "/", "/sources/srv/inside", "ext4"}
	fresh := list()
	if fresh.System != q.System || fresh.Scopes[token] == "" || r.matchesScan(q) {
		t.Fatal("changed exclusion not bound")
	}
	host["/srv/inside"] = mountRow{"31", "9", "8:9", "/", "/srv/inside", "ext4"}
	check("conflict")
	delete(host, "/srv/inside")
	check("conflict")
	delete(own, "/sources/srv/inside")
	if !r.matchesScan(q) {
		t.Fatal("clean boundary did not return")
	}
	for i := 0; i < 64; i++ {
		p := fmt.Sprintf("/data%d", i)
		host[p] = mountRow{fmt.Sprint(i + 100), "1", fmt.Sprintf("8:%d", i+100), "/", p, "ext4"}
	}
	h = list()
	if !h.Truncated || h.System != "" || r.matchesScan(q) || len(h.Scopes) > 0 || len(h.Items) != 64 {
		t.Fatal("truncated inventory authorised a scan")
	}
	// Readers cannot grant a scope to another token or a locked location.
	h.Truncated = false
	h.Scopes = map[string]string{randomID(): q.Boundary}
	reject := func() {
		wire, _ := json.Marshal(h)
		if _, err := validatedHostReply("list", wire); err == nil {
			t.Fatal("unbound proof")
		}
	}
	reject()
	h.Scopes = map[string]string{token: q.Boundary}
	reject()
	h.System = q.System
	h.Items[0].Locked = true
	reject()
	h.Items[0].Locked = false
	h.Scopes[token] = "short"
	reject()
	h.Scopes[token] = q.Boundary
	h.SystemIssue = "private"
	reject()
}

func TestS74LocalScanProof(t *testing.T) {
	r := fixtureReader(t)
	r.insights = true
	host, own, _ := r.tables()
	own["/sources/mnt"] = mountRow{"14", "1", "8:1", "/mnt", "/sources/mnt", "ext4"}
	path := "/sources/mnt/Backup"
	child := own[path]
	child.parent = "14"
	own[path] = child
	host["/run/unrelated"] = mountRow{}
	key := func() string {
		h, err := r.answer("list")
		if err != nil || !h.Limited || !h.validScopes() {
			t.Fatal("invalid reply")
		}
		for _, e := range h.Items {
			if e.Name == "mnt/Backup" {
				return h.Scopes[e.Token]
			}
		}
		return ""
	}
	if key() == "" {
		t.Fatal("independent local drive")
	}
	host["/mnt"] = mountRow{}
	if key() != "" {
		t.Fatal("stacked parent")
	}
	delete(host, "/mnt")
	host["/mnt/Backup/child"] = mountRow{}
	if key() != "" {
		t.Fatal("stacked child")
	}
	delete(host, "/mnt/Backup/child")
	own[path+"/child"] = mountRow{}
	if key() != "" {
		t.Fatal("private extra child")
	}
	delete(own, path+"/child")
	parent := own["/sources/mnt"]
	parent.root = "/other"
	own["/sources/mnt"] = parent
	if key() != "" {
		t.Fatal("wrong parent alias")
	}
}

func TestF16ScanGrant(t *testing.T) {
	r := systemReader(t, 11, true, duplicateMount("/run/other"))
	a, err := New(Config{Server: "Lab"}, privateDir(t), "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.attachHost(runFixtureReader(t, r)) != nil {
		t.Fatal("attach")
	}
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	a.Start()
	waitForDrive(t, func() bool { return len(a.dashboard().Management.Rows) == 1 })
	driveAction(t, a, "monitor", a.dashboard().Management.Rows[0].ID)
	waitForDrive(t, func() bool { return len(a.dashboard().History) == 1 })
	d := a.dashboard()
	row := d.Management.Rows[0]
	if !row.CanInspect || row.Insights || !validDigest(row.boundary) || !d.Discovery.Limited {
		t.Fatal("scope")
	}
	wire, _ := json.Marshal(d)
	if bytes.Contains(wire, []byte(row.boundary)) || bytes.Contains(wire, []byte(row.scope)) {
		t.Fatal("private proof exposed")
	}
	// Simulate a stale cached key while the reader still has the correct tree.
	a.discovery.mu.Lock()
	a.discovery.view.scopes = map[string]string{row.item.ref: randomID()}
	a.discovery.mu.Unlock()
	settingsCall(a, drivesURL, driveBody(a.dashboard(), "folders", row.ID), 409, t)
	if a.dashboard().Management.Rows[0].Insights {
		t.Fatal("stale grant")
	}
	refreshInventory(t, a)
	driveAction(t, a, "folders", row.ID)
	d = a.dashboard()
	if !d.Management.Rows[0].Insights || len(d.Scans) != 0 || d.Scanning != "" {
		t.Fatal("consent walked files")
	}
	a.scans.mu.Lock()
	a.scans.results[row.ID] = Scan{At: time.Now(), ID: row.ID, boundary: row.boundary, Identity: randomID()}
	a.scans.mu.Unlock()
	if s := a.dashboard().Scans[row.ID]; s.At.IsZero() || s.Identity != "" {
		t.Fatal("live report missing or identity exposed")
	}
	settingsCall(a, drivesURL, driveBody(d, "inspect", row.ID), 429, t)
	a.discovery.mu.Lock()
	a.discovery.view.scopes = nil
	a.discovery.mu.Unlock()
	if d = a.dashboard(); d.Management.Rows[0].CanInspect || len(d.Scans) > 0 || d.Volumes[0].Total == 0 {
		t.Fatal("lost proof")
	}
	settingsCall(a, drivesURL, driveBody(d, "folder-list", row.ID), 400, t)
	a.drives.wakeChanged()
	refreshInventory(t, a)
	if len(a.dashboard().Scans) > 0 {
		t.Fatal("old report returned after scope loss")
	}
	a.discovery.mu.Lock()
	a.discovery.view.scopes = nil
	a.discovery.mu.Unlock()
	driveAction(t, a, "capacity", row.ID)
	refreshInventory(t, a)
	if a.dashboard().Management.Rows[0].Insights {
		t.Fatal("grant revived")
	}
}

func TestF17ScanInterrupted(t *testing.T) {
	dir := privateDir(t)
	for i := 0; i < 520; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	fd, err := unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	count := 0
	s := walkRoots(t.Context(), fd, Scan{}, 1000, true, func() bool { count++; return false }, nil)
	if count != 1 || !s.Partial || s.Entries != 256 {
		t.Fatal("scope loss did not interrupt walk", s.Entries)
	}
}
