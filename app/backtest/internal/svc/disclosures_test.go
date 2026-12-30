package svc

import (
	"strings"
	"testing"
)

func TestDisclosureGuard(t *testing.T) {
	report := `{"ts_code":"300750.SZ","actual_date":"2026-07-25","segments":[{"bz_item":"电池","segment_type":"I","end_date":"20260630","ts_code":"300750.SZ","update_flag":"0"}]}`
	business := func(s string) string {
		v, _ := provedBusiness([]byte(s), "300750.SZ", "2026-06-30", "2026-07-26")
		return v
	}
	if business(report) != "电池" {
		t.Fatal("missing original")
	}
	for _, bad := range []string{`"0"`, "2026-07-25", "20260630", "actual_date", "300750.SZ", "bz_item"} {
		if business(strings.Replace(report, bad, map[string]string{`"0"`: `"1"`, "2026-07-25": "2026-07-26"}[bad], 1)) != "" {
			t.Fatal(bad)
		}
	}
	cash := `{"ts_code":"000617.SZ","ex_date":"20261225","div_proc":"实施","imp_ann_date":"2026-12-17","record_date":"2026-12-24","stock_per_share":0,"stk_div":0,"cash_div_tax":0.055,"cash_per_share":0.055}`
	valid := func(s string) bool { _, _, ok := provedDividend([]byte(s), "000617.SZ", "2026-12-25"); return ok }
	if !valid(cash) {
		t.Fatal("missing original")
	}
	for from, to := range map[string]string{"20261225": "20261224", "2026-12-17": "2026-12-25", "imp_ann_date": "ann_date", "record_date": "missing", "实施": "预案", "0.055": "0.05", "stk_div": "missing"} {
		if valid(strings.Replace(cash, from, to, 1)) {
			t.Fatal(from)
		}
	}
}
