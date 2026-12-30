package beacon

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Drive selectors never contain a path. Even an authenticated browser cannot
// widen a share, choose a directory on the reader or read a file's contents.
type folderRequest struct {
	Parent                 string `json:",omitempty"`
	Boundary               string `json:",omitempty"`
	Token, Proof, Instance string
	Origin                 string   `json:",omitempty"`
	System                 string   `json:",omitempty"`
	List                   bool     `json:",omitempty"`
	Review                 bool     `json:",omitempty"`
	Pick                   []string `json:",omitempty"`
	Rules                  Rules
}

func canInspect(name, kind string) bool {
	if !(mountRow{kind: kind, root: "/"}).eligible() {
		return false
	}
	switch kind {
	case "nfs", "nfs4", "smb3", "cifs", "ceph":
		return false
	}
	// The catalog masks device identifiers inside shared trees. This label
	// only describes capability. A scan still needs a fresh matching entry,
	// token, verified read-only descriptor and explicit per-drive grant.
	if suffix, masked := strings.CutPrefix(name, "Storage "); masked {
		if len(suffix) != 8 || suffix != strings.ToLower(suffix) {
			return false
		}
		_, err := hex.DecodeString(suffix)
		return err == nil
	}
	top, _, _ := strings.Cut(name, "/")
	return top == "media" || top == "mnt" || top == "srv" || top == "Shared" && strings.HasPrefix(name, "Shared/") && filepath.IsLocal(name) && filepath.Clean(name) == name && safeMountName(name)
}

func (s *Scan) largest(parents []string, name string, size uint64) {
	if len(s.Files) == 10 && size <= s.Files[9].Bytes {
		return
	}
	path := strings.Join(append(parents, name), "/")
	if len(path) > 512 {
		return
	}
	i := 0
	for i < len(s.Files) && s.Files[i].Bytes >= size {
		i++
	}
	s.Files = slices.Insert(s.Files, i, Folder{Name: path, Bytes: size})
	s.Files = s.Files[:min(10, len(s.Files))]
}

// Both ends are DiskBeacon. Require the exact wire encoding so a malformed
// selection (including null or duplicate fields) cannot become a whole scan.
func parseFolderRequest(body []byte, q *folderRequest) bool {
	if decode(body, q) != nil || !validDigest(q.Token) || !validDigest(q.Proof) || !validDigest(q.Instance) || q.Rules.Validate(0) != nil ||
		q.Parent != "" && (!q.List || !validParent(q.Parent)) || q.Boundary != "" && !validDigest(q.Boundary) || q.System != "" && !validDigest(q.System) || q.Origin != "" && !validDigest(q.Origin) || q.Pick != nil && (q.List || !validPicks(q.Pick)) {
		return false
	}
	if q.Review && (!q.List || q.Parent != "" || q.System == "" || q.Boundary == "") {
		return false
	}
	canonical, err := json.Marshal(q)
	return err == nil && bytes.Equal(canonical, body)
}

