package beacon

import (
	"sort"
	"strings"
	"time"
)

const processingWait = "SABnzbd is processing files. New starts and restarts will wait."

// All clients are planned together on a single snapshot. The ledger contains
// only additional demand. A proposed hold cannot fund a start in this round.
type controlSource struct {
	Kind, Mode, Client string
	Drive              View
	Buffer             uint64
	Queue              clientView
	Offline            bool
	VolumeID, TempID   string
	Temp               *View
}
type protectionRow struct {
	Token, Kind, Name, Status, Reason, Decision string
	Need, Available                             uint64
	CanResume, CanExclude, Waiting              bool
	Detached                                    bool `json:",omitempty"`
	AutoResume                                  bool `json:",omitempty"`
	ready                                       bool
	pauseAccess                                 accessStamp
	job                                         remoteJob
	file                                        *submission
	pool, client, route                         string
	Parts                                       []budgetPart `json:",omitempty"`
	passed                                      []string
}
type protectedPool struct {
	remaining, ceiling                      uint64
	free, reserve, buffer                   uint64
	dwell                                   int
	good                                    time.Time
	ready, critical, unknown, holding, live bool
}

func makePool(p *protectedPool, v View, buffer uint64, now time.Time) {
	reserve := v.Rules.Critical * GB
	if v.Rules.Unit == "%" {
		reserve = v.Total/100*v.Rules.Critical + (v.Total%100*v.Rules.Critical+99)/100
	}
	p.reserve = max(p.reserve, reserve)
	p.buffer = max(p.buffer, buffer)
	p.free = min(p.free, v.Available)
	p.dwell = max(p.dwell, v.Rules.Dwell)
	if p.good.IsZero() || v.Good.Before(p.good) {
		p.good = v.Good
	}
	stale := now.Before(v.Good) || now.Sub(v.Good) > time.Duration(min(30, v.Rules.Interval+4))*time.Second || now.Unix()-v.Good.Unix() > int64(min(30, v.Rules.Interval+4))
	if stale || v.Pinned || v.Total == 0 || v.Pool == "" || !v.RequireMount || !v.Marker || v.State != "Normal" && v.State != "Critical" && v.State != "Recovering" && v.State != "Warning" {
		p.unknown = true
	}
	if v.State == "Critical" {
		p.critical = true
	}
	if v.State != "Normal" || v.Rules.compare(v.Capacity, v.Rules.Recovery) < 0 || v.Inodes > 0 && percentCmp(v.FreeInodes, v.Inodes, 7) < 0 {
		p.ready = false
	}
	p.remaining = sub(sub(p.free, p.reserve), p.buffer)
	p.ceiling = p.remaining
}

