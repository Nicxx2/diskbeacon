//go:build clientlab

package beacon

import (
	"bytes"
	"context"
	"crypto/sha1"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Run only via scripts/clients.py. Both services and the probe share one
// network namespace with no external interfaces. No outside credentials.
func TestA06A07A08Offline(t *testing.T) {
	if os.Getenv("DISKBEACON_ISOLATED") != "yes" {
		t.Fatal("requires offline harness")
	}
	c := Config{Server: "Lab", Volumes: []Volume{testDrive()}, Providers: []Provider{
		{Kind: "qb", Username: "admin", URL: "http://127.0.0.1:9191", SecretFile: "/tmp/qkey", Prefix: "/pool/data", Volume: "pool", BufferGB: 1},
		{Kind: "sab", URL: "http://127.0.0.1:9292", SecretFile: "/tmp/skey", Prefix: "/pool/data", Volume: "pool", BufferGB: 1},
	}}
	split := os.Getenv("DISKBEACON_LAYOUT") == "split"
	for i := range c.Providers {
		c.Providers[i].PrivateRecovery = true
	}
	if split {
		c.Volumes = append(c.Volumes, scratchDrive())
		for i := range c.Providers {
			c.Providers[i].TempVolume = "work"
			c.Providers[i].TempPrefix = "/stage"
		}
	}
	a, e := New(c, privateDir(t), "", "lab")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	fixturePreflight(a)
	ctx := context.Background()
	now := time.Now()
	a.now = func() time.Time { return now }
	tempOnly := false
	sample := func(free uint64) {
		now = now.Add(3 * time.Second)
		if split {
			r := fixtureReading(free)
			r.Pool = "stage"
			a.targets[1].record(now, r, "")
			if tempOnly {
				free = 80
			}
		}
		a.targets[0].record(now, fixtureReading(free), "")
	}
	tick := func(free uint64) {
		t.Helper()
		sample(free)
		if e := a.tick(ctx, ""); e != nil {
			for _, entry := range a.guard.history {
				t.Log(entry.Kind, entry.Action, entry.Before, entry.Result)
			}
			for _, l := range a.links {
				key, _, _ := l.secret()
				v, err := l.observeControl(ctx, key)
				t.Log(l.p.Kind, err, v.Blocked)
				for _, j := range v.Jobs {
					t.Log(j.Name, j.Status, j.Bytes, j.Unknown, j.Eligible)
				}
			}
			t.Fatal("cycle", e, a.guard.current.Load().Message)
		}
	}
	set := func(kind, op string) {
		t.Helper()
		if e := a.control(ctx, controlInput{Kind: kind, Action: op}); e != nil {
			t.Fatal(kind, op, e)
		}
	}
	// A33–A36. Replay the same critical to normal transition with a single
	// writer, both clients, then an indistinguishable second native stop.
	cycle := func(kinds ...string) {
		set("", "disable")
		for _, kind := range kinds {
			set(kind, "managed")
		}
		start := len(a.guard.history)
		tempOnly = split
		for range len(kinds) + 1 {
			tick(5)
		}
		if len(a.guard.held) != len(kinds) || len(a.guard.recovery) != len(kinds) {
			t.Fatal("unverified hold", kinds, len(a.guard.held), len(a.guard.recovery), a.guard.current.Load().Rows)
		}
		tempOnly = false
		tick(80)
		if len(a.guard.history) != start+len(kinds) {
			t.Fatal("early restart")
		}
		for range 5 {
			tick(80)
		}
		if len(a.guard.history) != start+len(kinds)*2 || len(a.guard.held) != 0 {
			t.Fatal("missing automatic recovery", kinds, a.guard.current.Load().Rows)
		}
		for i := range kinds {
			if h := a.guard.history[i]; h.Action != "Auto resume" || h.Result != "Confirmed" {
				t.Fatal("wrong recovery", h.Action, h.Result)
			}
		}
	}
	for _, l := range a.links {
		for _, op := range []string{"test", "save"} {
			if e = l.action(ctx, a.state, c.Server, op); e != nil {
				t.Fatal(l.p.Kind, op, e)
			}
		}
		secret, _, _ := l.secret()
		if _, e = l.observeControl(ctx, secret); e != nil {
			t.Fatal("preflight", l.p.Kind, e)
		}
		if l.p.Kind == "sab" {
			// The first pass ran with only qBittorrent connected. Now use SAB alone.
			set("", "disable")
			if e := a.links[0].action(ctx, a.state, c.Server, "disconnect"); e != nil {
				t.Fatal(e)
			}
		}
		set(l.p.Kind, "automatic")
		if l.p.Kind == "qb" {
			// A complete synthetic file starts seeding with zero peers.
			payload := syntheticTorrent("seed.bin", 1<<20)
			sum := sha1.Sum(make([]byte, 1<<20))
			payload = bytes.Replace(payload, bytes.Repeat([]byte("x"), 20), sum[:], 1)
			seed, e := parseSubmission("qb", "seed.torrent", payload)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = l.submit(ctx, secret, seed); e != nil {
				t.Fatal(e)
			}
			// Waiting a fixed number of seconds races the real initial file check.
			deadline := time.Now().Add(20 * time.Second)
			for {
				v, err := l.observeControl(ctx, secret)
				if err != nil {
					t.Fatal("seed readback", err)
				}
				j, found := v.find(seed.Hash)
				if found && (j.Status == "stalledUP" || j.Status == "uploading") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("seed did not finish checking", j.Status)
				}
				time.Sleep(250 * time.Millisecond)
			}
			big := controlInput{Kind: "qb", Action: "stage", Name: "large.torrent", File: syntheticTorrent("large", 32_000_000_000)}
			if e = a.control(ctx, big); e != nil {
				t.Fatal(e)
			}
		}
		file := controlInput{Kind: l.p.Kind, Action: "stage", Name: "fixture.torrent", File: syntheticTorrent("fixture", 100000000)}
		if l.p.Kind == "sab" {
			file.Name = "lab-sab.nzb"
			file.File = syntheticNZB("lab-sab", 2000000)
		}
		if e = a.control(ctx, file); e != nil {
			t.Fatal("stage", e)
		}
		tick(25)
		tick(25)
		if l.p.Kind == "qb" {
			if len(a.guard.waiting) != 1 || a.guard.waiting[0].Name != "large" {
				t.Fatal("oversized job did not wait", len(a.guard.waiting), a.guard.current.Load().Rows)
			}
			if e = a.control(ctx, controlInput{Action: "cancel", Token: a.guard.waiting[0].Token}); e != nil {
				t.Fatal(e)
			}
		}
		if len(a.guard.waiting) != 0 {
			t.Fatal("not admitted", l.p.Kind, a.guard.current.Load().Rows)
		}
		time.Sleep(1400 * time.Millisecond)
		t.Log(l.p.Kind, "automatic submission and read-back confirmed")
		cycle(l.p.Kind)
		t.Log("A36 sole connected client", l.p.Kind)
		set(l.p.Kind, "automatic")
	}
	for _, op := range []string{"test", "save"} {
		if e = a.links[0].action(ctx, a.state, c.Server, op); e != nil {
			t.Fatal(e)
		}
	}
	set("qb", "automatic")
	tempOnly = split
	tick(5)
	tick(5)
	tick(5)
	if len(a.guard.held) != 2 {
		t.Fatal("expected two confirmed holds", a.guard.current.Load().Rows)
	}
	if split && a.targets[0].view(now).State != "Normal" {
		t.Fatal("expected healthy final drive")
	}
	tempOnly = false
	tick(80)
	tick(80)
	tick(80)
	for range 2 {
		tick(80)
		token := ""
		for _, r := range a.guard.current.Load().Rows {
			if r.CanResume {
				token = r.Token
				break
			}
		}
		if token == "" {
			t.Fatal("manual release unavailable", a.guard.current.Load().Rows)
		}
		if e = a.control(ctx, controlInput{Action: "resume", Token: token}); e != nil {
			t.Fatal("release", e)
		}
	}
	// Six original actions and two additional pause/resume pairs with a single endpoint.
	if len(a.guard.held) != 0 || len(a.guard.history) != 10 {
		t.Fatal("unexpected action count")
	}
	for _, h := range a.guard.history {
		if h.Result != "Confirmed" {
			t.Fatal("unconfirmed action")
		}
	}
	t.Log("combined critical holds, stable recovery and individually confirmed restarts passed")
	cycle("qb")
	cycle("sab")
	cycle("qb", "sab")
	for _, l := range a.links {
		set("", "disable")
		set(l.p.Kind, "managed")
		tick(5)
		tick(5)
		if len(a.guard.recovery) != 1 {
			t.Fatal("missing private hold", l.p.Kind)
		}
		var held remoteJob
		for _, r := range a.guard.current.Load().Rows {
			if r.AutoResume {
				held = r.job
			}
		}
		other := newLink(l.p)
		key, _, _ := other.secret()
		if _, err := other.observeControl(ctx, key); err != nil {
			t.Fatal(err)
		}
		if err := other.toggle(ctx, key, held.ID, false); err != nil {
			t.Fatal("second manual stop", err)
		}
		stopped, err := other.confirm(ctx, key, held.ID, held.Stamp, false)
		other.client.CloseIdleConnections()
		if err != nil || stopped != held {
			t.Fatal("second stop changed evidence", err, stopped, held)
		}
		count := len(a.guard.history)
		for range 5 {
			tick(80)
		}
		if len(a.guard.recovery) != 0 || len(a.guard.history) != count || len(a.guard.held) != 1 {
			t.Fatal("manual pause overridden")
		}
		// Isolated fixture reset by explicit action only.
		for _, r := range a.guard.current.Load().Rows {
			if r.CanResume {
				if err := a.control(ctx, controlInput{Action: "resume", Token: r.Token}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if len(a.guard.held) != 0 {
			t.Fatal("fixture reset failed")
		}
	}
	t.Log("A36 private recovery and repeated native pauses verified")
	// Verify independent holds while the other endpoint remains observation-only.
	for _, k := range []string{"qb", "sab"} {
		set("", "disable")
		set(k, "pause")
		tick(5)
		if a.guard.history[0].Action != "Pause" || a.guard.history[0].Kind != k {
			t.Fatal("wrong client targeted", k, a.guard.current.Load().Rows)
		}
	}
	qkey, _, _ := a.links[0].secret()
	snapshot, e := a.links[0].observeControl(ctx, qkey)
	if e != nil {
		t.Fatal(e)
	}
	seeding := false
	for _, j := range snapshot.Jobs {
		if j.Name == "seed.bin" && (j.Status == "stalledUP" || j.Status == "uploading") {
			seeding = true
		}
	}
	if !seeding {
		t.Fatal("seeding interrupted", snapshot.Jobs)
	}
	t.Log("independent pause-only modes and protection of a real seeder passed")

	// Leave the two jobs paused in their clients. Drop the old session's
	// authority and stage work for both clients during a low-space event.
	set("", "disable")
	set("qb", "automatic")
	set("sab", "automatic")
	prior := len(a.guard.history)
	for _, f := range []controlInput{
		{Kind: "qb", Action: "stage", Name: "oversize.torrent", File: syntheticTorrent("oversize", 32_000_000_000)},
		{Kind: "sab", Action: "stage", Name: "next-sab.nzb", File: syntheticNZB("next-sab", 3_000_000)},
		{Kind: "qb", Action: "stage", Name: "next-qb.torrent", File: syntheticTorrent("next-qb", 90_000_000)},
	} {
		if err := a.control(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	tick(5)
	tick(25)
	tick(25)
	if len(a.guard.stable) != 2 {
		t.Fatal("expected a pending fit on each side", a.guard.current.Load().Rows)
	}
	now = now.Add(3 * time.Second)
	a.targets[0].record(now, Reading{}, "Simulated missing mount")
	if err := a.tick(ctx, ""); err != nil && err != noSnapshot {
		t.Fatal(err)
	}
	if len(a.guard.stable) != 0 || len(a.guard.history) != prior {
		t.Fatal("acted on a missing drive")
	}
	tick(25)
	tick(25)
	if len(a.guard.stable) != 2 {
		t.Fatal("expected fresh dwell after return", a.guard.current.Load().Rows)
	}
	// Remove each lab-only credential in turn. Its healthy peer must
	// not submit work based on the last known shared budget.
	for _, l := range a.links {
		path := l.p.SecretFile
		if err := os.Rename(path, path+".offline"); err != nil {
			t.Fatal(err)
		}
		sample(25)
		err := a.tick(ctx, "")
		if e := os.Rename(path+".offline", path); e != nil {
			t.Fatal(e)
		}
		if err == nil || len(a.guard.stable) != 0 || len(a.guard.history) != prior {
			t.Fatal("unverified peer did not block both queues", l.p.Kind)
		}
		tick(25)
		if len(a.guard.history) != prior || len(a.guard.stable) != 2 {
			t.Fatal("skipped fresh dwell")
		}
	}
	for i, kind := range []string{"sab", "qb"} {
		tick(25)
		last := a.guard.history[0]
		if len(a.guard.history) != prior+i+1 || last.Action != "Submit" || last.Kind != kind || last.Result != "Confirmed" {
			t.Fatal("expected one submission", kind, last.Action, last.Kind, a.guard.current.Load().Rows)
		}
		time.Sleep(1200 * time.Millisecond)
	}
	tick(25)
	if len(a.guard.history) != prior+2 || len(a.guard.waiting) != 1 || a.guard.waiting[0].Name != "oversize" {
		t.Fatal("unexpected admission or restart")
	}
	for _, l := range a.links {
		key, _, _ := l.secret()
		view, err := l.observeControl(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		var paused, active int
		for _, j := range view.Jobs {
			if j.Paused {
				paused++
			}
			if j.Active {
				if split && (j.Unknown || j.TempBytes == 0 || j.FinalBytes == 0) {
					t.Fatal("lost split destination", l.p.Kind)
				}
				active++
			}
		}
		if paused != 1 || active != 1 {
			t.Fatal("prior pause or new submission lost", l.p.Kind, view.Jobs)
		}
	}
	t.Log("paired intake across missing storage and unavailable credentials passed, previous pauses preserved")
	// The driver restarts real processes in place with their own queue state.
	handshake := func(action, kind string) {
		fmt.Println(action, kind)
		for range 600 {
			if _, err := os.Stat("/tmp/" + action + "-" + kind); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("restart timed out", kind)
	}
	for _, kind := range []string{"sab", "qb"} {
		handshake("stop", kind)
		sample(5)
		if a.tick(ctx, "") == nil || len(a.guard.history) != prior+2 || len(a.guard.stable) != 0 {
			t.Fatal("command issued during shared outage", kind)
		}
		handshake("start", kind)
		now = now.Add(65 * time.Second)
		if kind == "qb" {
			// A temporary password changes on restart. Never reauthenticate
			// against this endpoint without a deliberate new test and save.
			sample(25)
			if a.tick(ctx, "") == nil {
				t.Fatal("rotated password implicitly trusted")
			}
			set("", "disable")
			for _, op := range []string{"test", "save"} {
				if err := a.links[0].action(ctx, a.state, c.Server, op); err != nil {
					t.Fatal("reverify", err)
				}
			}
			set("qb", "preview")
			set("sab", "preview")
		}
		tick(25)
		tick(25)
		if len(a.guard.history) != prior+2 {
			t.Fatal("repeated a previous action", kind)
		}
		for _, l := range a.links {
			key, _, _ := l.secret()
			view, err := l.observeControl(ctx, key)
			if err != nil {
				t.Fatal("post-restart read", err)
			}
			var paused bool
			for _, j := range view.Jobs {
				if (j.Name == "fixture" || j.Name == "lab-sab") && j.Paused {
					paused = true
				}
			}
			if !paused {
				for _, j := range view.Jobs {
					t.Log("early after restart", l.p.Kind, j.Name, j.Status)
				}
				t.Log("waiting for paused fixture to be restored", l.p.Kind)
				for i := 0; i < 20 && !paused; i++ {
					time.Sleep(400 * time.Millisecond)
					view, err = l.observeControl(ctx, key)
					if err != nil {
						t.Fatal(err)
					}
					for _, j := range view.Jobs {
						if (j.Name == "fixture" || j.Name == "lab-sab") && j.Paused {
							paused = true
						}
					}
				}
				if !paused {
					for _, j := range view.Jobs {
						t.Log("final after restart", l.p.Kind, j.Name, j.Status)
					}
					t.Fatal("prior pause missing", l.p.Kind)
				}
			}
		}
		t.Log("real client restart without replay", kind)
	}
	// Only this disposable harness changes native processing preferences.
	// No network access, articles or actual unpack. Verify each queue response.
	sab := a.links[1]
	skey, _, _ := sab.secret()
	baseline, err := sab.observeControl(ctx, skey)
	if err != nil {
		t.Fatal(err)
	}
	var native remoteJob
	for _, j := range baseline.Jobs {
		if j.Name == "next-sab" {
			native = j
		}
	}
	if native.ID == "" || native.Unknown || !native.Active || native.ProcessingMode != "0" {
		t.Fatal("missing native fixture", baseline)
	}
	bounded := sab.p
	bounded.RepairGB, bounded.UnpackGB = 2, 4
	probe := newLink(bounded)
	for _, mode := range []string{"1", "2", "3"} {
		var changed struct{ Status bool }
		err = sab.sab(ctx, skey, url.Values{"mode": {"change_opts"}, "value": {native.ID}, "value2": {mode}}, &changed)
		if err != nil || !changed.Status {
			t.Fatal("fixture setup", mode, err)
		}
		for _, link := range []*link{sab, probe} {
			v, err := link.observeControl(ctx, skey)
			j, found := v.find(native.ID)
			if err != nil || !found || j.ProcessingMode != mode {
				t.Fatal("processing mode readback", mode, err)
			}
			if link == sab || mode == "3" {
				if !j.Unknown {
					t.Fatal("unbounded job admitted", mode)
				}
				continue
			}
			extra := uint64(0)
			if mode == "2" {
				extra = 4 * GB
			}
			if j.Unknown || j.TempBytes != native.TempBytes+2*GB || j.FinalBytes != native.FinalBytes+extra {
				t.Fatal("processing estimates", mode, j)
			}
		}
	}
	t.Log("verified native repair and unpack estimates and unknown processing fallback")
	t.Run("A29ExclusionCleanup", func(t *testing.T) {
		set("", "disable")
		// Include every job, even seeders and manually paused items that
		// never appear in the decision list.
		jobs := func() map[string]bool {
			t.Helper()
			result := map[string]bool{}
			for _, l := range a.links {
				key, fp, err := l.secret()
				if err != nil || fp != l.saved {
					t.Fatal("lost verified client")
				}
				view, err := l.observeControl(ctx, key)
				if err != nil || len(view.Jobs) < 2 {
					t.Fatal("incomplete test queue", l.p.Kind, err)
				}
				for _, j := range view.Jobs {
					token := remoteToken(controlSource{Kind: l.p.Kind, Client: fp}, j)
					result[token] = j.Paused
				}
			}
			return result
		}
		before := jobs()
		for token := range before {
			a.guard.excluded[token] = true
		}
		seedExclusions(t, a, 4096-len(a.guard.excluded))
		if err := a.control(ctx, controlInput{Action: "prune"}); err != nil {
			t.Fatal("cleanup failed", err)
		}
		after := jobs()
		if len(before) != len(after) || len(a.guard.excluded) != len(before) || len(a.guard.mode) != 0 {
			t.Fatal("unexpected exclusion or queue size")
		}
		for token, paused := range before {
			if current, ok := after[token]; !ok || current != paused || !a.guard.excluded[token] {
				t.Fatal("job changed or exclusion lost")
			}
		}
	})
}

// A44 exercises the same settings API as the website, against both pinned
// clients. Their private namespace has only loopback, so substitute only
// the last dial, as in the portable web tests. No host port is opened.
func TestA44WebOffline(t *testing.T) {
	if os.Getenv("DISKBEACON_ISOLATED") != "yes" {
		t.Fatal("requires offline harness")
	}
	dir := privateDir(t)
	cfg := Config{Server: "Lab", Volumes: []Volume{testDrive()}}
	split := os.Getenv("DISKBEACON_LAYOUT") == "split"
	if split {
		cfg.Volumes = append(cfg.Volumes, scratchDrive())
	}
	a, e := New(cfg, dir, "", "lab")
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.web.dial = func(ctx context.Context, n, addr string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(addr)
		if err != nil || port != "9191" && port != "9292" {
			return nil, addressError
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:"+port)
	}
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	lab := connectionLab{app: a}
	for _, kind := range []string{"qb", "sab"} {
		fields := connectionFields{Volume: "pool", Prefix: "/pool/data", BufferGB: 1}
		if split {
			fields.TempVolume = "work"
			fields.TempPrefix = "/stage"
		}
		port, key := "9292", "/tmp/skey"
		if kind == "qb" {
			port, key, fields.Username = "9191", "/tmp/qkey", "admin"
		}
		b, e := readLocal(key, 4096, true)
		if e != nil {
			t.Fatal("fixture credential")
		}
		fields.URL = "http://[fd00::7]:" + port
		lab.credential = strings.TrimSpace(string(b))
		rev := lab.call(t, connectionRequest{Kind: kind, Action: "open"}, 200).Revision
		trial := lab.call(t, connectionRequest{Kind: kind, Action: "test", Revision: rev, Fields: &fields, Secret: strings.TrimSpace(string(b))}, 200)
		if trial.Ticket == "" {
			t.Fatal(kind, "website check failed")
		}
		lab.call(t, connectionRequest{Kind: kind, Action: "save", Revision: rev, Ticket: trial.Ticket}, 200)
		edit := lab.clientEdit(t, kind)
		if edit.Fields.TempVolume != fields.TempVolume || edit.Fields.TempPrefix != fields.TempPrefix {
			t.Fatal("missing staging settings")
		}
		edit.Fields.BufferGB = 2
		lab.call(t, lab.checkedEdit(t, edit), 200)
		if a.web.current()[kind].spec.Fields.BufferGB != 2 {
			t.Fatal("buffer edit lost")
		}
		for _, link := range a.allLinks() {
			link.refresh(context.Background())
			if link.status != "Monitor only" {
				t.Fatal("live monitoring failed")
			}
		}
	}
	if len(a.dashboard().Connections) != 2 || len(a.guard.mode) != 0 {
		t.Fatal("web approval enabled commands")
	}
	for _, kind := range []string{"qb", "sab"} {
		c := a.web.current()[kind]
		lab.call(t, connectionRequest{Kind: kind, Action: "disconnect", Revision: c.revision}, 200)
		for _, link := range a.allLinks() {
			link.refresh(context.Background())
			if link.status != "Monitor only" {
				t.Fatal("peer setup lost")
			}
		}
	}
	if len(a.allLinks()) != 0 {
		t.Fatal("disconnect failed")
	}
}
