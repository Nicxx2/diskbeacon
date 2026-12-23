package beacon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"mime/multipart"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The command adapter deliberately accepts only the versions exercised with
// disposable clients. Read-only integration compatibility is broader.
var (
	torrentID   = regexp.MustCompile("^[0-9a-f]{40}$")
	nzbID       = regexp.MustCompile("^SABnzbd_nzo_[A-Za-z0-9_-]{1,80}$")
	unsupported = errors.New("Unverified client version, schedule or path. Commands blocked.")
	noSnapshot  = errors.New("Incomplete client evidence. Commands blocked.")
)

const formType = "application/x-www-form-urlencoded"

type remoteJob struct {
	ID, Name, Status, Stamp           string
	Bytes, TempBytes, FinalBytes      uint64
	ProcessingMode                    string
	Active, Paused, Eligible, Unknown bool
	Priority                          int
}
type clientView struct {
	Jobs       []remoteJob
	Blocked    bool // client-wide pause, schedule or unsafe settings
	Processing bool
	// A partial job can still count against space. It cannot prove the
	// absence of an exclusion whose token depends on those missing fields.
	IncompleteIdentity bool
}

func (v clientView) find(id string) (remoteJob, bool) {
	for _, j := range v.Jobs {
		if j.ID == id {
			return j, true
		}
	}
	return remoteJob{}, false
}
func (l *link) sab(ctx context.Context, key string, params url.Values, out any) error {
	params.Set("apikey", key)
	params.Set("output", "json")
	b, e := l.request(ctx, "/api", params.Encode(), formType, "")
	if e != nil || json.Unmarshal(b, out) != nil {
		return noSnapshot
	}
	return nil
}
func (l *link) observeControl(ctx context.Context, key string) (clientView, error) {
	if l.p.Kind == "qb" {
		return l.qbControl(ctx, key)
	}
	if l.p.Kind == "sab" {
		return l.sabControl(ctx, key)
	}
	return clientView{}, unsupported
}
func (l *link) qbControl(ctx context.Context, key string) (clientView, error) {
	var v clientView
	if l.qbSession(ctx, key) != nil {
		return v, noSnapshot
	}
	version, err := l.request(ctx, "/api/v2/app/version", "", "", "")
	if err != nil {
		return v, noSnapshot
	}
	expected := map[string]string{"v5.0.4": "2.11.2", "v5.1.4": "2.11.4"}[strings.TrimSpace(string(version))]
	if expected == "" {
		return v, unsupported
	}
	api, err := l.request(ctx, "/api/v2/app/webapiVersion", "", "", "")
	if err != nil {
		return v, noSnapshot
	}
	if strings.TrimSpace(string(api)) != expected {
		return v, unsupported
	}
	b, e := l.request(ctx, "/api/v2/app/preferences", "", "", "")
	var pref struct {
		Temp     *bool  `json:"temp_path_enabled"`
		TempPath string `json:"temp_path"`
		Schedule *bool  `json:"scheduler_enabled"`
	}
	if e != nil || json.Unmarshal(b, &pref) != nil || pref.Temp == nil || pref.Schedule == nil || *pref.Schedule || *pref.Temp != (l.p.TempVolume != "") || *pref.Temp && pref.TempPath != l.p.TempPrefix {
		return v, unsupported
	}
	b, e = l.request(ctx, "/api/v2/torrents/info?sort=priority", "", "", "")
	var all []struct {
		Name, Hash, State        string
		Save                     string  `json:"save_path"`
		Temp                     *string `json:"download_path"`
		Added                    int64   `json:"added_on"`
		Meta                     *bool   `json:"has_metadata"`
		Auto                     *bool   `json:"auto_tmm"`
		Force                    *bool   `json:"force_start"`
		Left                     *uint64 `json:"amount_left"`
		Total                    *uint64 `json:"total_size"`
		Size, Completed, Dlspeed *uint64
		Priority                 int
	}
	if e != nil || json.Unmarshal(b, &all) != nil || all == nil || len(all) > 10000 {
		return v, noSnapshot
	}
	seen := map[string]bool{}
	for _, x := range all {
		if !torrentID.MatchString(x.Hash) || seen[x.Hash] || x.State == "" || x.Added <= 0 {
			return clientView{}, noSnapshot
		}
		seen[x.Hash] = true
		named := strings.TrimSpace(x.Name) != ""
		if !named || x.Save == "" || x.Temp == nil || x.Size == nil || x.Auto == nil {
			v.IncompleteIdentity = true
		}
		j := remoteJob{ID: x.Hash, Name: x.Name, Status: x.State, Priority: x.Priority, Stamp: digest(x.Hash, x.Added, x.Save, x.Temp, x.Size, x.Name, x.Auto)}
		switch x.State {
		case "uploading", "stalledUP", "forcedUP", "queuedUP", "stoppedUP", "checkingUP":
			v.Jobs = append(v.Jobs, j)
			continue
		case "stoppedDL":
			j.Paused = true
		case "downloading", "stalledDL", "queuedDL", "forcedDL":
			j.Active = true
		default:
			j.Unknown = true
			j.Active = true
		}
		mapped := x.Temp != nil && l.p.torrentPaths(x.Save, *x.Temp) && x.Auto != nil && !*x.Auto
		j.Unknown = j.Unknown || !mapped || x.Meta == nil || !*x.Meta || x.Left == nil || *x.Left == 0 || x.Size == nil || *x.Size < *x.Left || x.Completed == nil || *x.Completed > *x.Size
		// Inconsistent progress must not make a writer appear smaller.
		// Subtract only after checking the bounds above.
		if !j.Unknown && *x.Left < *x.Size-*x.Completed {
			j.Unknown = true
		}
		if !j.Unknown {
			// A logical allocation is not proof of physical preallocation.
			j.Bytes = *x.Left
			if l.p.TempVolume != "" {
				// All data may be copied, including bytes already present and
				// unwanted files. Do not infer physical allocation from progress.
				if x.Total == nil || *x.Total < *x.Size || math.MaxUint64-*x.Total < *x.Left {
					j.Unknown = true
					j.Bytes = 0
					v.Jobs = append(v.Jobs, j)
					continue
				}
				j.TempBytes, j.FinalBytes = *x.Left, *x.Total
				j.Bytes = j.TempBytes + j.FinalBytes
			}
			// No conditional stop exists. Avoid racing a transition into seeding.
			safe := j.Paused || x.State == "queuedDL" || x.State == "stalledDL" && x.Dlspeed != nil && *x.Dlspeed == 0 ||
				x.Dlspeed != nil && *x.Left > 64<<20 && *x.Dlspeed < *x.Left/20
			j.Eligible = named && x.Force != nil && !*x.Force && x.State != "forcedDL" && safe
		}
		v.Jobs = append(v.Jobs, j)
	}
	return v, nil
}

