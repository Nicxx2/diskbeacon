package beacon

import "time"

// One entry per physical pool. Identical pools must never receive separate
// copies of the same free space, even with multiple mount names.
type budgetPart struct {
	Name, Role      string
	Need, Available uint64
	pool            string
}

func (s controlSource) drives() []View {
	if s.Temp == nil {
		return []View{s.Drive}
	}
	return []View{s.Drive, *s.Temp}
}

func (s controlSource) route() string {
	if s.Temp == nil {
		return digest(s.Client, s.Drive.Pool)
	}
	return digest(s.Client, s.Drive.Pool, s.Temp.Pool)
}

func (s controlSource) revision(p Provider) string {
	if s.Temp == nil {
		return digest(s.Drive.Rules, p)
	}
	return digest(s.Drive.Rules, s.Temp.Rules, p)
}

func (a *App) routeCurrent(sources []controlSource, r protectionRow) bool {
	expanded := allDrives(sources)
	for _, part := range r.Parts {
		if !a.poolCurrent(expanded, part.pool) {
			return false
		}
	}
	return len(r.Parts) > 0
}

func (s controlSource) shares(other controlSource) bool {
	for _, v := range s.drives() {
		for _, w := range other.drives() {
			if v.Pool == w.Pool {
				return true
			}
		}
	}
	return false
}

// Use the same preflight and final freshness barrier for every affected
// alias. A single volume can be referenced by more than one client.
func allDrives(sources []controlSource) []controlSource {
	var expanded []controlSource
	for _, s := range sources {
		expanded = append(expanded, s)
		if s.Temp != nil {
			s.Drive = *s.Temp
			s.Temp = nil
			expanded = append(expanded, s)
		}
	}
	return expanded
}

func (r *protectionRow) assign(s controlSource) {
	final := budgetPart{Name: s.Drive.Name, Role: "Download", Need: r.Need, pool: s.Drive.Pool}
	if s.Temp == nil {
		r.Parts = []budgetPart{final}
		return
	}
	work, out := r.job.TempBytes, r.job.FinalBytes
	if r.Waiting {
		work, out = r.file.Bytes, r.file.Bytes
		if s.Kind == "sab" {
			work, out = work/2, out/2
		}
	}
	if out == 0 || work == 0 || work > ^uint64(0)-out {
		// Even an unknown size must retain every mapping for critical
		// holds and their before-dispatch freshness checks.
		r.job.Unknown = true
		work, out = 0, 0
	}
	r.Need = out + work
	if s.Drive.Pool == s.Temp.Pool {
		final.Role, final.Need = "Temporary + final", r.Need
		r.Parts = []budgetPart{final}
		return
	}
	final.Role, final.Need = "Final", out
	r.Parts = []budgetPart{{Name: s.Temp.Name, Role: "Temporary", Need: work, pool: s.Temp.Pool}, final}
}

type capacityCheck struct {
	ready, critical, unknown, short, oversize, fresh bool
	dwell                                            time.Duration
	bottleneck                                       string
}

type ledger map[string]*protectedPool

// Evaluate the entire route before committing any bytes. Available is a
// per-drive value in Parts. Keep the primary value for single-drive clients.
func (p ledger) check(r *protectionRow, start time.Time) capacityCheck {
	c := capacityCheck{ready: true, fresh: true}
	for i := range r.Parts {
		part := &r.Parts[i]
		pool := p[part.pool]
		part.Available = pool.remaining
		c.critical = c.critical || pool.critical
		c.unknown = c.unknown || pool.unknown
		c.ready = c.ready && pool.ready && !pool.holding
		c.dwell = max(c.dwell, time.Duration(pool.dwell)*time.Second)
		c.fresh = c.fresh && pool.good.After(start)
		c.oversize = c.oversize || part.Need > pool.ceiling
		if part.Need > pool.remaining {
			c.short = true
			c.bottleneck = part.pool
		}
	}
	r.Available = r.Parts[0].Available
	return c
}

func (p ledger) charge(r protectionRow) {
	for _, part := range r.Parts {
		pool := p[part.pool]
		pool.remaining = sub(pool.remaining, part.Need)
	}
}

type deferral struct {
	skips int
	until time.Time
}

// Count real subsequent admissions only, never polls, previews or failures.
// A short, bounded window lets competing commitments drain. Oversized files
// that could not fit even without those commitments never block the queue.
func (g *controller) admitted(r protectionRow, now time.Time) {
	if g.deferred == nil {
		g.deferred = map[string]deferral{}
	}
	delete(g.deferred, r.Token)
	for _, token := range r.passed {
		d := g.deferred[token]
		d.skips++
		if d.skips == 3 {
			d.until = now.Add(2 * time.Minute)
		}
		g.deferred[token] = d
	}
}

func (r protectionRow) uses(pool string) bool {
	for _, p := range r.Parts {
		if p.pool == pool {
			return true
		}
	}
	return false
}
