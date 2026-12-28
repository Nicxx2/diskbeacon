// H01 and H02 run only in the throwaway ARM64 machine built by scripts/guest.py.
// All privileged calls take place under the guest kernel. Never ship this probe.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const uid = 65532

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func contents(path string) string {
	b, e := os.ReadFile(path)
	check(e)
	return strings.TrimSpace(string(b))
}
func asUser(program string, args ...string) *exec.Cmd {
	cmd := exec.Command(program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: uid}}
	cmd.Stderr = os.Stderr
	return cmd
}

func quota(device string, kib uint64) {
	// Linux Q_SETQUOTA, USRQUOTA and QIF_BLIMITS, struct if_dqblk.
	dev, e := unix.BytePtrFromString("/dev/" + contents(device))
	check(e)
	limits := struct {
		Blocks uint64
		Other  [7]uint64
		Valid  uint32
	}{Blocks: kib, Valid: 1}
	_, _, errno := unix.Syscall6(unix.SYS_QUOTACTL, 0x80000800, uintptr(unsafe.Pointer(dev)), uid, uintptr(unsafe.Pointer(&limits)), 0, 0)
	if errno != 0 {
		panic(errno)
	}
}

var client = &http.Client{Timeout: 18 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}

func api(path string, body any, status int) []byte {
	var data io.Reader
	method := "GET"
	if body != nil {
		b, e := json.Marshal(body)
		check(e)
		data = bytes.NewReader(b)
		method = "POST"
	}
	r, e := http.NewRequest(method, "http://127.0.0.1:8787/api/"+path, data)
	check(e)
	r.Header.Set("X-DiskBeacon", "1")
	r.Header.Set("Content-Type", "application/json")
	res, e := client.Do(r)
	check(e)
	defer res.Body.Close()
	require(res.StatusCode == status, fmt.Sprintf("%s returned %d", path, res.StatusCode))
	b, e := io.ReadAll(io.LimitReader(res.Body, 65536))
	check(e)
	return b
}

type view struct {
	Degraded    bool
	Connections []any
	Protection  any
	Volumes     []struct {
		State, Reason, Checked string
		Available              uint64
		Rules                  struct{ Warning int }
	}
	Scans map[string]struct {
		Entries int
		Partial bool
	}
}