// During a walk the client keeps its write half open. Losing the web
// process, cancelling or revoking the grant interrupts the reader.
func (r *hostReader) handleFolders(c net.Conn) {
	if !r.insights || !r.scanning.TryLock() {
		return
	}
	defer r.scanning.Unlock()
	var size uint16
	if binary.Read(c, binary.BigEndian, &size) != nil || size > 4096 {
		return
	}
	body := make([]byte, size)
	var q folderRequest
	if _, e := io.ReadFull(c, body); e != nil || !parseFolderRequest(body, &q) {
		return
	}
	budget := 10 * time.Minute
	if q.List {
		budget = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	c.SetDeadline(time.Now().Add(budget + time.Second))
	go func() { var b [1]byte; c.Read(b[:]); cancel() }()
	if !q.List {
		ctx = withProgress(ctx, func(n int) bool {
			_, err := c.Write(binary.BigEndian.AppendUint32([]byte{'+'}, uint32(n)))
			return err == nil
		})
	}
	out, ok := r.folderReport(ctx, q)
	if !ok || ctx.Err() != nil {
		return
	}
	var reply any = out
	if q.Review {
		reply = out.review
	}
	b, e := json.Marshal(reply)
	if len(b) > replyLimit && len(out.Branches) > 0 {
		out.Branches = nil
		out.Clipped = true
		b, e = json.Marshal(out)
	}
	if e == nil && len(b) <= replyLimit {
		c.Write(b)
	}
}

func (r *hostReader) folderReport(ctx context.Context, q folderRequest) (Scan, bool) {
	var empty Scan
	rows, _, err := r.catalog()
	if err != nil || !r.matchesScan(q) {
		return empty, false
	}
	for _, e := range rows {
		if e.Locked || e.Token != q.Token || !scanCapability(e.Name, e.Filesystem, q.System) || (q.System != "") != (e.Name == "System drive") || !strings.HasPrefix(e.path, "/sources/") {
			continue
		}
		system := q.System != ""
		if system {
			if _, key := r.systemAreas(); key != q.System || e.path != "/sources/system" {
				return empty, false
			}
		}
		// Pin a directory, independently verify this descriptor against the
		// selected mount and check the same live exposure again after the walk.
		flags := uint64(unix.O_CLOEXEC | unix.O_PATH)
		if !system {
			flags |= unix.O_DIRECTORY
		}
		fd, err := unix.Openat2(unix.AT_FDCWD, e.path, &unix.OpenHow{Flags: flags, Resolve: unix.RESOLVE_NO_SYMLINKS})
		if err != nil {
			return empty, false
		}
		defer unix.Close(fd)
		var st unix.Statx_t
		var fs unix.Statfs_t
		if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID|unix.STATX_BASIC_STATS|unix.STATX_BTIME, &st) != nil ||
			system && st.Mode&unix.S_IFMT != unix.S_IFREG ||
			st.Attributes&unix.STATX_ATTR_MOUNT_ROOT == 0 || fmt.Sprint(st.Mnt_id) != e.mount || fmt.Sprintf("%d:%d", st.Dev_major, st.Dev_minor) != e.device ||
			unix.Fstatfs(fd, &fs) != nil || fs.Flags&unix.ST_RDONLY == 0 || digest(e.Name, e.device, e.Filesystem, fs.Fsid, st.Ino, st.Btime) != q.Proof {
			return empty, false
		}
		var boot string
		if q.Origin != "" {
			boot = bootKey()
		}
		current := func() bool {
			out, err := r.probe(e)
			if err != nil || out.Sample == nil || q.Proof != out.Proof || q.Instance != digest(out.Instance) ||
				q.Origin != "" && q.Origin != boundOrigin(boot, out.Origin) || ctx.Err() != nil {
				return false
			}
			state, _, _ := evaluate(Observation{Reading: Reading{Capacity: *out.Sample}, Good: time.Now()}, q.Rules)
			if state != "Normal" && state != "Warning" {
				return false
			}
			return r.matchesScan(q)
		}
		if !current() {
			return empty, false
		}
		return r.scope(ctx, q, e, fd, fs, current)
	}
	return empty, false
}

// Opening each selected root may fail before any entries are counted.
func validFolderReply(b []byte) (Scan, bool) {
	var s Scan
	if len(b) > replyLimit || decode(b, &s) != nil || s.Scope != "" || s.Options != nil || s.Saved != nil || s.Folders == nil || len(s.Folders) > 100 || len(s.Files) > 10 || s.ID != "" || s.Identity != "" || !s.Compared.IsZero() || s.Entries < 0 || s.Entries > 2_000_000 || s.Skipped < 0 || s.Skipped > s.Entries+max(1, min(32, len(s.Folders))) ||
		(!s.Partial && (s.Skipped != 0 || s.Message != "")) || s.Message != "" && s.Message != "Entry or time limit reached" {
		return Scan{}, false
	}
	raw, err := json.Marshal(s)
	if err != nil || !bytes.Equal(b, raw) {
		return Scan{}, false
	}
	for i, group := range [][]Folder{s.Folders, s.Files} {
		seen := map[string]bool{}
		for j, f := range group {
			if f.Previous != nil || seen[f.Name] || j > 0 && group[j-1].Bytes < f.Bytes {
				return Scan{}, false
			}
			seen[f.Name] = true
			if i == 0 {
				if f.Name == "Files at root" {
					continue
				}
				n, ok := strings.CutSuffix(f.Name, "/")
				if !ok || strings.Contains(n, "/") || !inspectableLeaf(n) {
					return Scan{}, false
				}
			} else {
				if len(f.Name) > 512 || !filepath.IsLocal(f.Name) || filepath.Clean(f.Name) != f.Name {
					return Scan{}, false
				}
				for _, n := range strings.Split(f.Name, "/") {
					if !inspectableLeaf(n) {
						return Scan{}, false
					}
				}
			}
		}
	}
	if !validBranches(s) {
		return Scan{}, false
	}
	return s, true
}
func validLeaf(n string) bool { return n != "" && n != "." && n != ".." && safeMountName(n) }