func (l *link) sabControl(ctx context.Context, key string) (clientView, error) {
	var v clientView
	var res struct {
		Queue *struct {
			Version string
			Paused  *bool
			Total   *int `json:"noofslots_total"`
			Matched *int `json:"noofslots"`
			Slots   []struct {
				ID                                                              string `json:"nzo_id"`
				Filename, Status, Priority, Unpackopts, Script, Cat, MBLeft, MB string
				Time                                                            int64           `json:"time_added"`
				Direct                                                          json.RawMessage `json:"direct_unpack"`
			}
		}
	}
	if l.sab(ctx, key, url.Values{"mode": {"queue"}}, &res) != nil || res.Queue == nil {
		return v, noSnapshot
	}
	q := res.Queue
	if q.Version != "4.5.3" && q.Version != "4.5.5" {
		return v, unsupported
	}
	if q.Paused == nil || q.Slots == nil || !completeQueue(q.Total, q.Matched, len(q.Slots), true) {
		return v, noSnapshot
	}
	v.Blocked = *q.Paused
	// Restrict access to individual keys. Full status includes credentials.
	for _, name := range []string{"download_dir", "complete_dir", "direct_unpack", "schedlines"} {
		var out struct {
			Config struct{ Misc map[string]json.RawMessage }
		}
		if l.sab(ctx, key, url.Values{"mode": {"get_config"}, "section": {"misc"}, "keyword": {name}}, &out) != nil {
			return v, noSnapshot
		}
		value := out.Config.Misc[name]
		switch name {
		case "direct_unpack":
			if string(value) != "0" {
				return v, unsupported
			}
		case "schedlines":
			if string(value) != "[]" {
				return v, unsupported
			}
		default:
			var path string
			root := l.p.Prefix
			if name == "download_dir" && l.p.TempVolume != "" {
				root = l.p.TempPrefix
			}
			if json.Unmarshal(value, &path) != nil || !below(root, path) {
				return v, unsupported
			}
		}
	}
	var cats struct {
		Config struct {
			Categories []struct {
				Name string
				Dir  *string
			}
		}
	}
	if l.sab(ctx, key, url.Values{"mode": {"get_config"}, "section": {"categories"}}, &cats) != nil {
		return v, noSnapshot
	}
	root := false
	for _, c := range cats.Config.Categories {
		if c.Name == "*" {
			// A missing setting cannot prove that the configured root is in use.
			if root || c.Dir == nil || *c.Dir != "" {
				return v, unsupported
			}
			root = true
		}
	}
	if !root {
		return v, unsupported
	}
	var history struct {
		History struct {
			Processors *int `json:"ppslots"`
			Slots      []struct{ Status string }
		}
	}
	if l.sab(ctx, key, url.Values{"mode": {"history"}, "limit": {"20"}}, &history) != nil || history.History.Slots == nil {
		return v, noSnapshot
	}
	// Both verified clients return a post-processing count independent
	// of the visible status rows. Neither signal can clear the other.
	if history.History.Processors == nil || *history.History.Processors < 0 {
		return v, noSnapshot
	}
	v.Processing = *history.History.Processors > 0
	for _, h := range history.History.Slots {
		if h.Status != "Completed" && h.Status != "Failed" {
			v.Processing = true
		}
	}
	seen := map[string]bool{}
	for i, x := range q.Slots {
		if !nzbID.MatchString(x.ID) || seen[x.ID] || x.Time <= 0 || x.Status == "" {
			return clientView{}, noSnapshot
		}
		seen[x.ID] = true
		identified := strings.TrimSpace(x.Filename) != "" && x.Cat != "" && x.Script != "" && x.Unpackopts != ""
		if !identified {
			v.IncompleteIdentity = true
		}
		j := remoteJob{ID: x.ID, Name: x.Filename, Status: x.Status, Stamp: digest(x.ID, x.Filename, x.Time, x.Cat, x.Script, x.Unpackopts), Priority: i + 1}
		j.Paused = x.Status == "Paused"
		j.Active = !j.Paused
		normal := x.Priority == "Normal" || x.Priority == "Low" || x.Priority == "High"
		simple := x.Cat == "*" && x.Script == "None" && string(x.Direct) == "null"
		j.Eligible = identified && normal && simple && (j.Paused || x.Status == "Downloading" || x.Status == "Queued")
		// SAB's mb fields are rounded MiB. Round upwards, add one display
		// quantum and charge two copies for the incomplete and final paths.
		n, ok := sabPeak(x.MBLeft)
		total, full := sabPeak(x.MB)
		// The entire output may need copying even when only a few articles
		// remain. Count the remaining download plus a full second copy.
		j.ProcessingMode = x.Unpackopts
		j.Unknown = !ok || !full || total < n || !simple || !(j.Paused || x.Status == "Downloading" || x.Status == "Queued")
		if !j.Unknown {
			j.TempBytes, j.FinalBytes, ok = l.p.sabDemand(x.Unpackopts, (n+1)/2, (total+1)/2)
			j.Unknown = !ok
			j.Bytes = j.TempBytes + j.FinalBytes
		}
		v.Jobs = append(v.Jobs, j)
	}
	return v, nil
}