func dashboard() view {
	var v view
	check(json.Unmarshal(api("dashboard", nil, 200), &v))
	require(len(v.Connections) == 0 && v.Protection == nil && len(v.Volumes) == 1, "unexpected connection or volume")
	return v
}
func rules(w int) map[string]any {
	return map[string]any{"ID": "data", "Rules": map[string]any{"Unit": "%", "Critical": 5, "Warning": w, "Recovery": 15, "Interval": 5, "Dwell": 2}}
}
func start(setup bool) *exec.Cmd {
	cmd := asUser("/diskbeacon", "-data", "/data/state", "-single-volume", "/storage/data")
	login(cmd, setup)
	d := dashboard()
	require(!d.Degraded && d.Volumes[0].State == "Normal" && d.Volumes[0].Available > 8<<20, "guest storage")
	return cmd
}
func login(cmd *exec.Cmd, setup bool) {
	client.Jar, _ = cookiejar.New(nil)

	check(cmd.Start())
	deadline := time.Now().Add(20 * time.Second)
	for {
		r, e := client.Get("http://127.0.0.1:8787/healthz")
		if e == nil {
			r.Body.Close()
			require(r.StatusCode == 200, "health")
			break
		}
		require(time.Now().Before(deadline), "guest startup")
		time.Sleep(100 * time.Millisecond)
	}
	api("dashboard", nil, 401)
	credentials := map[string]string{"Username": "fixture", "Password": contents("/fixture")}
	if setup {
		credentials["Key"] = contents("/data/state/admin.key")
		api("setup", credentials, 200)
	} else {
		api("login", credentials, 200)
	}

}
func stop(c *exec.Cmd) { check(c.Process.Signal(syscall.SIGTERM)); check(c.Wait()) }
func verify() {
	d := dashboard()
	scan := d.Scans["data"]
	require(d.Volumes[0].Rules.Warning == 11 && !scan.Partial && scan.Entries == 2, fmt.Sprintf("committed scan or rules lost warning=%d scan=%+v", d.Volumes[0].Rules.Warning, scan))
}
func main() {
	require(contents("/sys/block/"+contents("/state-device")+"/serial") == "diskbeacon-state-lab" && contents("/sys/block/"+contents("/read-device")+"/serial") == "diskbeacon-read-lab" &&
		strings.Contains(contents("/proc/cmdline"), "diskbeacon_lab=1") && len(os.Args) == 2, "private guest required")
	if os.Args[1] == "writer" || os.Args[1] == "state" {
		path := "/data/state/limited"
		if os.Args[1] == "writer" {
			path = "/pool/fixture/limited"
		}
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		check(e)
		_, e = f.Write(make([]byte, 8192))
		require(errors.Is(e, unix.EDQUOT), "quota did not reject test writer")
		check(f.Close())
		return
	}
	require(os.Geteuid() == 0 && os.Getppid() == 1, "guest init required")
	if os.Args[1] == "share" {
		share()
		return
	}
	var st unix.Statx_t
	check(unix.Statx(unix.AT_FDCWD, "/storage/data", 0, unix.STATX_BASIC_STATS|unix.STATX_MNT_ID, &st))
	fmt.Printf("H01 %s %d:%d/%d/%d\n", os.Args[1], st.Dev_major, st.Dev_minor, st.Mnt_id, st.Ino)
	switch os.Args[1] {
	case "setup":
		check(os.Mkdir("/data/state", 0700))
		check(os.Chown("/data/state", uid, uid))
		check(os.Mkdir("/storage/data/files", 0755))
		check(os.WriteFile("/storage/data/files/item", []byte("synthetic"), 0644))
		unix.Sync()
		start(true)
		api("scan", map[string]string{"ID": "data"}, 200)
		until := time.Now().Add(12 * time.Second)
		for dashboard().Scans["data"].Entries != 2 {
			require(time.Now().Before(until), "scan")
			time.Sleep(100 * time.Millisecond)
		}
		// The host cuts guest power without stopping the server or syncing after this commit.
		api("rules", rules(11), 200)
		verify()
		fmt.Println("H01 COMMITTED")
		for {
			time.Sleep(time.Second)
		}
	case "recovery":
		c := start(false)
		verify()
		fmt.Println("H01 restored administrator, scan and rules")
		// An independent writer can have no quota even on an otherwise empty
		// filesystem. Use a sibling scratch directory outside the monitored tree.
		check(os.Mkdir("/pool/fixture", 0700))
		check(os.Chown("/pool/fixture", uid, uid))
		quota("/read-device", 1)
		check(asUser("/probe", "writer").Run())
		var fs unix.Statfs_t
		check(unix.Statfs("/storage/data", &fs))
		require(fs.Bavail > 0 && dashboard().Volumes[0].Available > 0, "expected spare blocks")
		fmt.Println("H01 writer hit EDQUOT with free blocks")
		quota("/read-device", 0)
		quota("/state-device", 1)
		check(asUser("/probe", "state").Run())
		api("rules", rules(12), 400)
		d := dashboard()
		require(d.Degraded && d.Volumes[0].Rules.Warning == 11, "write loss not reported")
		quota("/state-device", 0)
		api("rules", rules(12), 400)
		stop(c)
		fmt.Println("H01 EDQUOT blocked writes until restart")
		c = start(false)
		verify()
		api("rules", rules(13), 200)
		stop(c)
		c = start(false)
		require(dashboard().Volumes[0].Rules.Warning == 13, "writes did not recover")
		stop(c)
		fmt.Println("H01 writes recovered")
		driveSelection()
	case "host":
		// Reboot with the same populated disks. The prior account must
		// still authenticate and the earlier scope must remain independent.
		hostInventory()
	default:
		panic("unknown guest phase")
	}
}

