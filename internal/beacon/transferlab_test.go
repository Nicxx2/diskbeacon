//go:build transferlab

package beacon

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// This probe runs only inside the temporary transfer lab. All paths, ports,
// credentials, fixture controls and payloads are confined to its namespace.
const feed = "/tmp/feeds/"

type transferLab struct {
	*testing.T
	*App
	split     bool
	sustained bool
	outage    atomic.Bool
	clients   map[string]*link
	keys      map[string]string
}

func (l *transferLab) check(err error) {
	l.Helper()
	if err != nil {
		l.Fatal(err)
	}
}

func newTransferLab(t *testing.T, qb, sab bool) *transferLab {
	t.Helper()
	l := &transferLab{T: t, split: os.Getenv("DISKBEACON_LAYOUT") == "split", clients: map[string]*link{}, keys: map[string]string{}}
	l.sustained = os.Getenv("DISKBEACON_SUSTAINED") == "yes"
	r := Rules{Unit: "GB", Critical: 1, Warning: 2, Recovery: 3, Interval: 5, Dwell: 1}
	c := Config{Server: "Transfer lab", Volumes: []Volume{{ID: "final", Name: "Final", Path: "/pool", Marker: "marker", RequireMount: true, Rules: &r}}}
	if l.split {
		c.Volumes = append(c.Volumes, Volume{ID: "work", Name: "Working", Path: "/stage", Marker: "marker", RequireMount: true, Rules: &r})
	}
	if qb {
		c.Providers = append(c.Providers, Provider{Kind: "qb", Username: "admin", URL: "http://127.0.0.1:9191", SecretFile: "/tmp/qkey"})
	}
	if sab {
		c.Providers = append(c.Providers, Provider{Kind: "sab", URL: "http://127.0.0.1:9292", SecretFile: "/tmp/skey", RepairGB: 1, UnpackGB: 1})
	}
	for i := range c.Providers {
		p := &c.Providers[i]
		p.PrivateRecovery = !l.sustained
		p.Volume, p.Prefix, p.BufferGB = "final", "/pool/data", 3
		if l.split {
			p.TempVolume, p.TempPrefix, p.BufferGB = "work", "/stage", 4
		}
		if l.sustained {
			// Reserve room for the larger test data while preserving the
			// same byte limits on the disposable filesystems.
			p.BufferGB--
		}
	}
	a, err := New(c, privateDir(t), "", "lab")
	l.check(err)
	l.App = a
	t.Cleanup(func() {
		a.Close()
		for _, c := range a.links {
			c.client.CloseIdleConnections()
		}
		for _, c := range a.guard.clients {
			c.client.CloseIdleConnections()
		}
	})
	// Manually step the controller with real time, the actual filesystem
	// sampler, and single-flight workers for its pre-dispatch refresh.
	read := func(v Volume) (Reading, string) {
		if l.outage.Load() && v.ID == a.targets[len(a.targets)-1].v.ID {
			return Reading{}, "Injected sampler outage"
		}
		return Sample(v)
	}
	for _, x := range a.targets {
		a.wg.Go(func() { x.loop(a.ctx, read, a.now, 3*time.Second, func(View) {}) })
	}
	for _, client := range a.links {
		k := client.p.Kind
		for _, op := range []string{"test", "save"} {
			l.check(client.action(a.ctx, a.state, c.Server, op))
		}
		key, _, err := client.secret()
		l.check(err)
		l.keys[k], l.clients[k] = key, client
		l.check(a.control(a.ctx, controlInput{Kind: k, Action: "automatic"}))
	}
	for _, x := range a.targets {
		deadline := time.Now().Add(3 * time.Second)
		for x.view(time.Now()).Checked.IsZero() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if v := x.view(time.Now()); v.State != "Normal" || v.Total < 6*GB || v.Total > 7*GB {
			t.Fatal("expected marked lab tmpfs", v.State, v.Reason, v.Total)
		}
	}
	if l.split && a.targets[0].view(a.now()).Pool == a.targets[1].view(a.now()).Pool {
		t.Fatal("lab locations aliased")
	}
	return l
}

func (l *transferLab) refresh() {
	l.Helper()
	for _, x := range l.targets {
		s := controlSource{Drive: x.view(l.now())}
		if !l.refreshPool(l.ctx, []controlSource{s}, s.Drive.Pool) {
			l.Fatal("fresh reading unavailable")
		}
	}
}
func (l *transferLab) tick() {
	l.Helper()
	l.refresh()
	l.check(l.App.tick(l.ctx, ""))
}
func (l *transferLab) observe(k string) clientView {
	l.Helper()
	v, err := l.clients[k].observeControl(l.ctx, l.keys[k])
	l.check(err)
	return v
}

