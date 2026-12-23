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
			if active && unknown {
				if len(j.Need) == 0 {
					for k := range p.Remaining {
						p.Remaining[k] = nil
					}
				}
				for k := range j.Need {
					p.Remaining[k] = nil
				}
			} else if !unknown && (active || !short) {
				for id, n := range j.Need {
					b := p.Remaining[id]
					*b = sub(*b, n)
				}
			}
		}
	}
	return p
}
