package breadth

import (
	"errors"
	"slices"
	"testing"
)

func TestDelistingPair(t *testing.T) {
	l := Listing{Code: "600012.SH", Status: "L", From: "2010-01-01", Name: "上市名"}
	d := l
	d.Status = "D"
	d.Until = "2025-06-03"
	d.Name = "退市名"
	pair := []Listing{l, d, l, d}
	for range 2 {
		got, e := NormalizeMaster(pair)
		if e != nil || len(got) != 1 || got[0].Status != "D" || got[0].Until != d.Until || got[0].Name != l.Name {
			t.Fatalf("dual status: %v %v", got, e)
		}
		slices.Reverse(pair)
	}
	a := Listing{Code: "600013.SH", Status: "L", From: "2021-01-01", Name: "其他"}
	raw := []Listing{a, {Code: l.Code, Name: "历史名", From: l.From}}
	for _, day := range []string{"2025-06-02", "2025-06-03", "2025-06-04"} {
		rows, e := ReconcileMaster(day, raw, []Listing{a, l, d})
		if e != nil {
			t.Fatal(e)
		}
		if day < d.Until {
			if len(rows) != 2 || rows[1].Name != "历史名" || rows[1].Until != d.Until {
				t.Fatal(rows)
			}
		} else if len(rows) != 1 || rows[0].Code != a.Code {
			t.Fatal(rows)
		}
	}
}
func TestDelistingRejectsAmbiguity(t *testing.T) {
	l := Listing{Code: "000010.SZ", Status: "L", From: "1992-01-01"}
	d := l
	d.Status = "D"
	d.Until = "2026-10-23"
	for _, tc := range []string{"dates", "start", "identity", "suspended", "no end", "invalid end", "duplicate D", "duplicate L", "same status name"} {
		t.Run(tc, func(t *testing.T) {
			x, y := l, d
			var extra []Listing
			switch tc {
			case "dates":
				x.Until = "2026-10-22"
			case "start":
				y.From = "1993-01-01"
			case "identity":
				y.ID = "different"
			case "suspended":
				x.Status = "P"
			case "no end":
				y.Until = ""
			case "invalid end":
				y.Until = "2026-02-30"
			case "duplicate D":
				z := y
				z.Until = "2026-10-24"
				extra = append(extra, z)
			case "duplicate L":
				z := x
				z.Until = y.Until
				extra = append(extra, z)
			case "same status name":
				z := x
				z.Name = "冲突"
				extra = append(extra, z)
			}
			for _, rows := range [][]Listing{append([]Listing{x, y}, extra...), append([]Listing{y, x}, extra...), append(extra, x, y)} {
				if _, e := NormalizeMaster(rows); !errors.Is(e, ErrEvidence) {
					t.Fatalf("unsafe merge %v", rows)
				}
			}
		})
	}
}