func (l *transferLab) stage(k, name string) remoteJob {
	l.Helper()
	ext := ".torrent"
	if k == "sab" {
		ext = ".nzb"
	}
	data, err := os.ReadFile(feed + name + ext)
	l.check(err)
	before := len(l.guard.history)
	l.check(l.control(l.ctx, controlInput{Kind: k, Action: "stage", Name: name + ext, File: data}))
	// A completed history item can still have a live SAB post-processor.
	// Keep every safety check active during this handoff. The full dwell
	// below starts only with the first unblocked observation.
	until := time.Now().Add(5 * time.Second)
	for {
		l.tick()
		if len(l.guard.history) != before {
			l.Fatal("skipped dwell")
		}
		view := l.guard.current.Load()
		if view.Message != processingWait {
			if len(l.guard.waiting) != 1 || l.guard.stable[l.guard.waiting[0].Token].since.IsZero() {
				l.Fatal("missing initial fit observation", view.Message, view.Rows)
			}
			break
		}
		if l.clients["sab"] == nil || len(l.guard.stable) != 0 || !time.Now().Before(until) {
			l.Fatal("unexpected or prolonged processing barrier")
		}
		l.Log("previous processor still reported, no admission or dwell credit")
		time.Sleep(150 * time.Millisecond)
	}
	time.Sleep(1100 * time.Millisecond)
	l.tick()
	if len(l.guard.history) != before+1 || l.guard.history[0].Result != "Confirmed" || l.guard.history[0].Action != "Submit" {
		l.Fatal("admission failed", l.guard.current.Load().Rows)
	}
	for _, j := range l.observe(k).Jobs {
		if j.Name == name && j.Active && !j.Unknown {
			return j
		}
	}
	l.Fatal("submitted item not visible", k, name)
	return remoteJob{}
}

func (l *transferLab) enableProcessing(j remoteJob) {
	// Simulate an existing native job with repair + extract. The application
	// itself must never set this on new submissions or edit existing options.
	if j.ProcessingMode != "0" {
		l.Fatal("automatic NZB requested processing")
	}
	mode, extra := "2", 2*GB
	if j.Name == "paronly" {
		mode, extra = "1", GB
	}
	var reply struct{ Status bool }
	l.check(l.clients["sab"].sab(l.ctx, l.keys["sab"], url.Values{"mode": {"change_opts"}, "value": {j.ID}, "value2": {mode}}, &reply))
	next, ok := l.observe("sab").find(j.ID)
	if !reply.Status || !ok || next.Unknown || next.ProcessingMode != mode || next.Bytes != j.Bytes+extra {
		l.Fatal("missing processing reserves", j.Bytes, next.Bytes, next.Status)
	}
}

func (l *transferLab) compete(j remoteJob) {
	// Consume a bounded amount of real working budget on the disposable
	// destination. Never fill a host device or fabricate a free-space sample.
	file, err := os.CreateTemp("/pool", "competing-")
	l.check(err)
	defer file.Close()
	l.check(os.Remove(file.Name()))
	l.check(unix.Fallocate(int(file.Fd()), 0, 0, 128<<20))
	before := len(l.guard.history)
	l.tick()
	if len(l.guard.history) != before+1 || l.guard.history[0].Kind != "sab" || l.guard.history[0].Action != "Pause" || l.guard.history[0].Result != "Confirmed" {
		l.Fatal("missing selective hold", l.guard.current.Load().Rows)
	}
	token := l.guard.history[0].Token
	l.check(file.Close())
	l.tick()
	time.Sleep(1100 * time.Millisecond)
	l.tick()
	paused, found := l.observe("sab").find(j.ID)
	if !found || !paused.Paused || len(l.guard.history) != before+1 {
		l.Fatal("spontaneous restart")
	}
	l.check(l.control(l.ctx, controlInput{Action: "resume", Token: token}))
	if l.guard.history[0].Action != "Resume" || l.guard.history[0].Result != "Confirmed" {
		l.Fatal("explicit restart failed")
	}
	l.Log("verified selective hold and confirmed restart after a 128 MiB competing write")
	// A37. Repeat the competing allocation in the same disposable layout,
	// under explicitly armed recovery. The normal manual case above must
	// continue to wait. Both jobs must still transfer and verify afterwards.
	l.check(l.control(l.ctx, controlInput{Kind: "sab", Action: "managed"}))
	again, err := os.CreateTemp("/pool", "private-competing-")
	l.check(err)
	defer again.Close()
	l.check(os.Remove(again.Name()))
	l.check(unix.Fallocate(int(again.Fd()), 0, 0, 128<<20))
	before = len(l.guard.history)
	l.tick()
	if len(l.guard.recovery) != 1 || len(l.guard.history) != before+1 || l.guard.history[0].Action != "Pause" || l.guard.history[0].Token != token {
		l.Fatal("no controlled pressure hold", l.guard.current.Load().Rows)
	}
	l.check(again.Close())
	l.tick()
	if len(l.guard.history) != before+1 {
		l.Fatal("no stable wait")
	}
	time.Sleep(1100 * time.Millisecond)
	l.tick()
	recovered, found := l.observe("sab").find(j.ID)
	if !found || !recovered.Active || len(l.guard.history) != before+2 || l.guard.history[0].Action != "Auto resume" || l.guard.history[0].Result != "Confirmed" || l.guard.history[0].Token != token {
		l.Fatal("no private recovery", l.guard.current.Load().Rows)
	}
	l.Log("A37 automatic recovery after competing allocation passed")
}

