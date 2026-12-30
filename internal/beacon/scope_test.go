package beacon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestS52NAS(t *testing.T) {
	for _, p := range []string{"/volume1", "/tank/Studio 1", "/share/Media", "/storage/disk-A", "/pool_2"} {
		r := fixtureReader(t)
		host, own, _ := r.tables()
		host[p] = mountRow{"33", "1", "8:42", "/", p, "btrfs"}
		own["/sources"+p] = mountRow{"34", "1", "8:42", "/", "/sources" + p, "btrfs"}
		rows, _, _ := r.catalog()
		ready := false
		for _, e := range rows {
			if e.device == "8:42" && !e.Locked && canInspect(e.Name, e.Filesystem) {
				ready = true
			}
		}
		if !ready {
			t.Fatal("approved NAS mount still locked")
		}
		r.refresh = &mountRefresh{}
		host[p+"/new"] = mountRow{"35", "33", "8:43", "/", p + "/new", "ext4"}
		rows, _, _ = r.catalog()
		if childrenMatch(host, own, p) {
			t.Fatal("scan allowed behind new NAS mount")
		}
		own["/sources"+p+"/new"] = mountRow{"36", "34", "8:43", "/", "/sources" + p + "/new", "ext4"}
		if !childrenMatch(host, own, p) {
			t.Fatal("matching child rejected")
		}
		delete(host, p+"/new")
		if childrenMatch(host, own, p) {
			t.Fatal("pinned NAS mount")
		}
		delete(own, "/sources"+p+"/new")
		host[p+"/new"] = mountRow{"35", "33", "8:43", "/", p + "/new", "ext4"}
		if refreshKey(rows, false) == "" {
			t.Fatal("no refresh below custom root")
		}
		delete(own, "/sources"+p)
		rows, _, _ = r.catalog()
		if refreshKey(rows, false) != "" {
			t.Fatal("unshared restart")
		}
		for _, e := range rows {
			if e.device == "8:42" && !e.Locked {
				t.Fatal("lost access")
			}
		}
	}
	for _, p := range []string{"/", "/etc", "/proc/1", "/var/lib/docker", "/mnt/../etc", "relative", "/home", "/root", "/run", "/dev", "/data/.ssh", "/volume1/homes", "/tank/config", "/system", "/srv//path", "/mnt/appdata", "/tmp", "/media/$x", "/data/secrets", "/data/x\netc", "/a/", "/a/./b", "/data/.."} {
		if safeShare(p) {
			t.Fatal("unsafe share")
		}
	}
}

func TestS53SystemShares(t *testing.T) {
	r := fixtureReader(t)
	r.insights = true
	host, own, _ := r.tables()
	const key = "/sources/data"
	own[key] = mountRow{"14", "1", "8:1", "/data", key, "ext4"}
	if _, v := r.systemAreas(); v != "" {
		t.Fatal("implicit OS grant")
	}
	r.system = true
	roots, v := r.systemAreas()
	if !validDigest(v) || len(roots) != 1 || roots[0].Label != "data" {
		t.Fatal("shared folders")
	}
	old := own[key]
	for _, bad := range []mountRow{{"14", "1", "8:1", "/", key, "ext4"}, {"14", "1", "8:1", "/etc", key, "ext4"}, {"14", "1", "8:1", "/data", key, "nfs"}, {"14", "1", "8:2", "/data", key, "ext4"}} {
		own[key] = bad
		if _, token := r.systemAreas(); token != "" {
			t.Fatal("system alias")
		}
	}
	own[key] = old
	host["/data/new"] = mountRow{"41", "1", "8:44", "/", "/data/new", "ext4"}
	if _, token := r.systemAreas(); token != "" {
		t.Fatal("pinned hidden directory")
	}
	delete(host, "/data/new")
	a, err := New(Config{Server: "Lab"}, privateDir(t), "", "dev")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.attachHost(runFixtureReader(t, r)) != nil {
		t.Fatal("attach")
	}
	a.sessions.tokens["test"] = time.Now().Add(time.Hour)
	a.Start()
	waitForDrive(t, func() bool { return len(a.dashboard().Management.Rows) == 3 })
	row := a.dashboard().Management.Rows[0]
	if !row.System || !row.CanInspect || row.Insights {
		t.Fatal("separate consent")
	}
	driveAction(t, a, "monitor-folders", row.ID)
	d := a.dashboard()
	row = d.Management.Rows[0]
	if !row.Insights || d.Scanning != "" || len(d.Scans) != 0 {
		t.Fatal("implicit action")
	}
	a.discovery.mu.Lock()
	a.discovery.view.system = randomID()
	a.discovery.mu.Unlock()
	if a.dashboard().Management.Rows[0].Insights {
		t.Fatal("old grant widened")
	}
	settingsCall(a, drivesURL, driveBody(d, "inspect", row.ID), 409, t)
	settingsCall(a, drivesURL, driveBody(a.dashboard(), "inspect", row.ID), 400, t)
	driveAction(t, a, "capacity", row.ID)
}

