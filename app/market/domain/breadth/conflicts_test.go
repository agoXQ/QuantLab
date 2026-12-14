package breadth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestMasterConflict(t *testing.T) {
	const day = "2026-12-11"
	a := Listing{Code: "000016.SZ", From: "2020-01-01", Status: "L"}
	d := Listing{Code: "688496.SH", From: "2022-12-28", Until: day, Status: "D"}
	l := d
	l.Status = "L"
	raw := []Listing{{Code: a.Code, Name: "当日名"}, {Code: d.Code, Name: "退市股"}}
	refs := []Listing{a, a, d, l, d}
	first, e := ReconcileMaster(day, raw, refs)
	if e != nil || len(first) != 1 || first[0].Name != "当日名" {
		t.Fatalf("duplicate or boundary: %v %v", first, e)
	}
	slices.Reverse(refs)
	again, e := ReconcileMaster(day, raw, refs)
	if e != nil || !reflect.DeepEqual(first, again) {
		t.Fatal("order-dependent", again, e)
	}
	before, e := ReconcileMaster("2026-12-10", raw, refs)
	if e != nil || len(before) != 2 || before[1].Until != day || before[1].Status != "D" {
		t.Fatal("premature exclusion", before, e)
	}
	for _, field := range []string{"start", "end", "status", "unknown", "missing end"} {
		base, bad := a, a
		switch field {
		case "start":
			bad.From = "2019-01-01"
		case "end":
			// Two explicit dates remain a conflict even if D is supplied first.
			base.Until = "2026-12-12"
			bad.Until = day
			bad.Status = "D"
		case "status":
			bad.Status = "P"
		case "unknown":
			bad.Status = "X"
		case "missing end":
			bad.Status = "D"
		}
		for _, pair := range [][]Listing{{bad, base}, {base, bad}} {
			if _, e := ReconcileMaster(day, raw, append(pair, d)); !errors.Is(e, ErrEvidence) || !strings.Contains(e.Error(), a.Code) {
				t.Fatal(field, e)
			}
		}
	}
}

// Synthetic counts only. No security's observed live status is inferred here.
func TestLocalRoster(t *testing.T) {
	for _, tc := range []struct {
		day                    string
		active, future, issued int
	}{{"2026-09-11", 5562, 8, 0}, {"2026-12-11", 5583, 0, 3}} {
		t.Run(tc.day, func(t *testing.T) {
			var raw, refs []Listing
			for i := 1; i <= tc.active; i++ {
				c := fmt.Sprintf("%06d.SZ", i)
				s := Listing{Code: c, From: "2020-01-01", Status: "L"}
				if i == 1 && tc.issued > 0 {
					s.From = tc.day
				}
				refs = append(refs, s)
				if i <= 8 {
					refs = append(refs, s)
				}
				r := Listing{Code: c, From: s.From, Name: "当时名称"}
				if i == 1 && tc.issued > 0 {
					r.From = ""
				}
				raw = append(raw, r)
			}
			for i := 0; i < tc.future; i++ {
				c := fmt.Sprintf("60%04d.SH", i)
				refs = append(refs, Listing{Code: c, From: "2026-10-01", Status: "L"})
				raw = append(raw, Listing{Code: c, Name: "待上市"})
			}
			proof := map[string]string{}
			if tc.issued > 0 {
				refs = append(refs, Listing{Code: "688001.SH", From: "2020-01-01", Until: tc.day, Status: "D"})
				raw = append(raw, Listing{Code: "688001.SH", Name: "退市"})
				for i := 1; i <= tc.issued; i++ {
					c := fmt.Sprintf("30%04d.SZ", i)
					proof[c] = "synthetic-evidence"
					raw = append(raw, Listing{Code: c, Name: "发行阶段"})
				}
				_, e := ReconcileMaster(tc.day, raw, refs)
				if !errors.Is(e, ErrEvidence) {
					t.Fatal("missing evidence not blocked")
				}
				for code := range proof {
					if !strings.Contains(e.Error(), code) {
						t.Errorf("incomplete diagnostics for %s: %v", code, e)
					}
				}
			}
			x, e := ReconcileWithIssuance(tc.day, raw, refs, proof)
			if e != nil || len(x) != tc.active || x[0].Name != "当时名称" {
				t.Fatalf("unexpected roster %d %v", len(x), e)
			}
			if tc.issued > 0 {
				proof[x[0].Code] = "incorrect evidence"
				if _, e := ReconcileWithIssuance(tc.day, raw, refs, proof); !errors.Is(e, ErrEvidence) {
					t.Fatal("excluded first trading day")
				}
			}
			t.Log("historical", len(raw), "eligible", len(x))
		})
	}
}

func TestMasterConflictReport(t *testing.T) {
	var refs []Listing
	for i := 1; i <= 25; i++ {
		code := fmt.Sprintf("%06d.SZ", i)
		refs = append(refs, Listing{Code: code, From: "2019-01-01", Status: "L"}, Listing{Code: code, From: "2019-01-01", Status: "P"})
	}
	_, a := NormalizeMaster(refs)
	slices.Reverse(refs)
	_, b := NormalizeMaster(refs)
	if !errors.Is(a, ErrEvidence) || !errors.Is(b, ErrEvidence) || a.Error() != b.Error() || !strings.Contains(a.Error(), "(+5 more)") || strings.Contains(a.Error(), "000021.SZ") {
		t.Fatal("unstable or unbounded conflict list", a, b)
	}
}
