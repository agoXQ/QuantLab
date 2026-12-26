package replaymetrics

import (
	"sync"
	"testing"
)

func TestObservation(t *testing.T) {
	ctx, c := Observe(t.Context())
	_, other := Observe(t.Context())
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { Add(ctx, "source_scans", 1); Add(ctx, "source_rows", 20) })
	}
	wg.Wait()
	m := c.Snapshot()
	if m["source_scans"] != 2 || m["source_rows"] != 40 {
		t.Fatalf("lost repeated scans: %v", m)
	}
	m["source_scans"] = 0
	if c.Snapshot()["source_scans"] != 2 || len(other.Snapshot()) != 0 {
		t.Fatal("shared observation")
	}
}
