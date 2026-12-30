package replaydata

import (
	"math"
	"sync"
	"testing"
	"time"
)

func TestParallelFilter(t *testing.T) {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	run := NewFilterRun("2026-12-01", "abc")
	run.Keep = 1
	for i := 0; i < 7; i++ {
		d := day.AddDate(0, 0, i)
		var wg sync.WaitGroup
		for range 24 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				result, e := run.Evaluate("A", d.Format(time.DateOnly), 2, 1, []time.Time{d}, 250)
				if e != nil || (result[0] == 1) != (i%3 == 0) {
					t.Error(i, e)
				}
			}()
		}
		wg.Wait()
	}
	if _, e := run.Evaluate("A", run.Start, 2, 1, []time.Time{day}, 250); e == nil {
		t.Fatal("stale mutation")
	}
	if len(run.States["A"].Outputs) != 1 || run.Check(run.Start, "other") == nil {
		t.Fatal("retention or ownership")
	}
	if left, _, v := FilterStep(1, false, 2, math.NaN()); left != 0 || v != -1 {
		t.Fatal("unknown during cooldown")
	}
}
