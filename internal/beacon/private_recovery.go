package beacon

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PrivateRecovery requires an administrator-provisioned, isolated network
// namespace and headless clients with no other control path. These checks are
// additional vetoes, never a way to infer ownership on a normal shared API.
func privatePort(p Provider) string {
	u, err := url.Parse(p.URL)
	if err != nil || p.BufferGB == 0 || p.Kind != "qb" && p.Kind != "sab" {
		return ""
	}
	n, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || n < 1024 || p.URL != "http://127.0.0.1:"+strconv.FormatUint(n, 10) {
		return ""
	}
	return u.Port()
}

func queueMode(mode string) bool { return mode == "automatic" || mode == "managed" }

// Account only successful direct IPv4 dials to the configured private APIs.
// A new connection from an outside tool (including a second, identical pause)
// changes the kernel count even if it is gone by the next poll.
type privateAccess struct {
	mu     sync.Mutex
	opened uint64
	local  map[string]*privateConn
}
type privateConn struct {
	net.Conn
	owner *privateAccess
	pair  string
}

func (c *privateConn) Close() error {
	err := c.Conn.Close()
	c.owner.mu.Lock()
	if c.owner.local[c.pair] == c {
		delete(c.owner.local, c.pair)
	}
	c.owner.mu.Unlock()
	return err
}
func (g *controller) link(p Provider) *link {
	l := newLink(p)
	if !p.PrivateRecovery {
		return l
	}
	a := &g.access
	port := privatePort(p)
	l.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if port == "" || addr != "127.0.0.1:"+port {
			return nil, notReady
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		d := net.Dialer{Timeout: time.Second}
		conn, err := d.DialContext(ctx, "tcp4", addr)
		if err != nil {
			return nil, err
		}
		if a.local == nil {
			a.local = make(map[string]*privateConn)
		}
		c := &privateConn{Conn: conn, owner: a, pair: port + "/" + conn.LocalAddr().String()}
		a.local[c.pair] = c
		a.opened++
		return c, nil
	}
	return l
}

func passiveCount(r io.Reader) (uint64, bool) {
	s := bufio.NewScanner(r)
	for s.Scan() {
		labels := strings.Fields(s.Text())
		if len(labels) < 2 || labels[0] != "Tcp:" {
			continue
		}
		if !s.Scan() {
			break
		}
		values := strings.Fields(s.Text())
		if len(values) != len(labels) || values[0] != "Tcp:" {
			break
		}
		for i, key := range labels {
			if key == "PassiveOpens" {
				n, e := strconv.ParseUint(values[i], 10, 64)
				return n, e == nil
			}
		}
		break
	}
	return 0, false
}

type accessStamp struct {
	listener string
	outside  uint64
}

// Inspect only socket metadata. Reject wildcard binds, additional listeners,
// clients already connected at the start of the hold, and partial reads.
func (a *privateAccess) socketTable(r io.Reader, port string, v6 bool) (string, bool) {
	limit := &io.LimitedReader{R: r, N: 2 << 20}
	scan := bufio.NewScanner(limit)
	if !scan.Scan() || !strings.Contains(scan.Text(), "local_address") {
		return "", false
	}
	listener := ""
	for scan.Scan() {
		cols := strings.Fields(scan.Text())
		if len(cols) < 10 {
			return "", false
		}
		addr, hex, ok := strings.Cut(cols[1], ":")
		num, err := strconv.ParseUint(hex, 16, 16)
		if !ok || err != nil {
			return "", false
		}
		if strconv.FormatUint(num, 10) != port {
			continue
		}
		switch cols[3] {
		case "0A":
			if v6 || listener != "" || addr != "0100007F" || cols[9] == "0" {
				return "", false
			}
			listener = cols[9]
		case "06", "07": // TIME_WAIT and CLOSE cannot carry another request.
		case "01":
			peer, p, found := strings.Cut(cols[2], ":")
			n, err := strconv.ParseUint(p, 16, 16)
			if v6 || addr != "0100007F" || !found || peer != "0100007F" || err != nil || a.local[port+"/127.0.0.1:"+strconv.FormatUint(n, 10)] == nil {
				return "", false
			}
		default:
			return "", false
		}
	}
	return listener, scan.Err() == nil && limit.N > 0
}

