package beacon

import (
	"strings"
	"testing"
	"time"
)

func TestA45BothBottlenecks(t *testing.T) {
	for _, older := range []string{"qb", "sab"} {
		for _, share := range []string{"stage", "final", "both", "neither"} {
			t.Run(older+"-"+share, func(t *testing.T) {
				now := time.Now()
				other := "qb"
				if older == "qb" {
					other = "sab"
				}
				a, b := splitSource(now, older, 52, 52), splitSource(now, other, 52, 52)
				if share == "stage" || share == "neither" {
					b.Drive.Pool = "other-final"
				}
				if share == "final" || share == "neither" {
					b.Temp.Pool = "other-stage"
				}
				a.Queue.Jobs = []remoteJob{{ID: "busy", Active: true, TempBytes: 20 * GB, FinalBytes: 20 * GB, Bytes: 40 * GB}}
				need := 30 * GB
				if older == "sab" {
					need *= 2
				}
				old := queued(older, "large", need)
				young := queued(other, "small", 4*GB)
				g := controller{waiting: []*submission{old, young}}
				rows := g.decide([]controlSource{a, b}, now)
				small := rows[len(rows)-1]
				if share == "neither" {
					if len(small.passed) != 0 {
						t.Fatal("unrelated admission counted")
					}
					return
				}
				if len(small.passed) != 1 || small.passed[0] != old.Token {
					t.Fatal("must count once on either constrained drive", small.passed)
				}
				for range 3 {
					g.admitted(small, now)
				}
				rows = g.decide([]controlSource{a, b}, now)
				if !strings.Contains(rows[len(rows)-1].Reason, "older") {
					t.Fatal("missed starvation guard")
				}
				old.Bytes = 200 * GB
				rows = g.decide([]controlSource{a, b}, now)
				if strings.Contains(rows[len(rows)-1].Reason, "older") {
					t.Fatal("oversized job blocked smaller work")
				}
			})
		}
	}
}
