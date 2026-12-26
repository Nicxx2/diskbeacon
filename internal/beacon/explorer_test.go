package beacon

import (
	"context"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"strings"
	"testing"
	"time"
)

func TestF13Explorer(t *testing.T) {
	dir := privateDir(t)
	if os.MkdirAll(dir+"/Photo/Year/Trip", 0700) != nil || os.MkdirAll(dir+"/Photo/.hidden", 0700) != nil || os.WriteFile(dir+"/Photo/Year/Trip/item", make([]byte, 8192), 0600) != nil || os.WriteFile(dir+"/Photo/.hidden/no", make([]byte, 4096), 0600) != nil || os.Link(dir+"/Photo/Year/Trip/item", dir+"/Photo/Year/link") != nil {
		t.Fatal("fixture")
	}
	fd, err := unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	scan := func() Scan {
		return walkMetadata(context.Background(), fd, Scan{Folders: []Folder{}}, 1000, false, func() bool { return true })
	}
	s := scan()
	if s.Partial || len(s.Branches) != 2 || len(s.Files) != 1 || s.Branches[0].Name != "Photo/Year/" || s.Branches[0].Bytes != s.Files[0].Bytes || !validBranches(s) {
		t.Fatal(s)
	}
	if b, _ := json.Marshal(s.persistent()); strings.Contains(string(b), "Year") {
		t.Fatal("child name persisted")
	}
	n := scan()
	n.At = s.At.Add(time.Minute)
	compareScan(&n, s)
	if n.Branches[0].Previous == nil || *n.Branches[0].Previous != s.Files[0].Bytes {
		t.Fatal(n)
	}
	for i := range 160 {
		if os.Mkdir(fmt.Sprintf("%s/Photo/item%03d", dir, i), 0700) != nil {
			t.Fatal("fixture")
		}
	}
	n = scan()
	if n.Partial || !n.Clipped || len(n.Branches) != maxBranches || !validBranches(n) {
		t.Fatal("detail limit changed scan")
	}
}
func TestF14ExplorerBoundary(t *testing.T) {
	good := Folder{Name: "A/B/", Bytes: 10}
	accept := func(list ...Folder) bool {
		b, _ := json.Marshal(Scan{Folders: []Folder{{Name: "A/", Bytes: 10}}, Branches: list})
		_, ok := validFolderReply(b)
		return ok
	}
	if !accept(good, Folder{Name: "A/B/C/", Bytes: 9}) || accept(good, good) || accept(good, Folder{Name: "A/C/", Bytes: 1}) || accept(Folder{Name: "A/B/", Bytes: 11}) || accept(make([]Folder, maxBranches+1)...) {
		t.Fatal("inconsistent folder data")
	}
	for _, p := range []string{"A", "A/../", "A/.ssh/", "A/secret/", "A/Q/child/", "A//child/", "B/folder/", "A/" + strings.Repeat("x", 515) + "/"} {
		if accept(Folder{Name: p, Bytes: 1}) {
			t.Fatal("unsafe name accepted")
		}
	}
}
