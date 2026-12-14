package breadth

import (
	"fmt"
	"slices"
	"testing"
)

func TestResolve(t *testing.T) {
	var input []Snapshot
	for pool, n := range map[string]int{"000300.SH": 300, "000905.SH": 500, "000852.SH": 1000} {
		s := Snapshot{Pool: pool, Day: "2026-08-31", Revision: 1}
		for i := 1; i <= n; i++ {
			s.Codes = append(s.Codes, fmt.Sprintf("%06d.SZ", i))
		}
		input = append(input, s)
		next := s
		next.Day = "2026-11-30"
		next.Revision = 2
		if n == 500 {
			next.Codes = next.Codes[:499]
		}
		if n == 1000 {
			next.Codes = slices.Clone(s.Codes)
			next.Codes[1] = next.Codes[0]
		}
		input = append(input, next)
		future := s
		future.Day = "2026-12-31"
		future.Revision = 5
		input = append(input, future)
	}
	timeline, e := Resolve(input)
	if e != nil {
		t.Fatal(e)
	}
	for pool, want := range map[string]string{"000300.SH": "2026-11-30", "000905.SH": "2026-08-31", "000852.SH": "2026-08-31"} {
		if timeline.At(pool, "2026-12-11").Day != want || timeline.At(pool, "2026-08-28").Day != "" || timeline.At(pool, "2026-08-31").Day != "2026-08-31" {
			t.Fatal("wrong historical snapshot", pool)
		}
	}
	withdrawn := Snapshot{Pool: "000300.SH", Day: "2026-11-30", Revision: 4, Withdrawn: true}
	timeline, e = Resolve(append([]Snapshot{withdrawn}, input...))
	if e != nil || timeline.At(withdrawn.Pool, "2026-12-11").Day != "2026-08-31" {
		t.Fatal("revived superseded roster")
	}
}