func (a *privateAccess) stamp(p Provider) (accessStamp, bool) {
	port := privatePort(p)
	if !p.PrivateRecovery || port == "" {
		return accessStamp{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	read := func() (uint64, bool) {
		f, e := os.Open("/proc/net/snmp")
		if e != nil {
			return 0, false
		}
		defer f.Close()
		return passiveCount(io.LimitReader(f, 65536))
	}
	start, ok := read()
	if !ok || start < a.opened {
		return accessStamp{}, false
	}
	mark := accessStamp{outside: start - a.opened}
	for _, name := range []string{"tcp", "tcp6"} {
		f, e := os.Open("/proc/net/" + name)
		if e != nil {
			return accessStamp{}, false
		}
		id, valid := a.socketTable(f, port, name == "tcp6")
		f.Close()
		if !valid || name == "tcp" && id == "" {
			return accessStamp{}, false
		}
		if name == "tcp" {
			mark.listener = id
		}
	}
	last, ok := read()
	return mark, ok && start == last
}

// A lease lives only in this process, for one uninterrupted hold. It never
// enters the action journal, a receipt, a backup or a browser response.
type recoveryLease struct {
	mark                  accessStamp
	kind, route, revision string
	paused                remoteJob
}

func (s controlSource) recoveryRevision(p Provider) string {
	var work mountBinding
	if s.Temp != nil {
		work = s.Temp.binding
	}
	return digest(s.revision(p), s.Drive.binding, work)
}

func (g *controller) mayRecover(s controlSource, r protectionRow) bool {
	lease, ok := g.recovery[r.Token]
	if !ok {
		return false
	}
	l := g.clients[s.Kind]
	return s.Mode == "managed" && l != nil && l.p.PrivateRecovery && lease.kind == s.Kind &&
		lease.route == r.route && lease.revision == s.recoveryRevision(l.p) && r.job == lease.paused &&
		r.job.Paused && !r.job.Active && !r.job.Unknown && r.job.Eligible &&
		!s.Offline && !s.Queue.Blocked && !s.Queue.IncompleteIdentity && !g.excluded[r.Token] &&
		g.held[r.Token] == s.Kind && len(g.excluded) < exclusionLimit
}

func (g *controller) sameAccess(s controlSource, r protectionRow) bool {
	if !g.mayRecover(s, r) {
		return false
	}
	stamp, ok := g.access.stamp(g.clients[s.Kind].p)
	return ok && stamp == g.recovery[r.Token].mark
}

func (g *controller) checkAccess(sources []controlSource) {
	if len(g.recovery) == 0 {
		return
	}
	for _, s := range sources {
		var mark accessStamp
		checked, valid := false, false
		for token, lease := range g.recovery {
			if s.Kind != lease.kind {
				continue
			}
			if !checked {
				checked = true
				if l := g.clients[s.Kind]; l != nil && !s.Offline && !s.Queue.Blocked && !s.Queue.IncompleteIdentity {
					mark, valid = g.access.stamp(l.p)
				}
			}
			if !valid || mark != lease.mark {
				delete(g.recovery, token)
			}
		}
	}
}

// The service listener is separate from the private client listeners. Count
// each accepted dashboard / health-check connection once, never HTTP requests
// or an address supplied by a browser. Other ingress remains unexplained.
func (a *App) dashboardConnection(c net.Conn, state http.ConnState) {
	if a.guard == nil || state != http.StateNew {
		return
	}
	if _, ok := c.(*net.TCPConn); !ok {
		return
	}
	access := &a.guard.access
	access.mu.Lock()
	access.opened++
	access.mu.Unlock()
}

// TrackPrivateAccess attaches the TCP accounting only to the actual
// DiskBeacon listener and only for the opt-in deployment.
func (a *App) TrackPrivateAccess(server *http.Server) {
	for _, p := range a.cfg.Providers {
		if p.PrivateRecovery {
			server.ConnState = a.dashboardConnection
			return
		}
	}
}
