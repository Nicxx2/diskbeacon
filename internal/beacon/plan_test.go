package beacon

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestQ03Q04Q05Q06AllExamples(t *testing.T) {
	b, e := os.ReadFile("../../tests/fixtures/admission.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []struct {
		ID        string
		Pools     map[string][4]*uint64
		Jobs      [][3]json.RawMessage
		Remaining map[string]*uint64
	}
	if e = json.Unmarshal(b, &cases); e != nil || len(cases) < 8 {
		t.Fatal(e)
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			pools := map[string]PoolBudget{}
			for id, p := range c.Pools {
				if p[0] == nil {
					pools[id] = PoolBudget{Unknown: true}
				} else {
					pools[id] = PoolBudget{*p[0] * GB, *p[1] * GB, *p[2] * GB, *p[3] * GB, false}
				}
			}
			var jobs []Job
			var decisions []string
			for _, j := range c.Jobs {
				var needs map[string]*uint64
				var want string
				if json.Unmarshal(j[1], &needs) != nil || json.Unmarshal(j[2], &want) != nil {
					t.Fatal("fixture")
				}
				job := Job{Need: map[string]uint64{}}
				for k, v := range needs {
					if v == nil {
						job.Unknown = true
						job.Need[k] = 0
					} else {
						job.Need[k] = *v * GB
					}
				}
				jobs = append(jobs, job)
				decisions = append(decisions, want)
			}
			got := plan(pools, jobs)
			if !reflect.DeepEqual(got, plan(pools, jobs)) {
				t.Fatal("nondeterministic")
			}
			for i, j := range got.Jobs {
				if j.Decision != decisions[i] {
					t.Fatal(i, j)
				}
			}
			for _, v := range c.Remaining {
				if v != nil {
					*v *= GB
				}
			}
			if !reflect.DeepEqual(got.Remaining, c.Remaining) {
				t.Fatal("wrong budget")
			}
		})
	}
}
func TestActiveWritersFirst(t *testing.T) {
	p := plan(map[string]PoolBudget{"x": {Free: 10}, "y": {Free: 5}}, []Job{
		{Need: map[string]uint64{"x": 1}}, {Need: map[string]uint64{"x": 9}}, {Need: map[string]uint64{"x": 2}, Active: true}, {Need: map[string]uint64{"y": 0}, Unknown: true, Active: true}})
	if *p.Remaining["x"] != 7 || p.Jobs[1].Decision != "hold" || p.Remaining["y"] != nil {
		t.Fatal(p)
	}
}
func FuzzBudget(f *testing.F) {
	f.Add(uint64(10), uint64(1), uint64(9))
	f.Add(^uint64(0), uint64(9), ^uint64(0))
	f.Fuzz(func(t *testing.T, free, reserve, n uint64) {
		p := plan(map[string]PoolBudget{"p": {Free: free, Reserve: reserve}}, []Job{{Need: map[string]uint64{"p": n}}})
		b := *p.Remaining["p"]
		if b > free || p.Jobs[0].Decision == "fit" && (b > ^uint64(0)-n || b+n != sub(free, reserve)) {
			t.Fatal(p)
		}
	})
}