func remoteToken(s controlSource, j remoteJob) string { return digest(s.Kind, s.Client, j.ID, j.Stamp) }
func (g *controller) decide(sources []controlSource, now time.Time) []protectionRow {
	g.overrideOverflow = false
	pools := ledger{}
	byKind := map[string]controlSource{}
	// Every job for one client uses the same verified route for this
	// decision. Never carry the fingerprint over to the next observation.
	routes := map[string]string{}
	active, eligible := 0, 0
	uncertainDestination := false
	for _, s := range sources {
		byKind[s.Kind] = s
		routes[s.Kind] = s.route()
		for _, v := range s.drives() {
			p := pools[v.Pool]
			if p == nil {
				p = &protectedPool{ready: true, free: ^uint64(0)}
				pools[v.Pool] = p
			}
			makePool(p, v, s.Buffer, now)
			p.live = p.live || s.Mode == "pause" || queueMode(s.Mode)
			// A partial identity can hide a duplicate, even on a paused row.
			// Keep accounting for writers but restart the dwell on this pool.
			if s.Queue.Processing || s.Queue.Blocked || s.Queue.IncompleteIdentity {
				p.ready = false
			}
		}
		// An out-of-scope destination can be a different configured
		// drive, including a peer's staging or extraction path.
		uncertainDestination = uncertainDestination || s.Queue.Processing
		for _, j := range s.Queue.Jobs {
			uncertainDestination = uncertainDestination || (j.Active && j.Unknown)
			if j.Active {
				active++
				if j.Eligible && s.Mode != "" && !s.Queue.Blocked {
					eligible++
				}
			}
		}
	}
	// Seed-only queues should not allocate two large slices of empty rows.
	rows := make([]protectionRow, 0, active+len(g.held)+len(g.waiting))
	candidates := make([]protectionRow, 0, eligible)
	stillHeld := map[string]string{}
	// Pinned, excluded and non-controllable writers always have first claim.
	for _, s := range sources {
		for _, j := range s.Queue.Jobs {
			if !j.Active && (!j.Paused || len(g.held) == 0) {
				continue
			}
			token := remoteToken(s, j)
			row := protectionRow{Token: token, Kind: s.Kind, Name: j.Name, Status: j.Status, Need: j.Bytes, job: j, pool: s.Drive.Pool, client: s.Client}
			row.route = routes[s.Kind]
			row.assign(s)
			j = row.job
			check := pools.check(&row, now)
			held := g.held[token] == s.Kind
			if held && !j.Paused {
				// A manual restart relinquishes control for this exact incarnation.
				delete(g.held, token)
				if !g.excluded[token] && len(g.excluded) >= exclusionLimit {
					// No command in this cycle. The caller persists any earlier
					// overrides from the same observation, then disarms.
					g.overrideOverflow = true
					return nil
				}
				g.excluded[token] = true
			}
			if j.Paused {
				if held && !g.excluded[token] {
					stillHeld[token] = s.Kind
					row.CanExclude = true
					row.Decision = "Held"
					row.AutoResume = g.mayRecover(s, row)
					if !row.AutoResume || check.unknown {
						delete(g.recovery, token)
						row.AutoResume = false
					}
					row.Reason = "Waiting for stable capacity"
					rows = append(rows, row)
				}
				continue
			}
			row.CanExclude = s.Mode != "" && j.Eligible && !g.excluded[token]
			if !row.CanExclude || s.Queue.Blocked || check.unknown || j.Unknown && !check.critical {
				row.Decision = "Review"
				switch {
				case g.excluded[token]:
					row.Reason = "Excluded or manually restarted"
				case s.Queue.Blocked:
					row.Reason = "Client paused or blocked"
				case check.unknown:
					row.Reason = "Drive or reading unverified"
				case j.Unknown:
					row.Reason = "Unbounded stage or destination"
				default:
					row.Reason = "Outside control scope"
				}
				if j.Unknown {
					for _, v := range s.drives() {
						pools[v.Pool].ready = false
					}
				} else {
					pools.charge(row)
				}
				rows = append(rows, row)
			} else {
				candidates = append(candidates, row)
			}
		}
	}
	// Only continuous observations can preserve a manual restart option.
	g.held = stillHeld
	for token := range g.recovery {
		if _, ok := stillHeld[token]; !ok {
			delete(g.recovery, token)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		// A simulated hold never reclaims capacity for a live peer.
		if (byKind[a.Kind].Mode == "preview") != (byKind[b.Kind].Mode == "preview") {
			return byKind[a.Kind].Mode == "preview"
		}
		if a.job.Priority != b.job.Priority {
			return a.job.Priority < b.job.Priority
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return false // preserve the observed order at equal priority
	})
	for _, r := range candidates {
		check := pools.check(&r, now)
		if check.critical || check.short {
			r.Decision = "Hold"
			r.Reason = "Exceeds remaining budget"
			if check.critical {
				r.Reason = "Critical storage pressure"
			}
			preview := byKind[r.Kind].Mode == "preview"
			if preview {
				r.Decision = "Would hold"
			}
			for _, part := range r.Parts {
				p := pools[part.pool]
				if preview && p.live {
					p.remaining = sub(p.remaining, part.Need)
				}
				p.holding = true
			}
		} else {
			pools.charge(r)
			r.Decision = "Continue"
			r.Reason = "Reserved in this plan"
		}
		rows = append(rows, r)
	}
	// Metadata kept outside the clients cannot have been paused by a user
	// there. Native restarts need a separate, uninterrupted private lease.
	for _, f := range g.waiting {
		s, ok := byKind[f.Kind]
		if !ok || !queueMode(s.Mode) || f.Client != s.Client {
			continue
		}
		r := protectionRow{Kind: f.Kind, Token: f.Token, Name: f.Name, Need: f.Bytes, Waiting: true, Status: "In DiskBeacon", pool: s.Drive.Pool, client: s.Client, file: f}
		r.route = routes[s.Kind]
		r.assign(s)
		for _, j := range s.Queue.Jobs {
			if f.Hash != "" && j.ID == f.Hash || strings.EqualFold(j.Name, f.Name) {
				r.Reason = "Matching job already exists"
				break
			}
		}
		rows = append(rows, r)
	}
	timers := map[string]fitWindow{}
	// A split job may be blocked on both drives. Count each later
	// admission once, even if it consumes both constrained pools.
	bypass := map[string][]budgetPart{}
	priority := map[string]bool{}
	for i := range rows {
		r := &rows[i]
		if !r.Waiting && r.Decision != "Held" {
			continue
		}
		window, ok := g.stable[r.Token]
		start := window.since
		if !ok || r.route != window.route || now.Before(start) {
			start = now
		}
		check := pools.check(r, start)
		delayed := false
		if r.Waiting {
			r.Decision = "Waiting"
			for pool := range priority {
				delayed = delayed || r.uses(pool)
			}
		}
		switch {
		case r.Waiting && r.Reason != "":
			continue
		case !r.Waiting && (!r.job.Eligible || r.job.Unknown || !queueMode(byKind[r.Kind].Mode) && byKind[r.Kind].Mode != "pause"):
			r.Reason = "Manual recovery only"
		case byKind["sab"].Queue.Processing:
			r.Reason = processingWait
		case uncertainDestination:
			r.Reason = "A writer or processing destination is unverified"
		case check.critical || check.unknown || !check.ready:
			r.Reason = "Check recovery, other writers and client state"
		case delayed:
			r.Reason = "Giving an older download up to two minutes to fit"
		case r.Need == 0 || check.short:
			r.Reason = "Needs more space"
			if r.Waiting && check.short && !check.oversize {
				d := g.deferred[r.Token]
				if !d.until.IsZero() && (!now.Before(d.until) || d.until.Sub(now) > 2*time.Minute) {
					delete(g.deferred, r.Token)
					d = deferral{}
				}
				if d.skips >= 3 {
					for _, part := range r.Parts {
						if part.Need > part.Available {
							priority[part.pool] = true
						}
					}
					r.Reason = "Waiting for active downloads to free capacity"
				} else {
					bypass[r.Token] = r.Parts
				}
			}
		default:
			if r.Waiting || r.AutoResume {
				pools.charge(*r)
				for older, parts := range bypass {
					for _, part := range parts {
						if part.Need > part.Available && r.uses(part.pool) {
							r.passed = append(r.passed, older)
							break
						}
					}
				}
			}
			timers[r.Token] = fitWindow{since: start, route: r.route}
			// Require at least one new disk observation, even for short dwell.
			if now.Sub(start) < check.dwell || !check.fresh {
				r.Reason = "Waiting for stable capacity"
			} else if r.AutoResume {
				r.ready = true
				r.Reason = "Stable fit. Rechecking private access"
			} else if r.Waiting {
				r.Decision = "Admit"
				r.Reason = "Stable fit"
			} else {
				r.CanResume = true
				r.Reason = "Fits now. Confirm a manual restart"
				if byKind[r.Kind].Mode == "managed" {
					r.Reason = "Automatic recovery unavailable. Check the client before resuming."
				}
			}
		}
	}
	// Capacity limits the UI action, never whether a writer consumes space
	// or is eligible for a protective hold. A later manual restart in this
	// observation may have consumed the last slot.
	if len(g.excluded) >= exclusionLimit {
		for i := range rows {
			rows[i].CanExclude = false
		}
	}
	g.stable = timers
	return rows
}
