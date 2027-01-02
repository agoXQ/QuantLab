package transport

import "testing"

func TestExclusionPartition(t *testing.T) {
	requested := []string{"000001", "000002", "000792"}
	b := object{"version": 1, "candidate_count": 3, "excluded_count": 1, "excluded_symbols": []string{"000792"}, "checked_pool_count": 2}
	d := object{"requested_universe": requested, "requested_universe_count": 3, "quality_warning": "bias", "excluded_count": 1, "excluded_symbols": []string{"000002"}, "universe_count": 1, "universe": []string{"000001"}, "backtest_exclusion": b}
	if !researchPoolConfirmed(d, requested) {
		t.Error("valid three-way partition rejected")
	}
	for _, code := range []string{"000001", "000002", "600145", ""} {
		b["excluded_symbols"] = []string{code}
		if researchPoolConfirmed(d, requested) {
			t.Errorf("accepted %q", code)
		}
	}
}
func TestStrictExclusionPartition(t *testing.T) {
	requested := []string{"000792", "600000"}
	b := object{"version": 1, "candidate_count": 2, "excluded_count": 1, "excluded_symbols": []string{"000792"}, "checked_pool_count": 1}
	d := object{"requested_universe": requested, "requested_universe_count": 2, "universe_count": 1, "universe": []string{"600000"}, "backtest_exclusion": b}
	if !poolConfirmed(d, requested, nil) {
		t.Error("strict mode rejected verified exclusions")
	}
	b["checked_pool_count"] = 2
	if poolConfirmed(d, requested, nil) {
		t.Error("inconsistent count accepted")
	}
}