// H03 runs after H01 in the same disposable guest. Offer a read-only
// bind of the entire synthetic ext4 filesystem, without a type override.
func driveSelection() {
	const path = "/storage/Archive"
	check(os.Mkdir(path, 0755))
	check(unix.Mount("/pool", path, "", unix.MS_BIND, ""))
	check(unix.Mount("", path, "", unix.MS_REMOUNT|unix.MS_BIND|unix.MS_RDONLY, ""))
	check(os.WriteFile("/discovery.json", []byte("{\"Server\":\"Lab\",\"Volumes\":[]}"), 0644))
	run := func() *exec.Cmd {
		c := asUser("/diskbeacon", "-data", "/data/state", "-config", "/discovery.json", "-discover-root", "/storage")
		login(c, false)
		return c
	}
	type state struct {
		Discovery  struct{ Checking, Unavailable bool }
		Management struct {
			Revision string
			Rows     []struct{ ID, Mode, Relative, Filesystem, Name string }
		}
		Volumes []struct {
			ID, RulesRevision    string
			Managed, WarningsOff bool
			Total                uint64
		}
		History     map[string][]any
		Connections []any
		Protection  any
	}
	read := func() state {
		var d state
		check(json.Unmarshal(api("dashboard", nil, 200), &d))
		require(!d.Discovery.Checking && !d.Discovery.Unavailable && len(d.Management.Rows) == 1 && len(d.Connections) == 0 && d.Protection == nil, "invalid guest discovery")
		row := d.Management.Rows[0]
		require(row.Relative == "Archive" && row.Filesystem == "ext4", "unexpected candidate")
		return d
	}
	edit := func(d state, action string) {
		body := map[string]any{"IDs": []string{d.Management.Rows[0].ID}, "Revision": d.Management.Revision, "Action": action}
		if action == "rename" {
			body["Name"] = "Studio"
		}
		api("settings/drives", body, 200)
	}
	wait := func() state {
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			d := read()
			if len(d.Volumes) == 1 && d.Volumes[0].Managed && d.Volumes[0].Total > 0 && len(d.History[d.Volumes[0].ID]) == 1 {
				return d
			}
			time.Sleep(100 * time.Millisecond)
		}
		panic("guest selection timeout")
	}
	c := run()
	d := read()
	require(len(d.Volumes) == 0 && d.Management.Rows[0].Mode == "available", "monitoring without approval")
	edit(d, "monitor")
	d = wait()
	id := d.Volumes[0].ID
	require(d.Volumes[0].WarningsOff, "new monitor sent warnings without consent")
	api("settings/warnings", map[string]any{"ID": id, "Revision": d.Volumes[0].RulesRevision, "Enabled": true}, 200)
	api("scan", map[string]string{"ID": id}, 404)
	edit(d, "rename")
	stop(c)
	c = run()
	d = wait()
	require(d.Volumes[0].ID == id && d.Management.Rows[0].Name == "Studio", "lost mount after restart")
	require(!d.Volumes[0].WarningsOff, "warning preference lost on restart")
	edit(d, "stop")
	require(len(read().Volumes) == 0, "monitor still active")
	stop(c)
	check(unix.Unmount(path, 0))
	fmt.Println("H03 ext4 monitoring, rename, restart and stop")
}

