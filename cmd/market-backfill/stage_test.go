package main

import "testing"

func TestStageHistory(t *testing.T) {
	for _, v := range []struct {
		api string
		row map[string]any
	}{
		{"stk_limit", map[string]any{"up_limit": 8.0, "down_limit": 10.0}},
		{"suspend_d", map[string]any{"suspend_type": "S", "suspend_timing": 1}},
		{"adj_factor", map[string]any{"adj_factor": -1.0}},
	} {
		v.row["trade_date"] = "20200102"
		v.row["ts_code"] = "600000.SH"
		if _, err := dailyKey(v.row, v.api, "20200102", "20200102"); err == nil {
			t.Error(v.api)
		}
	}
}
