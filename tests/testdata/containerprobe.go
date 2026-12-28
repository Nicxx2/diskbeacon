// Disposable loopback probe for scripts/container.py. Never copied into the image.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"syscall"
	"time"
)

func main() {
	// D36 exercises Docker's restart policy separately from the Linux guest.
	if len(os.Args) == 2 && (os.Args[1] == "rebind" || os.Args[1] == "bound") {
		b, err := os.ReadFile("/fixture/mark")
		if err != nil || string(b) != "first" && string(b) != "second" {
			log.Fatal("invalid fixture")
		}
		if err = os.WriteFile("/fixture/write", nil, 0600); !errors.Is(err, syscall.EROFS) {
			log.Fatal("writable fixture")
		}
		fmt.Println(string(b))
		if os.Args[1] == "rebind" {
			if string(b) == "first" {
				time.Sleep(14 * time.Second)
			} else {
				time.Sleep(time.Minute)
			}
		}
		return
	}
	jar, _ := cookiejar.New(nil)
	c := http.Client{Timeout: 6 * time.Second, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(path string, data any, want int) []byte {
		method := "GET"
		var body io.Reader
		if data != nil {
			method = "POST"
			b, _ := json.Marshal(data)
			body = bytes.NewReader(b)
		}
		r, e := http.NewRequest(method, "http://127.0.0.1:8787/api/"+path, body)
		if e != nil {
			log.Fatal(e)
		}
		r.Header.Set("X-DiskBeacon", "1")
		r.Header.Set("Content-Type", "application/json")
		res, e := c.Do(r)
		if e != nil {
			log.Fatal(e)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			log.Fatalf("%s returned %d", path, res.StatusCode)
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, 65536))
		if e != nil {
			log.Fatal(e)
		}
		return b
	}
	request("dashboard", nil, 401)
	request("settings/server", nil, 401)
	request("settings/drives", map[string]string{}, 401)
	request("settings/warnings", map[string]string{}, 401)
	const replacement = "  disposable replacement password  "
	credentials := map[string]string{"Username": "fixture", "Password": "disposable container test password"}
	switch os.Args[1] {
	case "pair", "returning":
		const path = "/pairing/private/setup.txt"
		if os.Args[1] == "pair" {
			code, err := os.ReadFile(path)
			if err != nil || len(code) != 65 {
				log.Fatal("missing temporary setup file")
			}
			credentials["Key"] = strings.TrimSpace(string(code))
			request("setup", credentials, 200)
		} else {
			request("setup", credentials, 409)
			request("login", credentials, 200)
		}
		for _, file := range []string{path, "/data/state/admin.key"} {
			if _, err := os.Lstat(file); !os.IsNotExist(err) {
				log.Fatal("extra pairing file")
			}
		}
		request("dashboard", nil, 200)
		return
	case "host":
		// D35. Only the private IPC endpoint crosses into this container.
		for _, name := range []string{"/inventory", "/sources"} {
			if _, err := os.Lstat(name); !os.IsNotExist(err) {
				log.Fatal("unexpected web mount")
			}
		}
		sock := "/reader/state/capacity.sock"
		info, err := os.Lstat(sock)
		if err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 {
			log.Fatal("socket permissions")
		}
		conn, err := net.DialTimeout("unix", sock, 3*time.Second)
		if err != nil {
			log.Fatal("private socket inaccessible")
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err = conn.Write([]byte("ping")); err != nil || conn.(*net.UnixConn).CloseWrite() != nil {
			log.Fatal("reader request failed")
		}
		if pong, err := io.ReadAll(io.LimitReader(conn, 6)); err != nil || string(pong) != "ready" {
			log.Fatal("reader did not respond")
		}
		credentials["Key"] = strings.Repeat("a", 64)
		request("setup", credentials, 200)
		var d struct {
			Discovery struct{ Host, Unavailable bool }
			Volumes   []json.RawMessage
		}
		until := time.Now().Add(5 * time.Second)
		for {
			if json.Unmarshal(request("dashboard", nil, 200), &d) != nil || !d.Discovery.Host || len(d.Volumes) != 0 {
				log.Fatal("unexpected auto profile")
			}
			if d.Discovery.Unavailable {
				return
			}
			if time.Now().After(until) {
				log.Fatal("missing host table did not fail closed")
			}
			time.Sleep(time.Second / 10)
		}
	case "setup":
		code, e := os.ReadFile("/data/state/admin.key")
		if e != nil {
			log.Fatal(e)
		}
		credentials["Key"] = strings.TrimSpace(string(code))
		request("setup", credentials, 200)
	case "login":
		request("login", credentials, 200)
	case "recovered":
		request("login", credentials, 401)
		credentials["Password"] = replacement
		request("login", credentials, 200)
	case "restored":
		request("login", map[string]string{"Username": "fixture", "Password": replacement}, 401)
		request("login", credentials, 200)
	default:
		log.Fatal("unknown test operation")
	}
	// D30. An override must survive a container replacement, offline
	// password recovery and restoration into a new named volume.
	const customName = "Workshop fixture"
	type profile struct {
		Name, Default, Revision string
		Custom                  bool
	}
	var settings profile
	readSettings := func(body any, custom bool) {
		settings = profile{}
		want := "Test host"
		if custom {
			want = customName
		}
		if json.Unmarshal(request("settings/server", body, 200), &settings) != nil ||
			settings.Name != want || settings.Default != "Test host" || settings.Custom != custom || len(settings.Revision) != 64 {
			log.Fatal("unexpected server settings")
		}
	}
	readSettings(nil, os.Args[1] != "setup")
	// D31. A pending guide survives recreation. D30's explicit override
	// must survive finishing it, without asking again on recovery or restore.
	var first struct {
		Welcome    string
		Management *struct {
			Revision string
			Rows     []any
		}
		Discovery *struct {
			Checking, Unavailable, Limited bool
			Checked                        time.Time
			Items                          []any
		}
	}
	if json.Unmarshal(request("dashboard", nil, 200), &first) != nil {
		log.Fatal("invalid first-run response")
	}
	if os.Args[1] == "recovered" {
		if first.Discovery == nil || first.Discovery.Checking || first.Discovery.Unavailable || first.Discovery.Limited || first.Discovery.Checked.IsZero() || first.Discovery.Items == nil || len(first.Discovery.Items) != 0 {
			log.Fatal("unexpected discovery response")
		}
		request("discovery/refresh", map[string]string{"Path": "/"}, 400)
		if first.Management == nil || len(first.Management.Revision) != 64 || first.Management.Rows == nil || len(first.Management.Rows) != 0 {
			log.Fatal("unexpected drive menu")
		}
		request("settings/drives", map[string]string{"Path": "/"}, 400)
	} else if first.Discovery != nil || first.Management != nil {
		log.Fatal("unexpected discovery opt-in")
	}
	if os.Args[1] == "setup" || os.Args[1] == "login" {
		if first.Welcome != settings.Revision {
			log.Fatal("missing first-run state")
		}
		if os.Args[1] == "login" {
			readSettings(map[string]string{"Action": "finish", "Revision": first.Welcome}, true)
			first.Welcome = ""
			if json.Unmarshal(request("dashboard", nil, 200), &first) != nil || first.Welcome != "" {
				log.Fatal("first-run state still pending")
			}
		}
	} else if first.Welcome != "" {
		log.Fatal("unexpected first-run state after recovery")
	}
	if settings.Custom {
		readSettings(map[string]string{"Action": "reset", "Revision": settings.Revision}, false)
	}
	var dash struct {
		Server      string
		Connections []any
		Volumes     []struct {
			Name, Path, State, ID, RulesRevision string
			WarningsOff                          bool
			Total                                uint64
			RequireMount, Pinned                 bool
		}
	}
	if e := json.Unmarshal(request("dashboard", nil, 200), &dash); e != nil {
		log.Fatal(e)
	}
	if dash.Server != "Test host" || len(dash.Volumes) != 1 || len(dash.Connections) != 0 {
		log.Fatal("unexpected dashboard configuration")
	}
	v := dash.Volumes[0]
	if v.Name != "Files" || v.Path != "/storage/data" || !v.RequireMount || !v.Pinned || v.Total == 0 || v.State == "Unavailable" || v.State == "Stale" {
		log.Fatal("no fresh measurement on expected mount")
	}
	// D34. Only an explicit action in the initial container mutes warnings.
	if v.WarningsOff != (os.Args[1] != "setup") || len(v.RulesRevision) != 64 || v.ID == "" {
		log.Fatal("unexpected warning preference")
	}
	if os.Args[1] == "setup" {
		body := map[string]any{"ID": v.ID, "Revision": v.RulesRevision, "Enabled": false}
		request("settings/warnings", body, 200)
		request("settings/warnings", body, 409)
	}
	readSettings(map[string]string{"Action": "rename", "Revision": settings.Revision, "Name": customName}, true)
	if json.Unmarshal(request("dashboard", nil, 200), &dash) != nil || dash.Server != customName || len(dash.Volumes) != 1 ||
		!dash.Volumes[0].WarningsOff || dash.Volumes[0].Name != v.Name || dash.Volumes[0].Path != v.Path || len(dash.Connections) != 0 {
		log.Fatal("unexpected dashboard after rename")
	}
	request("logout", map[string]string{}, 200)
	request("dashboard", nil, 401)
	request("settings/server", nil, 401)
}
