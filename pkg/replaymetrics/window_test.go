package replaymetrics

import (
	"context"
	"testing"
)

func TestWindowSinkIsLocalAndSynchronous(t *testing.T) {
	base, c := Observe(t.Context())
	var events []WindowStats
	ctx := WithWindowSink(base, func(phase string, s WindowStats) {
		if phase != "decode" {
			t.Fatalf("unexpected %q", phase)
		}
		events = append(events, s)
	})
	if !HasWindowSink(ctx) || HasWindowSink(base) || HasWindowSink(nil) {
		t.Fatal("observer activation leaked across attempts")
	}
	s := WindowStats{Rows: 60, Capacity: 60, Materialized: 60, Moved: 96, Parts: 4}
	EmitWindow(base, "ignore", s)
	EmitWindow(WithWindowSink(ctx, nil), "ignore", s)
	EmitWindow(context.Background(), "ignore", s)
	EmitWindow(nil, "ignore", s)
	EmitWindow(ctx, "decode", s)
	s.Moved = 54
	EmitWindow(ctx, "decode", s)
	if len(events) != 2 || events[0].Moved != 96 || events[1].Moved != 54 || events[1].Materialized != 60 {
		t.Fatalf("missing or aliased per-window copy counts: %+v", events)
	}
	if len(c.Snapshot()) != 0 {
		t.Fatal("phase data mixed with legacy counters")
	}
	if n := testing.AllocsPerRun(100, func() { EmitWindow(base, "decode", s) }); n != 0 {
		t.Fatalf("disabled sink allocated %v times", n)
	}
}