func (l *transferLab) verifyFile(name, path string) {
	l.Helper()
	expected, err := os.ReadFile(feed + name + ".sha256")
	l.check(err)
	f, err := os.Open(path)
	l.check(err)
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	l.check(err)
	if fmt.Sprintf("%x", h.Sum(nil)) != string(expected) {
		l.Fatal("content mismatch", name)
	}
	l.Log(name, "verified bytes", n)
}

type labHistory struct {
	Status string
	ID     string `json:"nzo_id"`
	Stages []struct {
		Name    string
		Actions []string
	} `json:"stage_log"`
}

func (l *transferLab) history(id string) labHistory {
	var reply struct{ History struct{ Slots []labHistory } }
	l.check(l.clients["sab"].sab(l.ctx, l.keys["sab"], url.Values{"mode": {"history"}, "limit": {"20"}}, &reply))
	for _, h := range reply.History.Slots {
		if h.ID == id {
			return h
		}
	}
	return labHistory{}
}

// Exercise the real submission lane while the native client is unpacking.
// The fixture delay happens inside the 7zz invocation, after SAB records it.
func (l *transferLab) checkBlockedIntake(paired bool) {
	inputs := []controlInput{{Kind: "sab", Action: "stage", Name: "later.nzb", File: syntheticNZB("later", 2_000_000)}}
	if paired {
		inputs = append(inputs, controlInput{Kind: "qb", Action: "stage", Name: "later.torrent", File: syntheticTorrent("later", 2_000_000)})
	}
	for _, in := range inputs {
		l.check(l.control(l.ctx, in))
	}
	before := len(l.guard.history)
	l.tick()
	pending := 0
	for _, r := range l.guard.current.Load().Rows {
		if r.Waiting {
			pending++
			if r.Decision != "Waiting" || !strings.Contains(r.Reason, "processing") {
				l.Fatal("intake not blocked during processing", r.Decision, r.Reason)
			}
		}
	}
	if l.guard.current.Load().Message != processingWait || pending != len(inputs) || len(l.guard.stable) != 0 || len(l.guard.history) != before {
		l.Fatal("unsafe processing decision")
	}
	for _, f := range l.guard.waiting {
		l.check(l.control(l.ctx, controlInput{Action: "cancel", Token: f.Token}))
	}
	if len(l.guard.waiting) != 0 || len(l.guard.receipts) != 0 {
		l.Fatal("stale receipt")
	}
}

