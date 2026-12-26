package beacon

import (
	"errors"
	"slices"
	"time"
)

// Long views use actual time-stamped extrema of saved changes, never an
// average or a synthetic midnight reading. Keep today and 364 prior UTC days.
const trendDays = 365
const day = 24 * time.Hour

type trend struct {
	ID     string
	Points []Point
}

func midnight(t time.Time) time.Time { return t.UTC().Truncate(day) }

// The detailed week may start inside a day already summarised. Use an
// archived prefix only up to the first detailed observation. Thus the same
// operation also works on an older database with no summaries at all.
func dailyPoints(archive, recent []Point, at time.Time, completed bool) []Point {
	today := midnight(at)
	cutoff := today.Add(-(trendDays - 1) * day)
	out := make([]Point, 0, min(2*trendDays, len(archive)+len(recent)))
	var low, high Point
	flush := func() {
		if low.Total == 0 {
			return
		}
		if low.Time.After(high.Time) {
			out = append(out, high, low)
		} else if low.Time.Before(high.Time) {
			out = append(out, low, high)
		} else {
			out = append(out, low)
		}
	}
	if len(recent) > 0 {
		i, _ := slices.BinarySearchFunc(archive, recent[0].Time, func(p Point, t time.Time) int { return p.Time.Compare(t) })
		archive = archive[:i]
	}
	for _, seq := range [][]Point{archive, recent} {
		for _, p := range seq {
			if p.Time.Before(cutoff) {
				continue
			}
			if p.Time.After(at) || completed && !p.Time.Before(today) {
				break
			}
			if p.Total != low.Total {
				// A resize starts a separate comparison period.
				out = out[:0]
				low, high = p, p
			} else if midnight(p.Time) != midnight(low.Time) {
				flush()
				low, high = p, p
			} else {
				if p.Available < low.Available {
					low = p
				}
				if p.Available > high.Available {
					high = p
				}
			}
		}
	}
	flush()
	return out
}

func (s *State) loadDaily(id string) error {
	var points []Point
	if err := s.get("daily/"+id, &points); err != nil {
		return err
	}
	if len(points) > 2*trendDays {
		return errors.New("invalid capacity history length")
	}
	for i, p := range points {
		if p.Total == 0 || p.Available > p.Total || p.Time.IsZero() ||
			i > 0 && (!p.Time.After(points[i-1].Time) || p.Total != points[i-1].Total) ||
			i > 1 && midnight(p.Time) == midnight(points[i-2].Time) {
			return errors.New("invalid daily capacity history")
		}
	}
	s.daily[id] = points
	return nil
}

// Reads operate on immutable snapshots. Only return extended history after
// the usual eligibility and identity filters, for the one requested drive.
func (s *State) trendFor(d dashboard, id string, at time.Time) *trend {
	if _, ok := d.History[id]; !ok {
		return nil
	}
	i := slices.IndexFunc(d.Volumes, func(v View) bool { return v.ID == id })
	if i < 0 {
		return nil
	}
	v := d.Volumes[i]
	if v.State == "Stale" || v.State == "Unavailable" || v.Total == 0 || v.Good.IsZero() {
		return nil
	}
	s.mu.Lock()
	archive, recent := s.daily[id], s.history[id]
	s.mu.Unlock()
	points := dailyPoints(archive, recent, at, false)
	if len(points) > 0 && points[0].Total != v.Total {
		points = points[:0]
	}
	return &trend{id, points}
}
