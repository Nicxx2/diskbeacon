package beacon

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestS65StorageInbox(t *testing.T) {
	dir := privateDir(t)
	a := driveApp(t, dir)
	m := a.drives
	m.enableNotices()
	if a.dashboard().Management.Rows[0].New {
		t.Fatal("initial storm")
	}
	extra := location{"Lab/Private", "ext4", "8:4/7"}
	items := append(slices.Clone(demoDisks), extra)
	setInventory(t, a, items)
	waitForDrive(t, func() bool { return a.dashboard().Management.Rows[2].New })
	d := a.dashboard()
	if len(d.Volumes) != 0 || len(d.Scans) != 0 {
		t.Fatal("auto-enrolled")
	}
	id := d.Management.Rows[2].ID
	body := driveBody(d, "later", id)
	settingsCall(a, drivesURL, body, 200, t)
	settingsCall(a, drivesURL, body, 409, t)
	if a.dashboard().Management.Rows[2].New {
		t.Fatal("ignored snooze")
	}
	// The original, trusted monitor book must load without exposing the digest.
	fresh, err := newDriveManager(a, m.root)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Now()
	if fresh.book.Inbox.due(extra, when) || !fresh.book.Inbox.due(extra, when.Add(25*time.Hour)) {
		t.Fatal("restart or reminder")
	}
	if b, _ := json.Marshal(a.dashboard()); strings.Contains(string(b), locationKey(extra.Name, extra.Filesystem)) {
		t.Fatal("private key escaped")
	}
	setInventory(t, a, demoDisks)
	items[2].ref = "8:11/45"
	setInventory(t, a, items)
	if a.dashboard().Management.Rows[2].New {
		t.Fatal("rediscovery bypassed snooze")
	}
	driveAction(t, a, "ignore", a.dashboard().Management.Rows[2].ID)
	driveAction(t, a, "restore", a.dashboard().Management.Rows[0].ID)
	if a.dashboard().Management.Rows[2].New {
		t.Fatal("reminded after ignore")
	}
}
func TestS66StorageLimits(t *testing.T) {
	a := driveApp(t, privateDir(t))
	a.drives.enableNotices()
	d := a.discovery
	d.mu.Lock()
	d.view.Limited = true
	d.view.Items = []location{{"Not-yet", "ext4", "1:3/6"}}
	d.mu.Unlock()
	a.drives.observeLocations()
	if a.dashboard().Management.Rows[0].New {
		t.Fatal("partial inventory")
	}
	for i := range 6 {
		var batch []location
		for j := range 60 {
			batch = append(batch, location{fmt.Sprintf("disk-%d-%d", i, j), "ext4", fmt.Sprintf("1:%d/4", j)})
		}
		setInventory(t, a, batch)
		a.drives.observeLocations()
		if !a.dashboard().Management.Rows[59].New {
			t.Fatal("missing arrival")
		}
	}
	m := a.drives
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.book.Inbox.Seen) != 256 || !m.book.Inbox.valid() {
		t.Fatal("unbounded inbox")
	}
	if (&locationInbox{Seen: map[string]int64{"bad": 1}}).valid() {
		t.Fatal("bad inbox")
	}
}

func TestN16NewStorage(t *testing.T) {
	l := webLab(t)
	a := l.app
	defer a.Close()
	a.discovery = newDiscovery("/storage", nil)
	a.discovery.read = func() ([]location, bool, error) { return demoDisks, false, nil }
	var err error
	a.drives, err = newDriveManager(a, "/storage")
	if err != nil {
		t.Fatal(err)
	}
	a.discovery.after = a.drives.observeLocations
	a.discovery.request(time.Now())
	go a.discovery.run(a.ctx)
	waitForDrive(t, func() bool { return !a.discovery.snapshot(time.Now).Checking })
	a.drives.enableNotices()
	f := connectionFields{URL: exampleService, Events: []string{newStorage}}
	rev := l.call(t, connectionRequest{Kind: "ntfy", Action: "open"}, 200)
	test := l.call(t, connectionRequest{Kind: "ntfy", Action: "test", Revision: rev.Revision, Fields: &f, Topic: "synthetic-topic", Secret: l.credential}, 200)
	req := connectionRequest{Kind: "ntfy", Action: "send", Revision: rev.Revision, Ticket: test.Ticket}
	l.call(t, req, 200)
	select {
	case <-l.messages:
	case <-time.After(2 * time.Second):
		t.Fatal("no test")
	}
	req.Action = "save"
	l.call(t, req, 200)
	c := a.web.current()["ntfy"]
	fresh := []location{{"private/location", "ext4", "8:3/7"}, {"private/b", "ext4", "8:4/8"}}
	setInventory(t, a, fresh)
	waitForDrive(t, func() bool { return len(c.discovered) == 1 })
	a.web.started = true
	a.startWeb(c)
	select {
	case text := <-l.messages:
		if text != "Workshop · New storage detected" {
			t.Fatal("leaked path or bad prefix")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing opt-in delivery")
	}
	setInventory(t, a, nil)
	setInventory(t, a, fresh)
	a.drives.observeLocations()
	if l.deliveries.Load() != 2 || len(c.discovered) != 0 {
		t.Fatal("replayed arrival")
	}
}
