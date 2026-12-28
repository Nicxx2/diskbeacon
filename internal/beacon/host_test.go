package beacon

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func hostTable(t *testing.T, data string) mountTable {
	t.Helper()
	v, err := parseTable(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func fixtureReader(t *testing.T) *hostReader {
	host := hostTable(t, mountLine(1, 0, "8:1", "/", "/", "ext4")+
		mountLine(2, 1, "8:2", "/", "/mnt/Backup", "xfs")+
		mountLine(3, 1, "8:3", "/", "/boot/efi", "vfat")+
		mountLine(4, 1, "8:1", "/", "/mnt/alias", "ext4")+
		mountLine(5, 1, "0:10", "/", "/var/lib/docker/private", "zfs")+
		mountLine(6, 1, "0:11", "/", "/private-stuff", "nfs4")+
		mountLine(7, 1, "8:4", "/dir", "/srv/bind", "ext4"))
	own := hostTable(t, namespace+mountLine(11, 1, "8:1", "/usr/lib/os-release", "/sources/system", "ext4")+
		mountLine(12, 1, "8:2", "/", "/sources/mnt/Backup", "xfs"))
	return &hostReader{tables: func() (mountTable, mountTable, error) { return host, own, nil }, probe: func(e hostEntry) (hostResult, error) {
		return hostResult{Sample: &Capacity{Available: 30 * GB, Total: 100 * GB, Used: 70 * GB}, Proof: digest(e.Name), Instance: digest(e.Token)}, nil
	}}
}
func TestS40HostInventory(t *testing.T) {
	r := fixtureReader(t)
	r.probe = func(hostEntry) (hostResult, error) { panic("discovery opened a drive") }
	out, err := r.answer("list")
	if err != nil || len(out.Items) != 3 || out.Items[0].Name != "System drive" || out.Items[0].Locked || out.Items[1].Name != "mnt/Backup" || out.Items[1].Locked || !out.Items[2].Locked {
		t.Fatalf("missing system drive, backup or access hint: %+v", out)
	}
	b, _ := json.Marshal(out)
	for _, key := range []string{"private", "8:1", "/usr", "token", "/dev/"} {
		if strings.Contains(string(b), key) {
			t.Fatal("unexpected metadata")
		}
	}
	for _, id := range []string{"", "/etc", "mnt/Backup", out.Items[2].Token, randomID()} {
		if _, e := r.answer(id); e == nil {
			t.Fatal("unknown or locked selector")
		}
	}
	host, own, _ := r.tables()
	delete(own, "/sources/mnt/Backup")
	v := own["/sources/system"]
	v.device = "8:9"
	own[v.point] = v
	out, err = r.answer("list")
	if err != nil || !out.Items[0].Locked || out.Items[0].Token == "" {
		t.Fatal("fallback mount accepted")
	}
	// The system file must actually belong to an approved OS path.
	v.device = "8:1"
	v.root = "/other/file"
	own[v.point] = v
	out, err = r.answer("list")
	if err != nil || !out.Items[0].Locked {
		t.Fatal("wrong system file accepted")
	}
	v.root = "/etc/os-release"
	own[v.point] = v
	// A late mount appears without a matching bind. It cannot be monitored
	// until the independent read-only bind arrives.
	late := mountRow{"39", "1", "8:9", "/", "/media/Late", "ext4"}
	host[late.point] = late
	before, err := r.answer("list")
	if err != nil || len(before.Items) != 4 {
		t.Fatal("late drive missing")
	}
	var token string
	for _, item := range before.Items {
		if item.Name == "media/Late" && item.Locked {
			token = item.Token
		}
	}
	if token == "" {
		t.Fatal("unshared mount available")
	}
	late.point = "/sources/media/Late"
	own[late.point] = late
	if _, err = r.answer(token); err == nil {
		t.Fatal("stale capability")
	}
	for i := range 512 {
		p := fmt.Sprintf("/mnt/x%d", i)
		host[p] = mountRow{fmt.Sprint(i + 50), "1", fmt.Sprintf("9:%d", i), "/", p, "xfs"}
	}
	out, err = r.answer("list")
	if err != nil || len(out.Items) != 64 || !out.Limited || out.Items[0].Locked || out.Items[1].Name != "media/Late" || out.Items[1].Locked {
		t.Fatal("limited inventory lost a usable drive")
	}
	delete(host, "/")
	if _, err = r.answer("list"); err == nil {
		t.Fatal("incomplete host inventory")
	}
}
func TestS41HostReplacement(t *testing.T) {
	r := fixtureReader(t)
	host, _, _ := r.tables()
	out, _ := r.answer("list")
	item := out.Items[1]
	probe := r.probe
	r.probe = func(e hostEntry) (hostResult, error) {
		row := host["/mnt/Backup"]
		row.id = "33"
		host[row.point] = row
		return probe(e)
	}
	if _, err := r.answer(item.Token); err == nil {
		t.Fatal("late drive replacement")
	}
	if _, err := r.answer(item.Token); err == nil {
		t.Fatal("replayed selector")
	}
	list, _ := r.answer("list")
	if list.Items[1].Token == item.Token {
		t.Fatal("old selector survived")
	}
}
func TestS42HostReply(t *testing.T) {
	out, _ := fixtureReader(t).answer("list")
	good, _ := json.Marshal(out)
	if _, err := validatedHostReply("list", good); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../unsafe", "/etc", "a//b", "a\u202eb", "."} {
		out.Items[1].Name = key
		b, _ := json.Marshal(out)
		if _, err := validatedHostReply("list", b); err == nil {
			t.Fatal("unsafe name")
		}
	}
	for _, raw := range []string{strings.Replace(string(good), `,"Locked":false`, "", 1), "null", "{}", "{\"Items\":null}", "{\"Items\":[],\"Items\":[]}", "{\"Items\":[],\"Path\":\"/\"}", strings.Repeat("x", replyLimit+1)} {
		if _, err := validatedHostReply("list", []byte(raw)); err == nil {
			t.Fatal("invalid inventory")
		}
	}
	for _, c := range []Capacity{{}, {Total: 2, Used: 1, Available: 2}, {Total: 1, Available: 1, FreeInodes: 2}, {Total: 1, Used: ^uint64(0)}} {
		raw, _ := json.Marshal(hostResult{Sample: &c, Proof: randomID(), Instance: randomID()})
		if _, err := validatedHostReply(randomID(), raw); err == nil {
			t.Fatal("impossible counters")
		}
	}
}
func fixtureSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "socket.")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(dir) })
	return filepath.Join(dir, "capacity.sock")
}

