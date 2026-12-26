package postgres

import (
	"slices"
	"testing"
)

func TestClipOpeningPreservesTupleOrder(t *testing.T) {
	codes := []string{"A", "B", "C", "D", "E", "F"}
	days := []int64{7, 10, 3, 30, 4, 1}
	prices := []string{"1", "2", "3", "4", "5", "6"}
	cs, ds, ps, lo, hi := clipOpening(codes, days, prices, 2, 10)
	if lo != 3 || hi != 10 || !slices.Equal(cs, []string{"A", "B", "C", "E"}) || !slices.Equal(ds, []int64{7, 10, 3, 4}) || !slices.Equal(ps, []string{"1", "2", "3", "5"}) || codes[3] != "D" || days[3] != 30 || prices[3] != "4" {
		t.Fatal(cs, ds, ps, lo, hi)
	}
	cs, ds, ps, _, _ = clipOpening(codes, days, prices, 12, 16)
	if len(cs)+len(ds)+len(ps) != 0 {
		t.Fatal("empty intersection returned records")
	}
}
