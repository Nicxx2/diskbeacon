package beacon

import (
	"path/filepath"
	"slices"
	"strings"
)

// Store only a small, connected subset of the walk. Totals and the hard-link
// ledger are shared with the existing scan. These labels are never inputs.
const maxBranches = 128

func (s *Scan) openBranch(parents []string) int {
	if len(s.Branches) >= maxBranches {
		s.Clipped = true
		return -1
	}
	path := strings.Join(parents, "/") + "/"
	if len(path) > 512 {
		s.Clipped = true
		return -1
	}
	s.Branches = append(s.Branches, Folder{Name: path})
	return len(s.Branches) - 1
}

func (s *Scan) finishBranches() {
	if len(s.Branches) == 0 {
		return
	}
	roots := map[string]bool{}
	for _, r := range s.Folders {
		roots[r.Name] = true
	}
	s.Branches = slices.DeleteFunc(s.Branches, func(b Folder) bool {
		name, _, _ := strings.Cut(b.Name, "/")
		return !roots[name+"/"]
	})
}

// The reader is untrusted. Parents must precede their children and the
// sum of sibling allocations may never exceed the parent's allocation.
func validBranches(s Scan) bool {
	if len(s.Branches) > maxBranches {
		return false
	}
	remaining := map[string]uint64{}
	for _, r := range s.Folders {
		remaining[r.Name] = r.Bytes
	}
	for _, b := range s.Branches {
		path, ok := strings.CutSuffix(b.Name, "/")
		if !ok || len(b.Name) > 512 || b.Previous != nil || !filepath.IsLocal(path) || filepath.Clean(path) != path {
			return false
		}
		parent, leaf := filepath.Split(path)
		if _, dup := remaining[b.Name]; dup || !inspectableLeaf(leaf) {
			return false
		}
		if n, ok := remaining[parent]; !ok || b.Bytes > n {
			return false
		}
		remaining[parent] -= b.Bytes
		remaining[b.Name] = b.Bytes
	}
	return true
}

func (s Scan) persistent() Scan {
	s.Files = nil
	s.Branches = nil
	s.Clipped = false
	return s
}