// Exercise a real NFSv4 hard mount inside the isolated guest. The caller
// checks both virtual disk serials and the test kernel command line first.
// Exercise the real PID 1 mount table, two unprivileged processes and
// a disappearing ext4 filesystem. No host paths enter this guest.
func hostInventory() {
	for _, p := range []string{"/reader", "/reader/state", "/mnt/Archive", "/sources/mnt/Archive", "/mnt/Studio", "/sources/mnt/Studio"} {
		check(os.MkdirAll(p, 0755))
	}
	const bind = unix.MS_BIND
	const ro = unix.MS_REMOUNT | unix.MS_BIND | unix.MS_RDONLY
	check(os.WriteFile("/inventory", nil, 0600))
	check(unix.Mount("/proc/1/mountinfo", "/inventory", "", bind, ""))
	check(unix.Mount("", "/inventory", "", ro, ""))
	check(unix.Mount("/data/state", "/reader/state", "", bind, ""))
	check(unix.Mount("", "/reader/state", "", ro, ""))
	// Match the private, non-propagating parent in the quickstart. A bind
	// of /sources/mnt onto itself is an unrelated alias (rejected by S74).
	check(unix.Mount("/mnt", "/sources/mnt", "", bind, ""))
	check(unix.Mount("", "/sources/mnt", "", ro, ""))
	startReader := func() *exec.Cmd { return asUser("/diskbeacon", "-host-reader", "-refresh-mounts", "-folder-insights") }
	sensor := startReader()
	check(sensor.Start())
	until := time.Now().Add(10 * time.Second)
	for asUser("/diskbeacon", "-reader-health").Run() != nil {
		require(time.Now().Before(until), "reader health")
		time.Sleep(100 * time.Millisecond)
	}
	run := func() *exec.Cmd {
		c := asUser("/diskbeacon", "-data", "/data/state", "-host-discovery")
		login(c, false)
		return c
	}
	c := run()
	type state struct {
		Discovery  struct{ Checking, Unavailable, Offline, Host, Refreshing bool }
		Management struct {
			Revision string
			Rows     []struct {
				ID, Mode, Relative   string
				Insights, CanInspect bool
			}
		}
		Scans map[string]struct {
			Files []struct {
				Name  string
				Bytes uint64
			}
			Entries int
			Message string
		}
		Volumes []struct {
			ID, State            string
			Available            uint64
			Managed, WarningsOff bool
		}
	}
	read := func() state {
		var d state
		check(json.Unmarshal(api("dashboard", nil, 200), &d))
		require(d.Discovery.Host && !d.Discovery.Unavailable, "host discovery unavailable")
		return d
	}
	d := read()
	require(len(d.Volumes) == 0, "implicit monitoring")
	for _, row := range d.Management.Rows {
		require(row.Relative != "mnt/Archive", "phantom drive")
	}
	// Mount only on the host side while the services are live. The reader
	// must detect the missing private bind without help from the dashboard.
	check(unix.Mount("/pool", "/mnt/Archive", "", bind, ""))
	var host, reader unix.Stat_t
	check(unix.Stat("/mnt/Archive", &host))
	check(unix.Stat("/sources/mnt/Archive", &reader))
	require(host.Dev != reader.Dev, "late mount propagated into private reader")
	time.Sleep(16 * time.Second)
	api("discovery/refresh", struct{}{}, 202)
	until = time.Now().Add(8 * time.Second)
	for d = read(); d.Discovery.Checking; d = read() {
		require(time.Now().Before(until), "new mount check")
		time.Sleep(100 * time.Millisecond)
	}
	require(d.Discovery.Refreshing && len(d.Volumes) == 0, "missing automatic refresh")
	for _, row := range d.Management.Rows {
		require(row.Relative != "mnt/Archive" || row.Mode == "access", "unverified late bind")
	}
	done := make(chan error, 1)
	go func() { done <- sensor.Wait() }()
	select {
	case err := <-done:
		check(err)
	case <-time.After(10 * time.Second):
		panic("reader failed to request a rebind")
	}
	// Model the Docker restart boundary. D36 checks that part with Docker.
	// Keep the original web process, authenticated session and both volumes.
	// The application detects the missing socket even before the next
	// scheduled inventory. Require the outage without accepting an empty
	// dashboard as a successful host check.
	until = time.Now().Add(8 * time.Second)
	for {
		var gap state
		check(json.Unmarshal(api("dashboard", nil, 200), &gap))
		require(gap.Discovery.Host && len(gap.Volumes) == 0 && len(gap.Scans) == 0, "reader outage changed choices")
		if gap.Discovery.Offline && gap.Discovery.Unavailable {
			break
		}
		require(time.Now().Before(until), "reader outage not detected")
		time.Sleep(100 * time.Millisecond)
	}
	check(unix.Mount("/mnt/Archive", "/sources/mnt/Archive", "", bind, ""))
	check(unix.Mount("", "/sources/mnt/Archive", "", ro, ""))
	sensor = startReader()
	check(sensor.Start())
	// Wait for the application's own timer without any requests.
	time.Sleep(30 * time.Second)
	until = time.Now().Add(8 * time.Second)
	for d = read(); d.Discovery.Refreshing || d.Discovery.Checking; d = read() {
		require(time.Now().Before(until), "no background retry after rebind")
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println("H05 later ext4 mount requested reader refresh and recovered without a web restart")
	require(len(d.Volumes) == 0, "late mount activated monitoring")
	fmt.Println("H04 running reader found a later mount without starting monitoring")
	var id string
	for _, row := range d.Management.Rows {
		if row.Relative == "mnt/Archive" && row.Mode == "available" {
			id = row.ID
		}
	}
	require(id != "", "missing host mount")
	api("settings/drives", map[string]any{"IDs": []string{id}, "Revision": d.Management.Revision, "Action": "monitor"}, 200)
	until = time.Now().Add(8 * time.Second)
	for d = read(); len(d.Volumes) != 1 || d.Volumes[0].Available == 0; d = read() {
		require(time.Now().Before(until), "host reading")
		time.Sleep(100 * time.Millisecond)
	}
	require(d.Volumes[0].WarningsOff && d.Volumes[0].Managed, "unexpected grant")
	api("settings/drives", map[string]any{"IDs": []string{id}, "Revision": d.Management.Revision, "Action": "folders"}, 400)
	id = d.Volumes[0].ID
	action := func(key string, code int) {
		state := read()
		api("settings/drives", map[string]any{"IDs": []string{id}, "Revision": state.Management.Revision, "Action": key}, code)
	}
	action("inspect", 400)
	check(os.WriteFile("/mnt/Archive/large.bin", make([]byte, 128<<10), 0600))
	check(os.Symlink("/data/state", "/mnt/Archive/skip-link"))
	action("folders", 200)
	require(len(read().Scans) == 0, "implicit scan")
	action("inspect", 200)
	until = time.Now().Add(8 * time.Second)
	for d = read(); len(d.Scans) == 0; d = read() {
		require(time.Now().Before(until), "folder scan timeout")
		time.Sleep(100 * time.Millisecond)
	}
	report := d.Scans[id]
	require(len(report.Files) > 0 && report.Files[0].Name == "large.bin" && report.Files[0].Bytes >= 128<<10, fmt.Sprintf("missing read-only file insights, entries=%d files=%d problem=%s", report.Entries, len(report.Files), report.Message))
	for _, file := range report.Files {
		require(!strings.Contains(file.Name, "skip-link"), "escaped volume")
	}
	action("capacity", 200)
	require(len(read().Scans) == 0, "report survived revocation")
	action("inspect", 400)
	fmt.Println("H06 explicit read-only metadata scan, symlink exclusion and revocation")
	for _, name := range []string{"ScopedA", "ScopedB", "SkipC"} {
		path := "/mnt/Archive/" + name
		check(os.Mkdir(path, 0755))
		check(os.WriteFile(path+"/test", make([]byte, 128<<10), 0600))
	}
	check(os.Link("/mnt/Archive/ScopedA/test", "/mnt/Archive/ScopedB/alias"))
	action("folders", 200)
	var list struct{ Options []struct{ ID, Name string } }
	check(json.Unmarshal(api("settings/drives", map[string]any{"IDs": []string{id}, "Revision": read().Management.Revision, "Action": "folder-list"}, 200), &list))
	var picks []string
	for _, v := range list.Options {
		if v.Name == "ScopedA" || v.Name == "ScopedB" {
			picks = append(picks, v.ID)
		}
	}
	require(len(picks) == 2 && len(read().Scans) == 0, "folder selection did not stay separate")
	picked := func() {
		api("settings/drives", map[string]any{"IDs": []string{id}, "Revision": read().Management.Revision, "Action": "inspect-picked", "Pick": picks}, 200)
		until = time.Now().Add(8 * time.Second)
		for d = read(); len(d.Scans) == 0; d = read() {
			require(time.Now().Before(until), "selection timeout")
			time.Sleep(100 * time.Millisecond)
		}
	}
	picked()
	report = d.Scans[id]
	require(len(report.Files) == 2 && report.Message == "", "wrong size of scoped report")
	for _, file := range report.Files {
		require(strings.HasPrefix(file.Name, "ScopedA/") || strings.HasPrefix(file.Name, "ScopedB/"), "scan outside selection")
	}
	action("capacity", 200)
	// Ask for a nested folder through the same two-service API, then repeat
	// the verified choice after a web restart with no file labels in state.
	check(os.Mkdir("/mnt/Archive/ScopedA/Images", 0755))
	check(os.WriteFile("/mnt/Archive/ScopedA/Images/sample", make([]byte, 40960), 0600))
	action("folders", 200)
	top := picks
	var children struct{ Options []struct{ ID, Name string } }
	check(json.Unmarshal(api("settings/drives", map[string]any{"IDs": []string{id}, "Revision": read().Management.Revision, "Action": "folder-list", "Parent": top[0]}, 200), &children))
	require(len(children.Options) == 1 && children.Options[0].Name == "Images", "nested choice")
	picks = []string{children.Options[0].ID}
	api("settings/drives", map[string]any{"IDs": []string{id}, "Revision": read().Management.Revision, "Action": "inspect-picked", "Pick": []string{top[0], picks[0]}}, 400)
	picked()
	onlyChild := func(d state) bool {
		s := d.Scans[id]
		return len(s.Files) == 1 && s.Files[0].Name == "ScopedA › Images/sample" && s.Files[0].Bytes >= 40960
	}
	require(onlyChild(d), "scan exceeded selected child")
	stop(c)
	c = run()
	until = time.Now().Add(8 * time.Second)
	for d = read(); len(d.Volumes) != 1 || d.Volumes[0].Available == 0; d = read() {
		require(time.Now().Before(until), "reading after restart")
		time.Sleep(100 * time.Millisecond)
	}
	require(len(d.Scans) == 0, "persisted private scan")
	action("inspect-saved", 200)
	until = time.Now().Add(8 * time.Second)
	for d = read(); len(d.Scans) == 0; d = read() {
		require(time.Now().Before(until), "saved choice timeout")
		time.Sleep(100 * time.Millisecond)
	}
	require(onlyChild(d), "saved child scope changed")
	action("capacity", 200)
	fmt.Println("H09 nested selection, overlap refusal and saved scope after restart")
	picks = top
	check(os.Rename("/mnt/Archive/ScopedA", "/mnt/Archive/Previous"))
	check(os.Mkdir("/mnt/Archive/ScopedA", 0755))
	action("folders", 200)
	picked()
	require(d.Scans[id].Message != "" && len(d.Scans[id].Files) == 0, "replacement inherited a selection")
	action("capacity", 200)
	fmt.Println("H07 selected folders, hard links and replacement refusal")
	action("folders", 200)
	stop(c)
	check(unix.Unmount("/mnt/Archive", 0))
	c = run()
	d = read()
	require(len(d.Volumes) == 1 && d.Volumes[0].State == "Unavailable" && d.Volumes[0].Available == 0, "pinned host fallback")
	stop(c)
	// Keep the stale read-only bind. Offer the same ext4 root at a
	// different location. The reader must bind proof to the fresh mount.
	check(unix.Mount("/pool", "/mnt/Studio", "", bind, ""))
	check(unix.Mount("/mnt/Studio", "/sources/mnt/Studio", "", bind, ""))
	check(unix.Mount("", "/sources/mnt/Studio", "", ro, ""))
	c = run()
	d = read()
	require(len(d.Volumes) == 1 && d.Volumes[0].ID == id && d.Volumes[0].Available == 0, "moved drive silently rebound")
	dest := ""
	for _, row := range d.Management.Rows {
		if row.Relative == "mnt/Studio" && row.Mode == "available" {
			dest = row.ID
		}
	}
	require(dest != "", "moved ext4 mount unavailable")
	api("settings/drives", map[string]any{"IDs": []string{id, dest}, "Revision": d.Management.Revision, "Action": "reconnect"}, 200)
	confirm := func() {
		until = time.Now().Add(8 * time.Second)
		for d = read(); len(d.Volumes) != 1 || d.Volumes[0].Available == 0; d = read() {
			require(time.Now().Before(until), "moved drive reading")
			time.Sleep(100 * time.Millisecond)
		}
		require(d.Volumes[0].ID == id && d.Volumes[0].WarningsOff && len(d.Scans) == 0, "reconnected permissions or history key")
		confirmed := false
		for _, row := range d.Management.Rows {
			if row.ID == id && row.Relative == "mnt/Studio" && row.Mode == "watch" && !row.Insights {
				confirmed = true
			}
		}
		require(confirmed, "lost moved mount or inherited folder permission")
		action("inspect", 400)
	}
	confirm()
	stop(c)
	c = run()
	confirm()
	stop(c)
	fmt.Println("H08 ext4 move, explicit confirmation, grant reset and restart")
	stop(sensor)
	for _, p := range []string{"/inventory", "/reader/state", "/sources/mnt/Studio", "/mnt/Studio", "/sources/mnt/Archive", "/sources/mnt"} {
		check(unix.Unmount(p, 0))
	}
	fmt.Println("H04 host inventory, ext4 selection and pinned mount loss")
}

func share() {
	var fs unix.Statfs_t
	check(unix.Statfs("/remote", &fs))
	require(fs.Type == unix.NFS_SUPER_MAGIC, "expected NFS")
	check(os.Mkdir("/data/state", 0700))
	check(os.Chown("/data/state", uid, uid))
	var volumes []map[string]any
	for _, path := range []string{"/remote", "/storage/data"} {
		id := strings.TrimPrefix(path, "/")
		if id != "remote" {
			id = "local"
		}
		volumes = append(volumes, map[string]any{"ID": id, "Name": id, "Path": path, "RequireMount": true, "Rules": rules(11)["Rules"]})
	}
	data, e := json.Marshal(map[string]any{"Server": "Fixture", "Volumes": volumes})
	check(e)
	check(os.WriteFile("/fixture.json", data, 0644))
	c := asUser("/diskbeacon", "-data", "/data/state", "-config", "/fixture.json")
	login(c, true)
	get := func() view {
		var d view
		check(json.Unmarshal(api("dashboard", nil, 200), &d))
		require(!d.Degraded && len(d.Volumes) == 2 && d.Volumes[1].State == "Normal", "independent sampling failed")
		return d
	}
	initial := get()
	require(initial.Volumes[0].State == "Normal" && initial.Volumes[0].Available > 0, "NFS not healthy before interruption")
	setThreads := func(value string) { check(os.WriteFile("/proc/fs/nfsd/threads", []byte(value+"\n"), 0)) }
	setThreads("0")
	wait := func(state string) view {
		end := time.Now().Add(48 * time.Second)
		for {
			d := get()
			if d.Volumes[0].State == state {
				return d
			}
			require(time.Now().Before(end), "NFS timeout waiting for "+state+" saw "+d.Volumes[0].State)
			time.Sleep(250 * time.Millisecond)
		}
	}
	failed := wait("Unavailable")
	require(failed.Volumes[0].Reason == "Check timed out" && failed.Volumes[0].Available == initial.Volumes[0].Available, "invalid last-good reading")
	time.Sleep(6 * time.Second)
	still := get()
	require(still.Volumes[0].State == "Unavailable" && still.Volumes[1].Checked != failed.Volumes[1].Checked, "NFS outage stalled local poll")
	fmt.Println("H02 NFS timed out")
	setThreads("3")
	wait("Recovering")
	fmt.Println("H02 NFS recovering")
	wait("Normal")
	fmt.Println("H02 NFS normal")
	// The production shutdown path must not wait on a blocked statfs.
	setThreads("0")
	wait("Unavailable")
	started := time.Now()
	stop(c)
	require(time.Since(started) < 10*time.Second, "blocked worker held shutdown open")
	fmt.Println("H02 stopped during second outage")
	setThreads("3")
	c = asUser("/diskbeacon", "-data", "/data/state", "-config", "/fixture.json")
	login(c, false)
	wait("Normal")
	stop(c)
	fmt.Println("H02 restarted")
}