func (l *transferLab) exercise(qname, sname string) {
	var q, s remoteJob
	if qname != "" {
		q = l.stage("qb", qname)
		if qname == "alone.bin" {
			left := q.Bytes
			if l.split {
				left = q.TempBytes
			}
			if left != 23*(256<<10)-317 {
				l.Fatal("incorrect credit for partial data", left)
			}
			l.Log("verified one existing piece and rejected the damaged piece")
		}
	}
	if sname != "" {
		s = l.stage("sab", sname)
		if sname != "plain" {
			l.enableProcessing(s)
		}
	}
	paired := sname != "" && qname != ""
	if paired && !l.sustained {
		l.compete(s)
	}
	start, peak := map[string]uint64{}, map[string]uint64{}
	sample := func() {
		for _, v := range l.cfg.Volumes {
			r, problem := Sample(v)
			if problem != "" {
				l.Fatal(problem)
			}
			if start[v.ID] == 0 {
				start[v.ID] = r.Available
			}
			peak[v.ID] = max(peak[v.ID], sub(start[v.ID], r.Available))
		}
	}
	sample()
	before := len(l.guard.history)
	if qname != "" {
		_, err := l.clients["qb"].request(l.ctx, "/api/v2/torrents/addPeers", url.Values{"hashes": {q.ID}, "peers": {"127.0.0.1:9393"}}.Encode(), formType, "")
		l.check(err)
	}
	if sname != "" && !paired {
		l.check(os.WriteFile(feed+sname+".go", nil, 0600))
	}
	qDone, sDone := qname == "", sname == ""
	var partial, overlap, processing bool
	var qstatus, sstatus string
	var hist labHistory
	began := time.Now()
	deadline := began.Add(45 * time.Second)
	if l.sustained {
		deadline = began.Add(210 * time.Second)
	}
	var nextCheck, firstProgress time.Time
	var joint time.Duration
	var cycles, checks int
	for !qDone || !sDone {
		if time.Now().After(deadline) {
			l.Fatal("transfer timed out", qstatus, sstatus, hist.Status)
		}
		sample()
		moving := false
		if !qDone {
			j, ok := l.observe("qb").find(q.ID)
			if !ok || j.Paused {
				l.Fatal("torrent vanished or paused")
			}
			qstatus = j.Status
			qDone = j.Status == "stalledUP" || j.Status == "uploading"
			moving = j.Active && !j.Unknown && j.Bytes < q.Bytes
			if moving && l.split && j.FinalBytes != q.FinalBytes {
				l.Fatal("discounted output too early")
			}
			// Do not let a fast local news feed finish during the peer handshake.
			if paired && moving && !partial {
				l.check(os.WriteFile(feed+sname+".go", nil, 0600))
			}
			partial = partial || moving
		}
		if !sDone {
			v := l.observe("sab")
			j, ok := v.find(s.ID)
			if ok {
				sstatus = j.Status
				if moving && j.Active && j.TempBytes > 0 && j.TempBytes < s.TempBytes+GB {
					overlap = true
					if firstProgress.IsZero() {
						firstProgress = time.Now()
					}
					joint = time.Since(firstProgress)
				}
			}
			if _, err := os.Stat(feed + "extracting"); err == nil && !processing {
				if !v.Processing {
					// The extractor may have started during this observation.
					if !l.observe("sab").Processing {
						l.Fatal("active extraction missing from history")
					}
				}
				processing = true
				l.checkBlockedIntake(paired)
			}
			if !ok {
				hist = l.history(s.ID)
				sDone = hist.Status == "Completed" || hist.Status == "Failed"
			}
		}
		if l.sustained && time.Now().After(nextCheck) {
			if cycles < 3 && joint >= time.Duration(5+cycles*20)*time.Second {
				l.interruptSampler()
				cycles++
			} else {
				l.check(l.App.tick(l.ctx, ""))
			}
			checks++
			nextCheck = time.Now().Add(2 * time.Second)
		}
		time.Sleep(125 * time.Millisecond)
	}
	sample()
	l.Log("sampled additional bytes", peak, "overlap", overlap, "processing", processing)
	if l.sustained {
		l.Log("elapsed", time.Since(began), "joint progress span", joint, "controller cycles", checks, "outages", cycles)
		if cycles != 3 || checks < 40 || joint < time.Minute || time.Since(began) < 2*time.Minute {
			l.Fatal("insufficient sustained coverage")
		}
	}
	if len(l.guard.history) != before {
		l.Fatal("unexpected mutation")
	}
	if paired && !overlap {
		l.Fatal("no concurrent progress observed")
	}
	if qname != "" {
		if _, err := os.Stat(feed + qname + ".sent"); err != nil {
			l.Fatal("no peer requests")
		}
		if !partial {
			l.Fatal("no partial download observed")
		}
		l.verifyFile(qname, "/pool/data/"+qname)
	}
	if sname != "" {
		// SAB may normalize the basename or add numeric disambiguators.
		// Never rely on the generated filename to prove payload identity.
		outputs, err := filepath.Glob("/pool/data/complete/" + sname + "/*.bin")
		l.check(err)
		if _, err := os.Stat(feed + sname + ".sent"); err != nil {
			l.Fatal("no NNTP transfer")
		}
		if sname != "plain" && sname != "clean" {
			if _, err := os.Stat(feed + sname + ".missing"); err != nil {
				l.Fatal("missing article fixture not consumed")
			}
		}
		if sname == "beyond" {
			if hist.Status != "Failed" {
				l.Fatal("unrepairable archive accepted", hist.Status)
			}
			if len(outputs) != 0 || processing {
				l.Fatal("published incomplete output")
			}
			l.Log("insufficient recovery data correctly failed")
		} else {
			if hist.Status != "Completed" {
				l.Fatal("news job failed", hist.Stages)
			}
			if processing != (sname != "plain" && sname != "paronly") {
				l.Fatal("unexpected extraction state", sname, processing)
			}
			if sname != "plain" && sname != "clean" && !strings.Contains(strings.ToLower(fmt.Sprint(hist.Stages)), "repaired") {
				l.Fatal("missing repair evidence", hist.Stages)
			}
			if len(outputs) != 1 {
				l.Fatal("unexpected output count", len(outputs), hist.Stages)
			}
			l.verifyFile(sname, outputs[0])
		}
	}
}