func TestF11FolderChoice(t *testing.T) {
	id := randomID()
	q := folderRequest{Token: id, Proof: id, Instance: id, Rules: *testDrive().Rules}
	wire, _ := json.Marshal(q)
	if !parseFolderRequest(wire, &folderRequest{}) {
		t.Fatal("valid reader request")
	}
	for _, extra := range []string{`"Pick":null,`, `"Pick":[],`, `"Pick":["x"],"Pick":null,`, `"List":true,"List":false,`} {
		if parseFolderRequest([]byte("{"+extra+string(wire[1:])), &folderRequest{}) {
			t.Fatal("reader widened malformed selection")
		}
	}
	for _, tc := range []struct {
		action, field string
		ok            bool
	}{
		{"inspect-picked", fmt.Sprintf(`,"Pick":[%q]`, id), true},
		{"inspect-picked", fmt.Sprintf(`,"Pick":[%q,%q]`, id, id), false},
		{"inspect-picked", `,"Pick":[]`, false}, {"inspect-picked", `,"Pick":["../outside"]`, false},
		{"inspect-picked", "", false}, {"inspect", `,"Pick":null`, false},
		{"folder-list", `,"Pick":[]`, false}, {"inspect", fmt.Sprintf(`,"Pick":[%q]`, id), false},
		{"folder-list", "", true}, {"inspect", "", true}} {
		var in driveEdit
		if in.valid([]byte(fmt.Sprintf(`{"IDs":["one"],"Revision":%q,"Action":%q%s}`, id, tc.action, tc.field))) != tc.ok {
			t.Fatal("selection request shape")
		}
	}
	for _, name := range []string{"..", "outside/secret", "/file", ".env", "foo\nbar", "@private"} {
		b, _ := json.Marshal(Scan{Options: []folderOption{{id, name}}})
		if _, ok := validOptions(b); ok {
			t.Fatal("unsafe choice")
		}
	}
	for _, n := range []string{"Photos/.env", "homes/private.txt", "Docs/config/key", "Share/Docker/compose.yaml", "@metadata/x"} {
		b, _ := json.Marshal(Scan{Folders: []Folder{}, Files: []Folder{{Name: n, Bytes: 512}}})
		if _, ok := validFolderReply(b); ok {
			t.Fatal("private file exposed by malformed reply")
		}
	}
	if validPicks(make([]string, 33)) {
		t.Fatal("batch size")
	}
	s := Scan{Identity: "subset", At: time.Now()}
	compareScan(&s, Scan{Identity: "whole", At: s.At.Add(-time.Hour)})
	if !s.Compared.IsZero() {
		t.Fatal("unrelated comparison")
	}
}

func TestS79ShareBoundaries(t *testing.T) {
	r := systemReader(t, 11, true, "")
	r.refresh = &mountRefresh{}
	host, own, _ := r.tables()
	add := func(n, p string) {
		own["/sources"+p] = mountRow{n, "1", "8:1", p, "/sources" + p, "ext4"}
	}
	add("14", "/media")
	add("15", "/mnt")
	_, key, _ := sharedAreas(host, own)
	q := folderRequest{System: key, Boundary: randomID(), Review: true, List: true,
		Token: randomID(), Instance: randomID(), Proof: randomID(), Rules: *testDrive().Rules}
	check := func(want string) {
		t.Helper()
		_, out := r.reviewRoots(q)
		if out == nil || !out.Standard || strings.Join(out.Paths, ";") != want {
			t.Fatal("expected authorised mirrored roots")
		}
	}
	reject := func() {
		t.Helper()
		if _, out := r.reviewRoots(q); out != nil {
			t.Fatal("incomplete or stale mapping was offered")
		}
	}
	check("")
	add("16", "/Archive/Photos")
	reject()
	_, q.System, _ = sharedAreas(host, own)
	check("/Archive/Photos")
	r.refresh = nil
	if _, out := r.reviewRoots(q); out == nil || out.Standard {
		t.Fatal("custom reader treated as standard")
	}
	r.refresh = &mountRefresh{}
	own["/sources/Other"] = mountRow{"17", "1", "8:9", "/", "/sources/Other", "xfs"}
	reject()
	own["/sources/Other"] = mountRow{}
	reject()
	delete(own, "/sources/Other")
	add("18", "/private")
	reject()
	delete(own, "/sources/private")
	add("16", "/Archive/Photos")
	host["/Archive/Photos/Hidden"] = mountRow{}
	reject()
	delete(host, "/Archive/Photos/Hidden")
	delete(own, "/sources/Archive/Photos")
	reject()
	q.System = key
	check("")
	for _, mutate := range []func(*folderRequest){
		func(x *folderRequest) { x.List = false }, func(x *folderRequest) { x.Parent = randomID() },
		func(x *folderRequest) { x.System = "" }, func(x *folderRequest) { x.Boundary = "" },
		func(x *folderRequest) { x.Pick = []string{randomID()} },
	} {
		bad := q
		mutate(&bad)
		raw, _ := json.Marshal(bad)
		if parseFolderRequest(raw, &folderRequest{}) {
			t.Fatal("invalid review request")
		}
	}
	raw, _ := json.Marshal(q)
	if !parseFolderRequest(raw, &folderRequest{}) {
		t.Fatal("valid review")
	}
	for _, paths := range [][]string{nil, {"/"}, {"/var"}, {"/Configs"}, {"/Books/credential"}, {"/mnt/Inside"},
		{"/x", "/x"}, {"/child", "/child/next"}, {"/other", "/first"}, {"/dev-disk-by-id-123"},
		{"/$x"}, {"/dir/../etc"}, {"/dir\n"}, {"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h", "/i"}} {
		b, _ := json.Marshal(shareReview{Paths: paths})
		if _, ok := validShareReview(b); ok {
			t.Fatal("untrusted share reply")
		}
	}
	for _, invalid := range []string{`{"Paths":[]}`, `{"Paths":[],"Standard":false,"Standard":true}`, `{"Paths":[],"Standard":true,"Extra":0}`} {
		if _, ok := validShareReview([]byte(invalid)); ok {
			t.Fatal("ambiguous response")
		}
	}
	valid := []byte(`{"Paths":["/Archive/Photos"],"Standard":true}`)
	s, ok := validShareReview(valid)
	public, _ := json.Marshal(s)
	if !ok || strings.Contains(string(public), "Archive") {
		t.Fatal("review leaked into ordinary report")
	}
	if _, ok := validOptions(valid); ok {
		t.Fatal("review accepted as picker response")
	}
	if _, ok := validFolderReply(valid); ok {
		t.Fatal("review accepted as scan")
	}
}

