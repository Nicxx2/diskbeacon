package beacon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Only the isolated reader has the mounts. Its socket lives in a separate
// owner-only volume, read-only on the web side. One bounded request per socket.
const readerSocket = "/data/state/capacity.sock"
const appSocket = "/reader/state/capacity.sock"
const hostScope = "host-inventory"
const replyLimit = 128 << 10

func (r *hostReader) handle(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	var first [1]byte
	if _, e := io.ReadFull(c, first[:]); e != nil {
		return
	}
	if first[0] == '@' {
		r.handleFolders(c)
		return
	}
	tail, err := io.ReadAll(io.LimitReader(c, 64))
	b := append(first[:], tail...)
	if err != nil || len(b) > 64 {
		return
	}
	if string(b) == "ping" {
		c.Write([]byte("ready"))
		return
	}
	out, err := r.answer(string(b))
	if err == nil {
		json.NewEncoder(c).Encode(out)
	}
}

func serveReader(ctx context.Context, path string, r *hostReader) error {
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil || !dir.IsDir() || dir.Mode().Perm()&0077 != 0 {
		return noInventory
	}
	if fi, e := os.Lstat(path); e == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return noInventory
		}
		// Only clear our socket after the kernel confirms there is no listener.
		conn, dialErr := net.DialTimeout("unix", path, time.Second)
		if dialErr == nil {
			conn.Close()
			return noInventory
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) || os.Remove(path) != nil {
			return noInventory
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return noInventory
	}
	defer ln.Close()
	if os.Chmod(path, 0600) != nil {
		return noInventory
	}
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()
	active := make(chan struct{}, 72)
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return noInventory
		}
		select {
		case active <- struct{}{}:
			go func() { defer func() { <-active }(); r.handle(c) }()
		default:
			c.Close()
		}
	}
}

func ServeHostReader(ctx context.Context, refresh, insights, system bool) error {
	nonce := randomID()
	r := &hostReader{system: system, insights: insights, tables: readerTables, probe: func(e hostEntry) (hostResult, error) { return hostProbe(nonce, e) }}
	if refresh {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		r.refresh = &mountRefresh{ctx: ctx, stop: cancel, path: filepath.Join(filepath.Dir(readerSocket), "refresh.json"), started: time.Now()}
	}
	return serveReader(ctx, readerSocket, r)
}

func readerCall(path, id string) (hostResult, error) {
	var empty hostResult
	c, err := net.DialTimeout("unix", path, 300*time.Millisecond)
	if err != nil {
		return empty, noInventory
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2500 * time.Millisecond))
	if _, err = c.Write([]byte(id)); err != nil || c.(*net.UnixConn).CloseWrite() != nil {
		return empty, noInventory
	}
	body, err := io.ReadAll(io.LimitReader(c, replyLimit+1))
	if err != nil || len(body) > replyLimit {
		return empty, noInventory
	}
	if id == "ping" && string(body) == "ready" {
		return empty, nil
	}
	return validatedHostReply(id, body)
}
func ReaderHealthy() bool { _, err := readerCall(readerSocket, "ping"); return err == nil }

func validatedHostReply(id string, body []byte) (hostResult, error) {
	var out, empty hostResult
	if len(body) > replyLimit || decode(body, &out) != nil {
		return empty, noInventory
	}
	// Both ends run the same binary. Require the exact wire shape so absent
	// or null safety fields cannot silently turn into usable zero values.
	canonical, err := json.Marshal(out)
	if err != nil || !bytes.Equal(canonical, bytes.TrimSpace(body)) {
		return empty, noInventory
	}
	if out.Origin != "" && (!validDigest(out.Origin) || id == "list" || id == "verify") {
		return empty, noInventory
	}
	if id == "list" || id == "verify" {
		if out.Seal != "" || out.Items == nil || len(out.Items) > 64 || !out.validScopes() || out.Sample != nil || out.Proof != "" || out.Instance != "" {
			return empty, noInventory
		}
		names, ids := map[string]bool{}, map[string]bool{}
		for _, v := range out.Items {
			if !validDigest(v.Token) || names[v.Name] || ids[v.Token] || !filepath.IsLocal(v.Name) || v.Name == "." ||
				!safeMountName(v.Name) || filepath.Clean(v.Name) != v.Name || !(mountRow{kind: v.Filesystem, root: "/"}).eligible() {
				return empty, noInventory
			}
			names[v.Name], ids[v.Token] = true, true
		}
	} else {
		c := out.Sample
		if out.Seal != "" && !validDigest(out.Seal) || !validDigest(id) || c == nil || out.Scopes != nil || out.SystemIssue != "" || out.Truncated || out.Items != nil || out.System != "" || out.Insights || out.Refreshing || out.Limited || !validDigest(out.Proof) || !validDigest(out.Instance) ||
			c.Total == 0 || c.Used > c.Total || c.Available > c.Total-c.Used || c.Reserved != c.Total-c.Used-c.Available || c.FreeInodes > c.Inodes {
			return empty, noInventory
		}
	}
	return out, nil
}

// Host mode owns an independent selection book. Even a crafted name can
// never become a local file lookup, folder scan or download destination.
func NewHost(dir, version, verifier string) (*App, error) {
	if dir == "" || verifier != "" && !validDigest(verifier) {
		return nil, noInventory
	}
	a, err := New(Config{Server: "Home NAS"}, dir, "", version)
	if err != nil {
		return nil, err
	}
	if a.sessions.admin == nil {
		a.setupVerifier = verifier
	}
	if err = a.attachHost(appSocket); err != nil {
		a.Close()
		return nil, err
	}
	return a, nil
}
func (a *App) attachHost(path string) error {
	d := newDiscovery(hostScope, nil)
	d.view.Host = true
	d.reader = path
	fetch := func(id string) ([]location, hostResult, error) {
		result, err := readerCall(path, id)
		if err != nil {
			return nil, hostResult{}, noInventory
		}
		items := make([]location, 0, len(result.Items))
		for _, v := range result.Items {
			id := v.Token
			if v.Locked {
				id = "locked:" + id
			}
			items = append(items, location{v.Name, v.Filesystem, id})
		}
		return items, result, nil
	}
	d.inventory = func() ([]location, hostResult, error) { return fetch("list") }
	d.read = func() ([]location, bool, error) {
		items, result, err := fetch("verify")
		return items, result.Limited, err
	}
	m, err := newDriveManager(a, hostScope)
	if err != nil {
		return err
	}
	m.reader = path
	d.recheck = m.wakeChanged
	m.inspectItem = func(item location) (Reading, string, string) {
		if !validDigest(item.ref) {
			return Reading{}, "", verifyDrive
		}
		out, err := readerCall(path, item.ref)
		if err != nil {
			return Reading{}, "", "Drive check failed. Refresh storage and check access."
		}
		return Reading{Capacity: *out.Sample, Identity: item.ref + "/host", rootProof: out.Proof, seal: out.Seal, origin: out.Origin}, out.Instance, ""
	}
	a.discovery, a.drives = d, m
	return nil
}
func needsAccess(v location) bool { return strings.HasPrefix(v.ref, "locked:") }
