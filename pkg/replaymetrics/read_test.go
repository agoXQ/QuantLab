package replaymetrics

import (
	"context"
	"testing"
)

func TestReadPartition(t *testing.T) {
	pool := []string{"zero", "a,b", "c", "end"}
	for _, tc := range []struct {
		name     string
		second   []string
		fail     bool
		complete int64
	}{
		{"ok", pool[2:], false, 1}, {"dup", pool[:2], false, 0}, {"bad_tail", pool[3:], false, 0}, {"empty", nil, false, 0}, {"failed", pool[2:], true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, c := Observe(t.Context())
			tr := BeginRead(ctx, ReadSpec{Requested: pool, Ordered: pool, Path: "packed", Start: "2021-01-01", End: "2025-12-31"})
			tr.StartBatch(pool[:2])
			tr.EndBatch(0, 0, 0, nil)
			tr.StartBatch(tc.second)
			var e error
			if tc.fail {
				e = context.Canceled
			}
			tr.EndBatch(2, 90, 92, e)
			tr.Complete()
			m := c.Snapshot()
			if m["source_sql"] != 2 || m["source_completed"] != tc.complete || m["source_invalid"] != 1-tc.complete || m["source_field_bytes"] != 90 || len(c.Reads()) != 1 || len(c.Reads()[0].Batches) != 2 {
				t.Fatalf("incomplete SQL proof or accepted invalid partition: %v", m)
			}
		})
	}
}
