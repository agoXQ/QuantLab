package decision

import "testing"

func TestPriority(t *testing.T) {
	for _, tc := range []struct {
		i    Intent
		r    Risk
		want int64
	}{
		{Intent{Current: 300, Add: 100}, Risk{Liquidate: true}, 0},
		{Intent{Current: 300, Add: 100}, Risk{Freeze: true}, 300},
		{Intent{Current: 300, Trim: true, Reduce: 100, Rebalanced: true, Reweight: 400}, Risk{}, 200},
		{Intent{Current: 300, Trim: true, Reduce: 100}, Risk{Freeze: true}, 200},
		{Intent{Current: 300, Exit: true, Add: 200}, Risk{}, 0},
		{Intent{Current: 300, Removed: true, Add: 200}, Risk{}, 0},
		{Intent{Current: 300, Add: 100}, Risk{}, 400},
	} {
		if got, _ := tc.i.Target(tc.r); got != tc.want {
			t.Errorf("%+v got %d", tc, got)
		}
	}
}
func TestBudget(t *testing.T) {
	b := Book{"A": {Limit: 2000}}
	if b.Free(3000) != 1000 {
		t.Error("pending entry did not reserve entire budget")
	}
	b.Settle("A", 100, 805)
	if b.Free(2195) != 1000 || b["A"].Stage != 1 {
		t.Error("fee or stage")
	}
	b.Settle("A", -50, 0)
	if b["A"].Cost != 402.5 || b["A"].Shares != 50 {
		t.Error("partial sale")
	}
	b.Settle("A", -50, 0)
	if len(b) != 0 {
		t.Error("release")
	}
	b["B"] = Budget{Limit: 2000}
	b.Settle("B", 0, 0)
	if len(b) != 0 {
		t.Error("rejection")
	}
}
func TestSchedule(t *testing.T) {
	if Select(Risk{}, "", 0, 100) || Select(Risk{}, "weight", 1, 100) || !Select(Risk{}, "rotate", 0, 0) || Select(Risk{Freeze: true}, "", 1, 10) || !Select(Risk{}, "", 1, 10) {
		t.Error("wrong selection schedule")
	}
	for n := 0; n < 2; n++ {
		got := Eligible([]string{"A", "B", "C"}, 1, func(c string) bool { return n > 0 && c == "B" })
		if len(got) != n || n > 0 && got[0] != "B" {
			t.Error("skip and retry")
		}
	}
}
