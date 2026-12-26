package beacon

// PoolBudget represents additional bytes. Unknown is contagious for active
// writers only. A waiting job with uncertain demand reserves no space.
type PoolBudget struct {
	Free, Reserve, Buffer, Committed uint64
	Unknown                          bool
}
type Job struct {
	Client, Name, Status string
	Need                 map[string]uint64
	Active, Unknown      bool
	Decision             string
}
type Plan struct {
	Jobs      []Job
	Remaining map[string]*uint64
}

func sub(n, m uint64) uint64 { return n - min(n, m) }
func plan(pools map[string]PoolBudget, jobs []Job) Plan {
	p := Plan{append([]Job{}, jobs...), map[string]*uint64{}}
	for k, b := range pools {
		if b.Unknown {
			p.Remaining[k] = nil
			continue
		}
		left := sub(sub(sub(b.Free, b.Reserve), b.Buffer), b.Committed)
		p.Remaining[k] = &left
	}
	// Resolve uncertainty before spending anything. A writer spanning
	// several pools can connect otherwise independent active jobs. Each
	// additional pass must invalidate at least one previously known pool.
	for changed := true; changed; {
		changed = false
		for _, j := range jobs {
			if !j.Active {
				continue
			}
			if len(j.Need) == 0 {
				for id := range p.Remaining {
					p.Remaining[id] = nil
				}
				break
			}
			unknown := j.Unknown
			for id := range j.Need {
				unknown = unknown || p.Remaining[id] == nil
			}
			if unknown {
				for id := range j.Need {
					if p.Remaining[id] != nil {
						p.Remaining[id] = nil
						changed = true
					}
				}
			}
		}
	}
	for _, active := range []bool{true, false} {
		for i := range p.Jobs {
			j := &p.Jobs[i]
			if j.Active != active {
				continue
			}
			unknown, short := j.Unknown || len(j.Need) == 0, false
			for id, n := range j.Need {
				b := p.Remaining[id]
				if b == nil {
					unknown = true
				} else if n > *b {
					short = true
				}
			}
			switch {
			case unknown:
				j.Decision = "review"
			case short:
				j.Decision = "hold"
			default:
				j.Decision = "fit"
			}
			if !unknown && (active || !short) {
				for id, n := range j.Need {
					b := p.Remaining[id]
					*b = sub(*b, n)
				}
			}
		}
	}
	return p
}