func TestF12FolderScope(t *testing.T) {
	path := privateDir(t)
	for _, n := range []string{"A", "Bee", "Excluded", ".ssh", "@internal"} {
		dir := filepath.Join(path, n)
		if os.Mkdir(dir, 0700) != nil || os.WriteFile(filepath.Join(dir, "one"), make([]byte, 32768), 0600) != nil {
			t.Fatal("fixture")
		}
	}
	if os.Link(filepath.Join(path, "A", "one"), filepath.Join(path, "Bee", "link")) != nil || os.Symlink("../", filepath.Join(path, "Redirect")) != nil {
		t.Fatal("links")
	}
	fd, err := unix.Open(path, unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	var meta unix.Statx_t
	if unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_MNT_ID, &meta) != nil {
		t.Fatal("statx")
	}
	q := folderRequest{Token: randomID(), Instance: randomID()}
	list, limited, err := folderOptions(t.Context(), fd, q, fmt.Sprint(meta.Mnt_id))
	if err != nil || limited || len(list) != 3 || list[0].Name != "A" || list[1].Name != "Bee" {
		t.Fatal("not filtered")
	}
	var roots []folderRoot
	for _, v := range list[:2] {
		n, e := unix.Openat(fd, v.path, unix.O_PATH|unix.O_DIRECTORY, 0)
		if e != nil {
			t.Fatal(e)
		}
		defer unix.Close(n)
		roots = append(roots, folderRoot{n, v.Name})
	}
	s := walkRoots(t.Context(), fd, Scan{Folders: []Folder{}}, 100, true, func() bool { return true }, roots)
	if s.Partial || s.Entries != 3 || len(s.Folders) != 2 || len(s.Files) != 2 {
		t.Fatal("selection leaked or duplicate")
	}
	for _, f := range s.Files {
		if strings.Contains(f.Name, "Excluded") {
			t.Fatal("off-scope file")
		}
	}
	if !walkRoots(t.Context(), fd, Scan{}, 1, true, func() bool { return true }, roots).Partial {
		t.Fatal("budget reset")
	}
	if os.Rename(filepath.Join(path, "A"), filepath.Join(path, "Z")) != nil || os.Mkdir(filepath.Join(path, "A"), 0700) != nil {
		t.Fatal("replace")
	}
	next, _, _ := folderOptions(t.Context(), fd, q, fmt.Sprint(meta.Mnt_id))
	for i := range 132 {
		if os.Mkdir(filepath.Join(path, fmt.Sprintf("entry-%03d", i)), 0700) != nil {
			t.Fatal("large fixture")
		}
	}
	bounded, truncated, err := folderOptions(t.Context(), fd, q, fmt.Sprint(meta.Mnt_id))
	if err != nil || !truncated || len(bounded) != 128 {
		t.Fatal("unbounded folder picker")
	}
	if next[0].ID == list[0].ID {
		t.Fatal("replaced directory")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := folderOptions(ctx, fd, q, fmt.Sprint(meta.Mnt_id)); err == nil {
		t.Fatal("cancel ignored")
	}
}