// Only explicitly budgeted repair and extraction are predictable enough
// to schedule. An operator allowance cannot enforce a limit in SABnzbd.
func (p Provider) sabDemand(mode string, left, total uint64) (uint64, uint64, bool) {
	var repair, unpack uint64
	switch mode {
	case "0":
	case "1", "2":
		if p.RepairGB == 0 || mode == "2" && p.UnpackGB == 0 {
			return 0, 0, false
		}
		repair = p.RepairGB * GB
		if mode == "2" {
			unpack = p.UnpackGB * GB
		}
	default:
		return 0, 0, false
	}
	if left > math.MaxUint64-repair || total > math.MaxUint64-unpack || left+repair > math.MaxUint64-(total+unpack) {
		return 0, 0, false
	}
	return left + repair, total + unpack, true
}

func sabPeak(s string) (uint64, bool) {
	whole, frac, ok := strings.Cut(s, ".")
	if !ok || len(frac) != 2 || whole == "" || strings.Trim(whole+frac, "0123456789") != "" {
		return 0, false
	}
	n, e := strconv.ParseUint(whole+frac, 10, 64)
	if e != nil || n == 0 || n >= math.MaxUint64/(2<<20)-1 {
		return 0, false
	}
	return ((n+1)*(2<<20) + 99) / 100, true
}