func TestA23Transfers(t *testing.T) {
	if os.Getenv("DISKBEACON_ISOLATED") != "yes" {
		t.Fatal("requires offline harness")
	}
	if _, err := os.Stat(feed + "ready"); err != nil {
		t.Fatal("missing disposable feed")
	}
	for _, pair := range [][2]string{{"alone.bin", ""}, {"", "plain"}, {"", "repair"}, {"paired.bin", "together"}, {"", "paronly"}, {"", "clean"}, {"", "beyond"}} {
		if !t.Run(strings.Trim(pair[0]+"-"+pair[1], "-"), func(t *testing.T) {
			l := newTransferLab(t, pair[0] != "", pair[1] != "")
			l.exercise(pair[0], pair[1])
		}) {
			t.FailNow()
		}
	}
}

// Exercise sampler failure while both real clients continue transferring.
// No mount used by either writer is actually disconnected here. S10 and
// R03 separately change real mounts inside private Linux namespaces.
func (l *transferLab) interruptSampler() {
	l.Helper()
	x := l.targets[len(l.targets)-1]
	drive := x.view(l.now())
	before := len(l.guard.history)
	l.outage.Store(true)
	if l.refreshPool(l.ctx, []controlSource{{Drive: drive}}, drive.Pool) {
		l.Fatal("accepted injected outage")
	}
	if v := x.view(l.now()); v.State != "Unavailable" || v.Reason != "Injected sampler outage" {
		l.Fatal("missing fault evidence", v.State)
	}
	for _, input := range []controlInput{
		{Kind: "qb", Action: "stage", Name: "blocked.torrent", File: syntheticTorrent("blocked", 2000000)},
		{Kind: "sab", Action: "stage", Name: "blocked.nzb", File: syntheticNZB("blocked", 2000000)},
	} {
		l.check(l.control(l.ctx, input))
	}
	checkWaiting := func() {
		l.Helper()
		l.check(l.App.tick(l.ctx, ""))
		pending := 0
		for _, r := range l.guard.current.Load().Rows {
			if r.Waiting && r.Decision == "Waiting" {
				pending++
			}
		}
		if pending != 2 || len(l.guard.history) != before || len(l.guard.stable) != 0 {
			l.Fatal("acted during outage or recovery")
		}
	}
	checkWaiting()
	l.outage.Store(false)
	l.refresh()
	if x.view(l.now()).State != "Recovering" {
		l.Fatal("skipped recovery")
	}
	checkWaiting()
	for _, f := range l.guard.waiting {
		l.check(l.control(l.ctx, controlInput{Action: "cancel", Token: f.Token}))
	}
	if len(l.guard.waiting) != 0 || len(l.guard.receipts) != 0 {
		l.Fatal("leaked waiting item")
	}
	time.Sleep(1100 * time.Millisecond)
	l.tick()
	if x.view(l.now()).State != "Normal" || len(l.guard.history) != before {
		l.Fatal("failed recovery")
	}
	l.Log("verified blocked intake and recovery", drive.ID)
}

func TestR04Sustained(t *testing.T) {
	if os.Getenv("DISKBEACON_ISOLATED") != "yes" || os.Getenv("DISKBEACON_SUSTAINED") != "yes" {
		t.Fatal("requires offline sustained harness")
	}
	if _, err := os.Stat(feed + "ready"); err != nil {
		t.Fatal("missing disposable feed")
	}
	l := newTransferLab(t, true, true)
	l.exercise("sustained.bin", "longrun")
}
