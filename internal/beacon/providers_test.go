package beacon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestC01C02C03N01N03(t *testing.T) {
	var sent atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/health" && r.Method == "GET" {
			ioJSON(w, `{"healthy":true}`)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/" || r.URL.RawQuery != "" {
			t.Error("unexpected request")
		}
		sent.Add(1)
		ioJSON(w, `{"id":"receipt","event":"message","topic":"alerts"}`)
	}))
	defer srv.Close()
	state, e := openState(privateDir(t))
	if e != nil {
		t.Fatal(e)
	}
	defer state.Close()
	l := newLink(Provider{Kind: "ntfy", URL: srv.URL, Topic: "alerts"})
	act := func(op string) error { return l.action(context.Background(), state, "NAS", op) }
	if act("save") == nil || act("test") != nil || sent.Load() != 0 {
		t.Fatal("setup had side effects")
	}
	l.p.Topic = "other"
	if act("save") == nil {
		t.Fatal("stale test")
	}
	l.p.Topic = "alerts"
	if act("send") != nil || sent.Load() != 1 || act("save") != nil {
		t.Fatal("test delivery")
	}
	l.deliver(context.Background(), "NAS", View{Name: "Data", State: "Critical"}, func() bool { return true })
	if act("disconnect") != nil {
		t.Fatal("disconnect")
	}
	l.deliver(context.Background(), "NAS", View{Name: "Data", State: "Critical"}, func() bool { return true })
	if sent.Load() != 2 {
		t.Fatal(sent.Load())
	}
	for _, u := range []string{"http://example.org", "https://secret@a.example", "file:///etc", "https://a.example?url=private"} {
		l.p.URL = u
		if l.p.Valid() {
			t.Fatal(u)
		}
	}
}
func ioJSON(w http.ResponseWriter, s string) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(s))
}
func TestQ01Q02ReadOnly(t *testing.T) {
	key := filepath.Join(t.TempDir(), "token")
	if e := os.WriteFile(key, []byte("synthetic"), 0600); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "test", Path: "/"})
			w.WriteHeader(204)
		case "/api/v2/app/webapiVersion":
			w.Write([]byte("2.12.0"))
		case "/api/v2/torrents/info":
			ioJSON(w, `[{"name":"Seed","state":"uploading"},{"name":"partial","state":"downloading","amount_left":43,"save_path":"/data/x"},{"name":"changed","state":"pausedDL","amount_left":54,"save_path":"/data-other"}]`)
		case "/api":
			if r.URL.RawQuery != "" || r.PostFormValue("mode") != "queue" || r.PostFormValue("apikey") != "synthetic" {
				t.Error("invalid SAB request")
			}
			ioJSON(w, `{"queue":{"noofslots_total":1,"slots":[{"nzo_id":"abc","filename":"job","status":"Downloading","password":"ignored"}]}}`)
		default:
			t.Error("unexpected endpoint", r.URL.Path)
		}
	}))
	defer srv.Close()
	for _, k := range []string{"qb", "sab"} {
		p := Provider{Kind: k, URL: srv.URL, SecretFile: key, Username: "test", Volume: "v", Prefix: "/data"}
		if !p.Valid() {
			t.Fatal("config")
		}
		l := newLink(p)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		jobs, e := l.check(ctx, "synthetic")
		cancel()
		if e != nil {
			t.Fatal(e)
		}
		if k == "qb" && (len(jobs) != 2 || jobs[0].Need["v"] != 43 || jobs[0].Unknown || !jobs[1].Unknown || jobs[1].Active) {
			t.Fatal(jobs)
		}
		if k == "sab" && (len(jobs) != 1 || !jobs[0].Unknown) {
			t.Fatal(jobs)
		}
	}
}
func TestC01RejectRedirectAndHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/health" {
			http.Redirect(w, r, "/login", 302)
			return
		}
		t.Error("redirect followed")
	}))
	defer server.Close()
	if _, e := newLink(Provider{Kind: "ntfy", URL: server.URL}).check(context.Background(), ""); e == nil {
		t.Fatal("redirect accepted")
	}
}

func TestN02RetryOnlyWhileCurrent(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1)%2 == 1 {
			w.WriteHeader(429)
			return
		}
		ioJSON(w, `{"id":"receipt","event":"message","topic":"alerts"}`)
	}))
	defer srv.Close()
	l := newLink(Provider{Kind: "ntfy", URL: srv.URL, Topic: "alerts"})
	_, fp, _ := l.secret()
	l.saved = fp
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	v := View{Name: "Data", State: "Critical"}
	l.deliverCurrent(ctx, "NAS", v, func() bool { return true }, time.Millisecond)
	if count.Load() != 2 || l.status != "Accepted by server" {
		t.Fatal(count.Load(), l.status)
	}
	l.deliverCurrent(ctx, "NAS", v, func() bool { return count.Load() == 2 }, time.Millisecond)
	if count.Load() != 3 {
		t.Fatal("retried stale alert")
	}
}