func (l *link) toggle(ctx context.Context, key, id string, start bool) error {
	if l.p.Kind == "qb" && torrentID.MatchString(id) {
		op := "stop"
		if start {
			op = "start"
		}
		_, e := l.request(ctx, "/api/v2/torrents/"+op, url.Values{"hashes": {id}}.Encode(), formType, "")
		return e
	}
	if l.p.Kind == "sab" && nzbID.MatchString(id) {
		op := "pause"
		if start {
			op = "resume"
		}
		var reply struct {
			Status bool
			IDs    []string `json:"nzo_ids"`
		}
		e := l.sab(ctx, key, url.Values{"mode": {"queue"}, "name": {op}, "value": {id}}, &reply)
		if e == nil && reply.Status && len(reply.IDs) == 1 && reply.IDs[0] == id {
			return nil
		}
	}
	return noSnapshot
}

func (l *link) submit(ctx context.Context, key string, f *submission) (string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := map[string]string{"savepath": l.p.Prefix, "autoTMM": "false", "stopped": "false"}
	path, part, ext := "/api/v2/torrents/add", "torrents", ".torrent"
	if l.p.Kind == "qb" && l.p.TempVolume != "" {
		fields["downloadPath"] = l.p.TempPrefix
	}
	if l.p.Kind == "sab" {
		path, part, ext = "/api", "name", ".nzb"
		fields = map[string]string{"apikey": key, "mode": "addfile", "output": "json", "pp": "0", "script": "None", "cat": "*", "priority": "0"}
	}
	for k, v := range fields {
		if writer.WriteField(k, v) != nil {
			return "", noSnapshot
		}
	}
	file, e := writer.CreateFormFile(part, f.Name+ext)
	if e != nil {
		return "", noSnapshot
	}
	if _, e = file.Write(f.Body); e != nil || writer.Close() != nil {
		return "", noSnapshot
	}
	b, e := l.request(ctx, path, body.String(), writer.FormDataContentType(), "")
	if e != nil {
		return "", e
	}
	if l.p.Kind == "qb" && strings.TrimSpace(string(b)) == "Ok." {
		return f.Hash, nil
	}
	var reply struct {
		Status bool
		IDs    []string `json:"nzo_ids"`
	}
	if l.p.Kind == "sab" && json.Unmarshal(b, &reply) == nil && reply.Status && len(reply.IDs) == 1 && nzbID.MatchString(reply.IDs[0]) {
		return reply.IDs[0], nil
	}
	return "", noSnapshot
}

// Poll postconditions briefly. The real clients can acknowledge before
// changing state. Never duplicate a command while waiting for confirmation.
func (l *link) confirm(ctx context.Context, key, id, stamp string, running bool) (remoteJob, error) {
	// Existing files can trigger an asynchronous hash check. Allow
	// additional read-backs only while the matching new torrent is checking.
	// The enclosing command deadline and cancellation still apply.
	const normal = 5
	const checking = 12
	for attempt := 0; attempt < checking; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return remoteJob{}, noSnapshot
			case <-time.After(450 * time.Millisecond):
			}
		}
		v, e := l.observeControl(ctx, key)
		if e != nil {
			return remoteJob{}, e
		}
		j, ok := v.find(id)
		if ok && (stamp == "" || stamp == j.Stamp) && (running && j.Active && !j.Unknown || !running && j.Paused) {
			return j, nil
		}
		inspecting := ok && l.p.Kind == "qb" && running && stamp == "" && (j.Status == "checkingDL" || j.Status == "checkingResumeData")
		if attempt+1 >= normal && !inspecting {
			break
		}
	}
	return remoteJob{}, noSnapshot
}

// SAB 4.5.3 returns the active queue size as noofslots_total. Only
// noofslots counts all matched rows, including a just-paused item.
func completeQueue(total, matched *int, rows int, control bool) bool {
	if total == nil || *total < 0 || *total > rows || rows > 10000 {
		return false
	}
	if matched == nil {
		return !control && *total == rows
	}
	return *matched == rows
}
