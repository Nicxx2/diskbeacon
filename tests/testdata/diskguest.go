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
	default:
		panic("unknown guest phase")
	}
}

// Exercise a real NFSv4 hard mount inside the isolated guest. The caller
// checks both virtual disk serials and the test kernel command line first.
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
