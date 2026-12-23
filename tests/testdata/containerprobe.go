// Disposable loopback probe for scripts/container.py. Never copied into the image.
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"time"
)

func main() {
	jar, _ := cookiejar.New(nil)
	c := http.Client{Timeout: 6 * time.Second, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(path string, data map[string]string, want int) []byte {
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
	const replacement = "  disposable replacement password  "
	credentials := map[string]string{"Username": "fixture", "Password": "disposable container test password"}
	switch os.Args[1] {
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
	var dash struct {
		Server      string
		Connections []any
		Volumes     []struct {
			Name, Path, State    string
			Total                uint64
			RequireMount, Pinned bool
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
	request("logout", map[string]string{}, 200)
	request("dashboard", nil, 401)
}
