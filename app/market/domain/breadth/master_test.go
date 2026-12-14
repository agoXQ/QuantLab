package breadth

import "testing"

func TestReconcileMaster(t *testing.T) {
	const day = "2026-12-11"
	refs := []Listing{{Code: "920113.BJ", From: day, Status: "L"}, {Code: "688496.SH", From: "2020-01-01", Until: day, Status: "D"}, {Code: "301639.SZ", From: "2026-12-20", Status: "L"}, {Code: "000001.SZ", From: "2010-01-01", Until: "2026-12-15", Status: "D", Name: "新名"}}
	raw := []Listing{{Code: "920113.BJ", Name: "上市"}, {Code: "688496.SH", Name: "退市"}, {Code: "301639.SZ", Name: "发行"}, {Code: "000001.SZ", Name: "旧名", From: "2010-01-01"}}
	x, e := ReconcileMaster(day, raw, refs)
	if e != nil || len(x) != 2 || x[0].From != day || x[1].Name != "旧名" || x[1].Until != "2026-12-15" {
		t.Fatalf("bad historical membership %v %v", x, e)
	}
	for _, bad := range [][]Listing{raw[:3], append(raw, raw[0]), append(raw, Listing{Code: "830001.BJ", Name: "未知迁码"}), append([]Listing{{Code: "920113.BJ", From: "2020-01-01", Name: "冲突"}}, raw[1:]...)} {
		if _, e := ReconcileMaster(day, bad, refs); e == nil {
			t.Error("accepted conflicting history", bad)
		}
	}
}
