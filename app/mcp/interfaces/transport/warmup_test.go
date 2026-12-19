package transport

import "testing"

func TestWarmupGroups(t *testing.T) {
	item := func(v string, codes []string) any {
		return object{"strategy_id": "1", "version_id": v, "start": "2021-01-01", "end": "2025-12-31", "options": object{"universe": codes}}
	}
	a := []any{item("2", []string{"B", "A"}), item("3", []string{"A", "B"}), item("4", []string{"A"})}
	if n := len(warmupPeers(a, 0)); n != 2 {
		t.Fatalf("warmup group: got %d, want 2", n)
	}
}
