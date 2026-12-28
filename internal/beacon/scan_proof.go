package beacon

import (
	"path/filepath"
	"slices"
	"strings"
)

// Bind the private scan proof to the selected tree, independently of the
// capacity token. A hidden mount elsewhere still limits discovery, moves,
// notifications and automatic refresh. It cannot change this tree.
func treeProof(host, own mountTable, path string) string {
	if !safeShare(path) && !strings.HasPrefix(path, "/mnt/") && !strings.HasPrefix(path, "/media/") && !strings.HasPrefix(path, "/srv/") {
		return ""
	}
	if !childrenMatch(host, own, path) {
		return ""
	}
	// Walk the reader's parent chain back to its direct bind. The host may
	// cover that bind with a filesystem whose root lies above the shared path.
	var links []string
	for p := path; ; {
		b := own["/sources"+p]
		h := host.cover(p)
		if b.id == "" || h.id == "" || !own.visible(b) || !host.visible(h) || h.device != b.device || h.kind != b.kind ||
			b.root != filepath.Join(h.root, strings.TrimPrefix(p, h.point)) {
			return ""
		}
		links = append(links, digest(p, b.id, b.parent, b.root, b.device, b.kind, h.id, h.parent, h.point, h.root))
		if b.parent == own["/"].id {
			break
		}
		parent := own.cover(filepath.Dir(b.point))
		if !strings.HasPrefix(parent.point, "/sources/") || h.point != p || host.cover(filepath.Dir(p)).point != host.cover(strings.TrimPrefix(parent.point, "/sources")).point {
			return ""
		}
		p = strings.TrimPrefix(parent.point, "/sources")
	}
	// NO_XDEV excludes matched children, but changing those boundaries
	// invalidates a picker, a running walk and comparisons with older scans.
	for point, m := range host {
		if strings.HasPrefix(point, path+"/") {
			b := own["/sources"+point]
			links = append(links, digest(point, m.id, m.parent, m.device, m.root, m.kind, b.id, b.parent))
		}
	}
	slices.Sort(links)
	return digest("tree-v1", links)
}

func (r *hostReader) scanScopes(out *hostResult, entries []hostEntry, host, own mountTable, truncated bool) {
	if !r.insights {
		return
	}
	if truncated {
		out.Truncated = true
		return
	}
	out.Scopes = map[string]string{}
	for _, e := range entries {
		if e.Locked {
			continue
		}
		if e.Name == "System drive" {
			if !r.system {
				out.SystemIssue = "off"
				continue
			}
			areas, key, reason := sharedAreas(host, own)
			out.SystemIssue = reason
			if key == "" {
				continue
			}
			proofs := []string{}
			for _, a := range areas {
				proof := treeProof(host, own, strings.TrimPrefix(a.Path, "/sources"))
				if proof == "" {
					out.SystemIssue = "conflict"
					break
				}
				proofs = append(proofs, proof)
			}
			if out.SystemIssue == "" {
				out.System = key
				out.Scopes[e.Token] = digest("system-scan-v1", e.Token, key, proofs)
			}
		} else if canInspect(e.Name, e.Filesystem) {
			if proof := treeProof(host, own, strings.TrimPrefix(e.path, "/sources")); proof != "" {
				out.Scopes[e.Token] = proof
			}
		}
	}
}

func (h hostResult) validScopes() bool {
	if h.Truncated && (!h.Limited || len(h.Items) != 64 || h.System != "" || len(h.Scopes) != 0 || h.SystemIssue != "") {
		return false
	}
	if !h.Insights && (h.Truncated || h.System != "" || h.SystemIssue != "" || len(h.Scopes) != 0) {
		return false
	}
	if h.System != "" && (!validDigest(h.System) || h.SystemIssue != "") {
		return false
	}
	switch h.SystemIssue {
	case "", "off", "missing", "conflict":
	default:
		return false
	}
	count := 0
	system := false
	for _, item := range h.Items {
		key, ok := h.Scopes[item.Token]
		if item.Name == "System drive" {
			system = true
			if (h.System != "") != ok {
				return false
			}
		}
		if ok {
			if item.Locked || !validDigest(key) || !scanCapability(item.Name, item.Filesystem, h.System) {
				return false
			}
			count++
		}
	}
	return count == len(h.Scopes) && (system || h.System == "" && h.SystemIssue == "")
}

func (r *hostReader) matchesScan(q folderRequest) bool {
	if !validDigest(q.Boundary) {
		return false
	}
	h, err := r.answer("verify")
	return err == nil && h.Insights && h.Scopes[q.Token] == q.Boundary && (q.System == "" || h.System == q.System)
}

func (d discoveryView) scanBlock(x location) string {
	switch {
	case !d.Host:
		return "manual"
	case d.Unavailable || d.Refreshing:
		return "waiting"
	case needsAccess(x):
		return "access"
	case !d.Insights:
		return "disabled"
	case !canInspect("mnt", x.Filesystem):
		return "unsupported"
	case d.truncated:
		return "limit"
	case x.Name == "System drive" && d.systemIssue != "":
		return d.systemIssue
	case !validDigest(d.scopes[x.ref]) || !scanCapability(x.Name, x.Filesystem, d.scopeKey(x.Name)):
		return "conflict"
	}
	return ""
}