func requestFolders(ctx context.Context, path string, q folderRequest) (Scan, bool) {
	dial := net.Dialer{Timeout: 300 * time.Millisecond}
	c, e := dial.DialContext(ctx, "unix", path)
	if e != nil {
		return Scan{}, false
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	b, e := json.Marshal(q)
	if e != nil || len(b) > 4096 {
		return Scan{}, false
	}
	buf := binary.BigEndian.AppendUint16([]byte{'@'}, uint16(len(b)))
	if _, e = c.Write(append(buf, b...)); e != nil {
		return Scan{}, false
	}
	if !q.List {
		return readScanStream(ctx, c)
	}
	data, e := io.ReadAll(io.LimitReader(c, replyLimit+1))
	if e != nil {
		return Scan{}, false
	}
	if q.Review {
		return validShareReview(data)
	}
	list, ok := validOptions(data)
	if !ok {
		return Scan{}, false
	}
	for _, item := range list.Options {
		parent, _, _ := strings.Cut(item.ID, ".")
		if q.Parent == "" && parent != item.ID || q.Parent != "" && (!strings.HasPrefix(item.ID, q.Parent+".") || len(item.ID) != len(q.Parent)+33) {
			return Scan{}, false
		}
	}
	return list, true
}

func (s *scans) forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == id && s.cancel != nil {
		s.cancel()
	}
	delete(s.results, id)
	delete(s.complete, id)
}

// Called under the drive book lock after validating the signed-in session,
// selection revision and separate per-drive permission. No scan is automatic.
func (m *driveManager) report(in driveEdit, row driveRow) int {
	action := in.Action
	s := &m.app.scans
	if action == "cancel" {
		s.stop(row.ID)
		return 200
	}
	w := m.live[row.ID]
	if !m.app.discovery.snapshot(time.Now).source.live(m.reader) || w == nil || !row.Insights || !row.Available || w.hint != m.hint(row.item) {
		return 409
	}
	v := w.t.view(time.Now())
	if !m.current(w, v) || v.Good.IsZero() || v.State != "Normal" && v.State != "Warning" && v.State != "Recovering" {
		return 423
	}
	if action == "inspect-saved" {
		if row.Selected == 0 {
			return 409
		}
		in.Pick = strings.Split(row.picked, ",")
		if !validPicks(in.Pick) {
			return 409
		}
	}
	var q folderRequest
	for _, c := range m.book.Choices {
		if c.ID == row.ID && c.Insights {
			q = folderRequest{Boundary: row.boundary, Token: row.item.ref, Proof: c.Proof, Instance: c.Instance, Origin: c.Origin, Rules: v.Rules, System: c.System, Pick: in.Pick}
			break
		}
	}
	if !validDigest(q.Token) {
		return 409
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if elapsed := time.Since(s.results[row.ID].At); s.current != "" || elapsed >= 0 && elapsed < 5*time.Second {
		return 429
	}
	if !m.app.state.scanReady() {
		return 503
	}
	ctx, cancel := context.WithTimeout(m.app.ctx, 10*time.Minute)
	s.cancel = cancel
	w.scanBoundary = q.Boundary
	s.current = row.ID
	ctx = s.track(ctx, row.ID)
	m.app.wg.Go(func() {
		defer cancel()
		result, ok := requestFolders(ctx, m.reader, q)
		m.mu.Lock()
		defer m.mu.Unlock()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.current = ""
		s.cancel = nil
		if ctx.Err() != nil || m.live[row.ID] != w {
			return
		}
		view := m.app.discovery.snapshot(time.Now)
		if v.span != view.spans[row.item] || !view.source.live(m.reader) || view.scanBlock(row.item) != "" || view.scopes[row.item.ref] != q.Boundary || view.scopeKey(row.Relative) != q.System || !slices.Contains(view.Items, row.item) {
			return
		}
		if !ok {
			message := "Couldn’t verify this drive. Check access and refresh storage."
			if len(q.Pick) > 0 {
				message = "Couldn’t verify the selected folders. Check access, then use Choose folders to clear and reselect them."
			}
			result = Scan{Partial: true, Message: message}
		}
		ids := slices.Clone(q.Pick)
		slices.Sort(ids)
		if ok && !m.rememberPick(row, ids) {
			result = Scan{Partial: true, Message: "Couldn’t save the scan choice. Check local storage before trying again."}
		}
		// Stamp the final report, including errors, for display and cooldown.
		result.At = time.Now().UTC()
		result.ID = row.ID
		result.boundary = q.Boundary
		result.Identity = digest(q.Token, q.System, q.Boundary, ids)
		if len(ids) > 0 {
			result.Scope = "Selected folders"
		} else if q.System != "" {
			result.Scope = "All shared system folders"
		} else {
			result.Scope = "Whole drive"
		}
		compareScan(&result, s.complete[row.ID])
		s.results[row.ID] = result
		if !result.Partial {
			s.complete[row.ID] = result
		}
	})
	return 200
}
