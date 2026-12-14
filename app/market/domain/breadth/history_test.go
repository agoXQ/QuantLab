package breadth

import (
	"fmt"
	"slices"
	"testing"
)

func TestHistory(t *testing.T) {
	rows := []Listing{{"bj1", "830001.BJ", "Old", "2020-01-01", "2025-01-01", "P"}, {"bj1", "920001.BJ", "New", "2025-01-01", "", "L"}, {"sh1", "600000.SH", "D", "2000-01-01", "2024-12-31", "D"}}
	a, e := Stocks("2024-12-31", rows)
	if e != nil || len(a) != 1 || a["830001.BJ"].Name != "Old" {
		t.Fatal("wrong historical name or delisting", e, a)
	}
	b, e := Stocks("2025-01-01", rows)
	if e != nil || b["920001.BJ"].ID != "bj1" || len(b) != 1 {
		t.Fatal("migration not preserved")
	}
	if _, e = Stocks("2024-12-31", append(rows, rows[0])); e == nil {
		t.Fatal("overlap")
	}
}
func TestIndexEvidence(t *testing.T) {
	for code, n := range map[string]int{"000300.SH": 300, "000905.SH": 500, "000852.SH": 1000} {
		h := IndexHistory{Code: code, Source: "provider", CoverageProof: "fixture-interval", From: "2024-11-29", Through: "2024-12-03"}
		for j := 0; j < n; j++ {
			h.Base = append(h.Base, fmt.Sprintf("%06d.SZ", j+1))
		}
		after := slices.Clone(h.Base)
		after[0] = "600001.SH"
		h.Changes = []Change{{Day: "2024-12-02", Source: "event", Add: after[:1], Drop: h.Base[:1], Snapshot: after}}
		m, e := Members("2024-12-02", h)
		if e != nil || len(m) != n || !slices.Contains(m, after[0]) || slices.Contains(m, h.Base[0]) {
			t.Fatal("wrong effective set", e)
		}
		if _, e = Members("2024-12-04", h); e == nil {
			t.Error("unproven interval")
		}
		h.Changes[0].Snapshot = h.Base
		if _, e = Members("2024-12-02", h); e == nil {
			t.Fatal("wrong same-size roster")
		}
		h.Changes = nil
		h.Through = ""
		if _, e = Members("2024-12-02", h); e == nil {
			t.Error("monthly forward fill")
		}
	}
}