func runFixtureReader(t *testing.T, r *hostReader) string {
	t.Helper()
	path := fixtureSocket(t)
	startFixtureReader(t, path, r)
	return path
}

func startFixtureReader(t *testing.T, path string, r *hostReader) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveReader(ctx, path, r) }()
	stop := sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	waitForDrive(t, func() bool { _, err := readerCall(path, "ping"); return err == nil })
	return stop
}
func TestS43HostSelection(t *testing.T) {
	r := fixtureReader(t)
	var missing atomic.Bool
	tables := r.tables
	r.tables = func() (mountTable, mountTable, error) {
		if missing.Load() {
			return nil, nil, noInventory
		}
		return tables()
	}
	sock := runFixtureReader(t, r)
	dir := privateDir(t)
	start := func() *App {
		a, e := New(Config{Server: "Lab"}, dir, "", "dev")
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(a.Close)
		if err := a.attachHost(sock); err != nil {
			t.Fatal(err)
		}
		a.sessions.tokens["test"] = time.Now().Add(time.Hour)
		a.Start()
		waitForDrive(t, func() bool { return len(a.dashboard().Management.Rows) == 3 })
		return a
	}
	a := start()
	d := a.dashboard()
	if len(d.Volumes) != 0 || !d.Discovery.Host || d.Management.Rows[2].Mode != "access" || len(d.Connections) != 0 {
		t.Fatal("unexpected authority")
	}
	settingsCall(a, drivesURL, driveBody(d, "monitor", d.Management.Rows[2].ID), 400, t)
	driveAction(t, a, "monitor", d.Management.Rows[0].ID, d.Management.Rows[1].ID)
	waitForDrive(t, func() bool { d = a.dashboard(); return len(d.Volumes) == 2 && len(d.History) == 2 })
	for _, v := range d.Volumes {
		if !v.Managed || !v.WarningsOff || a.target(v.ID) != nil || v.Available != 30*GB || v.Pool != "" {
			t.Fatal("unexpected host monitor")
		}
	}
	id := d.Volumes[0].ID
	settingsCall(a, "/api/scan", "{\"ID\":\""+id+"\"}", 404, t)
	a.Close()
	b := start()
	waitForDrive(t, func() bool { return b.dashboard().Volumes[0].Available > 0 })
	if b.dashboard().Volumes[0].ID != id {
		t.Fatal("lost selection")
	}
	missing.Store(true)
	b.discovery.mu.Lock()
	b.discovery.started = time.Time{}
	b.discovery.mu.Unlock()
	b.discovery.request(time.Now())
	waitForDrive(t, func() bool { return b.dashboard().Discovery.Unavailable })
	d = b.dashboard()
	if d.Volumes[0].Available != 0 || len(d.History[id]) != 0 || d.Volumes[0].State != "Unavailable" {
		t.Fatal("stale capacity exposed")
	}
}
func TestS44HostSlow(t *testing.T) {
	r := fixtureReader(t)
	out, _ := r.answer("list")
	stuck, started := make(chan struct{}), make(chan struct{})
	defer close(stuck)
	fn := r.probe
	r.probe = func(e hostEntry) (hostResult, error) {
		if e.Name == "System drive" {
			close(started)
			<-stuck
		}
		return fn(e)
	}
	socket := runFixtureReader(t, r)
	go readerCall(socket, out.Items[0].Token)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("missing probe")
	}
	if _, err := readerCall(socket, out.Items[0].Token); err == nil {
		t.Fatal("unbounded retry")
	}
	if _, err := readerCall(socket, out.Items[1].Token); err != nil {
		t.Fatal("blocked healthy disk")
	}
	if _, err := readerCall(socket, "list"); err != nil {
		t.Fatal("blocked discovery")
	}
	if _, err := net.Dial("unix", socket+".missing"); err == nil {
		t.Fatal("bad fixture")
	}
}
func TestS45HostSocket(t *testing.T) {
	path := filepath.Join(privateDir(t), "capacity.sock")
	if os.WriteFile(path, []byte("keep"), 0600) != nil {
		t.Fatal("fixture")
	}
	if err := serveReader(context.Background(), path, fixtureReader(t)); !errors.Is(err, noInventory) {
		t.Fatal("unrelated file accepted")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "keep" {
		t.Fatal("unrelated file changed")
	}
}
func TestU34HostSetup(t *testing.T) {
	key := randomID()
	verifier := hex.EncodeToString(setupDigest(key))
	dir := privateDir(t)
	a, err := NewHost(dir, "dev", verifier)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	submit := func(code, pw string, status int) {
		b, _ := json.Marshal(map[string]string{"Key": code, "Username": "fixture", "Password": pw})
		settingsCall(a, "/api/setup", string(b), status, t)
	}
	submit(verifier, randomID(), 401)
	submit(key, key, 400)
	submit(key, verifier, 400)
	submit(key, randomID(), 200)
	submit(key, randomID(), 409)
	if a.setupVerifier != "" || a.key != "" {
		t.Fatal("retained setup credentials")
	}
	a.Close()
	b, err := NewHost(dir, "dev", verifier)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.setupVerifier != "" || b.sessions.admin == nil {
		t.Fatal("replayed setup")
	}
	if _, err := NewHost(privateDir(t), "dev", "invalid"); err == nil {
		t.Fatal("bad setup hash accepted")
	}
}
