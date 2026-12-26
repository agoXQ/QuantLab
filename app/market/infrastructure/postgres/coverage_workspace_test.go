package postgres

import (
	"errors"
	"testing"

	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func TestCoverageRawReservation(t *testing.T) {
	db, q := coverageBatchFixture(t, 1000)
	tx := coverageView(t, db)
	ctx, m := replaymetrics.Observe(replaymetrics.WithTrial(t.Context(), "raw"))
	stop := errors.New("reject private spool")
	reserved := int64(0)
	sink := &stoppingRows{action: func() error {
		reserved = m.Snapshot()["source_raw_reserved"]
		return stop
	}}
	out, err := PreviewWithRows(ctx, db, tx, q, true, sink)
	c := m.Snapshot()
	if !errors.Is(err, stop) || out != nil || reserved <= 0 || reserved > 8<<20 || c["source_raw_released"] != reserved || c["source_completed"] != 0 || c["source_sql"] != 2 {
		t.Fatalf("reservation missing or leaked after stop: %v err=%v", c, err)
	}
}
func TestCoverageRawBudget(t *testing.T) {
	for _, tc := range []struct{ days, limit, want int }{
		{0, 8 << 20, 0}, {1, 0, 0}, {1, 1<<20 + 255, 0}, {1, 1<<20 + 256, 1}, {1, 8 << 20, 128}, {1910, 8 << 20, 15}, {int(^uint(0) >> 1), 8 << 20, 0},
	} {
		got, charge := coverageBudget(tc.days, tc.limit)
		if got != tc.want || charge > int64(tc.limit) || charge > coverageGroupLimit || (got == 0) != (charge == 0) {
			t.Fatalf("%v got size=%d charge=%d", tc, got, charge)
		}
	}
	ctx, m := replaymetrics.Observe(t.Context())
	defer func() {
		if held := coverageInUse.Load(); held != 0 {
			t.Fatalf("leak: %d", held)
		}
	}()
	ready := make(chan struct{})
	claims := make(chan *coverageWorkspace, 2)
	for range 2 {
		go func() { <-ready; claims <- acquireCoverageWorkspace(ctx, 0, 1910, 8<<20) }()
	}
	close(ready)
	a, b := <-claims, <-claims
	if a != nil {
		defer a.release(ctx)
	}
	if b != nil {
		defer b.release(ctx)
	}
	if (a == nil) == (b == nil) || m.Snapshot()["source_raw_process_peak"] > coverageProcessLimit {
		t.Fatalf("bad simultaneous reservations: %v", m.Snapshot())
	}
}

func TestCoverageRawBudgetFallback(t *testing.T) {
	db, q := coverageBatchFixture(t, 1000)
	execCoverage(t, db, "UPDATE trading_calendar SET trade_date=trade_date-1907 WHERE trade_date='2000-01-01'; INSERT INTO trading_calendar SELECT '2000-01-01'::date-d,false FROM generate_series(0,1906)d")
	tx := coverageView(t, db)
	hold := acquireCoverageWorkspace(t.Context(), 0, 1910, 8<<20)
	if hold == nil {
		t.Fatal("failed to reserve test workspace")
	}
	defer hold.release(t.Context())
	ctx, m := replaymetrics.Observe(replaymetrics.WithTrial(t.Context(), "raw"))
	out, e := PreviewWithRows(ctx, db, tx, q, true, new(observedRows))
	c := m.Snapshot()
	if e != nil || out == nil || c["source_reject_budget"] != 1 || c["source_path_packed"] != 1 || c["source_sql"] != 11 || c["source_completed"] != 1 || c["source_raw_reserved"] != 0 {
		t.Fatalf("unexpected fallback %v %v", c, e)
	}
}
