package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	appBacktest "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	infraEvent "github.com/agoXQ/QuantLab/app/backtest/infrastructure/event"
	infraMatching "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	infraPg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
)

// TestPostgres_EndToEndRun exercises the full backtest engine against the
// real Postgres repositories. The Formula evaluator and market provider
// reuse the in-memory fixtures so the test stays focused on persistence:
// a successful run must read back its job, report, trades, and snapshots
// without losing fidelity through the JSON / array round-trips.
func TestPostgres_EndToEndRun(t *testing.T) {
	fx := openPg(t)
	mem := newFixture(t)

	clock := func() time.Time { return mem.clock }
	svc := appBacktest.NewService(appBacktest.Dependencies{
		Jobs:       infraPg.NewJobRepository(fx.db),
		Orders:     infraPg.NewOrderRepository(fx.db),
		Trades:     infraPg.NewTradeRepository(fx.db),
		Portfolios: infraPg.NewPortfolioRepository(fx.db),
		Reports:    infraPg.NewReportRepository(fx.db),
		Executor:   mem.executor,
		Matching:   infraMatching.NewNextOpenEngine(infraMatching.EngineConfig{}),
		MarketData: mem.provider,
		Publisher:  infraEvent.Noop{},
		Clock:      clock,
	})

	start := time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC)
	calendar := daily(start, 12)
	bars := linearBars(calendar, 25, 0.4)
	mem.provider.SetBars("000001", bars)
	mem.provider.SetCalendar(calendar)
	mem.formula.SetBars("000001", formulaBars(bars))
	mem.formula.SetFinancials("000001", map[string]float64{"ROE": 25})

	created, err := svc.Create(context.Background(), appBacktest.CreateBacktestRequest{
		UserID:         1,
		Formula:        "ROE > 0",
		Universe:       []string{"000001"},
		InitialCapital: 100_000,
		Range:          valueobject.DateRange{Start: calendar[0], End: calendar[len(calendar)-1]},
		Config: backtestjob.Config{
			RebalanceFrequency: valueobject.RebalanceWeekly,
			MaxPositionCount:   1,
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Job.ID == 0 {
		t.Fatal("expected generated job id")
	}

	res, err := svc.Run(context.Background(), created.Job.ID)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Job.Status != valueobject.JobStatusCompleted {
		t.Fatalf("expected COMPLETED, got %s", res.Job.Status)
	}
	if res.Report == nil || res.Report.TradeCount == 0 {
		t.Fatalf("expected non-empty report, got %+v", res.Report)
	}

	gotJob, err := svc.Get(context.Background(), created.Job.ID)
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if gotJob.Status != valueobject.JobStatusCompleted {
		t.Errorf("expected COMPLETED on reload, got %s", gotJob.Status)
	}
	gotReport, err := svc.GetReport(context.Background(), created.Job.ID)
	if err != nil {
		t.Fatalf("get report: %v", err)
	}
	if gotReport.TradeCount == 0 {
		t.Errorf("expected positive trade count, got %+v", gotReport)
	}
	gotTrades, err := svc.GetTrades(context.Background(), created.Job.ID)
	if err != nil {
		t.Fatalf("get trades: %v", err)
	}
	if len(gotTrades) == 0 {
		t.Errorf("expected trades to round-trip, got 0")
	}
	gotSnaps, err := svc.GetSnapshots(context.Background(), created.Job.ID)
	if err != nil {
		t.Fatalf("get snapshots: %v", err)
	}
	if len(gotSnaps) != len(calendar) {
		t.Errorf("expected %d snapshots, got %d", len(calendar), len(gotSnaps))
	}
}

func TestPostgres_QueuedReplayKeepsFormulaProfile(t *testing.T) {
	db := openPg(t).db
	fx := newFixture(t)
	days := daily(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 8)
	bars := linearBars(days, 10, 0)
	for i, closePrice := range []float64{8, 9, 9, 11, 12, 13, 14, 15} {
		bars[i].Close = closePrice
		bars[i].Low = min(bars[i].Open, closePrice)
		bars[i].High = max(bars[i].Open, closePrice)
	}
	fx.provider.SetBars("000001", bars)
	fx.provider.SetCalendar(days)
	fx.formula.SetBars("000001", formulaBars(bars))

	ctx := context.Background()
	deps := fx.deps
	deps.Jobs = infraPg.NewJobRepository(db)
	for _, tc := range []struct {
		profile  string
		tradeDay int
	}{
		{"tdx_daily_v1", 4},
		{"", 6},
	} {
		svc := appBacktest.NewService(deps)
		res, err := svc.Create(ctx, appBacktest.CreateBacktestRequest{
			UserID: 1, Formula: "LONGCROSS(C,O,2)", FormulaProfile: tc.profile,
			Universe: []string{"000001"}, InitialCapital: 100_000,
			Range:  valueobject.DateRange{Start: days[0], End: days[len(days)-1]},
			Config: backtestjob.Config{RebalanceFrequency: valueobject.RebalanceDaily, MaxPositionCount: 1},
		})
		if err != nil {
			t.Fatal(err)
		}
		job := res.Job
		if err := job.MarkRunning(fx.clock); err != nil {
			t.Fatal(err)
		}
		if err := job.MarkFailed(fx.clock, "first worker failed"); err != nil {
			t.Fatal(err)
		}
		if err := job.MarkQueued(fx.clock); err != nil {
			t.Fatal(err)
		}
		if err := deps.Jobs.Update(ctx, job); err != nil {
			t.Fatal(err)
		}
		if tc.profile == "" {
			if _, err := db.ExecContext(ctx, "UPDATE backtest_job SET formula_profile='' WHERE id=$1", job.ID); err != nil {
				t.Fatal(err)
			}
		}
		worker := appBacktest.NewService(deps)
		if err := worker.RunQueued(ctx, job.ID); err != nil {
			t.Fatal(err)
		}
		snapshots, err := worker.GetSnapshots(ctx, job.ID)
		if err != nil || len(snapshots) != len(days) {
			t.Fatalf("profile %q replay snapshots missing: %v, %v", tc.profile, len(snapshots), err)
		}
		for i, snapshot := range snapshots {
			if (len(snapshot.Positions) > 0) != (i >= tc.tradeDay) {
				t.Fatalf("profile %q unexpected position on %s, expected first position on %s", tc.profile, snapshot.TradeDate.Format(time.DateOnly), days[tc.tradeDay].Format(time.DateOnly))
			}
		}
		trades, err := worker.GetTrades(ctx, job.ID)
		if err != nil || len(trades) == 0 || !trades[0].TradeTime.Equal(days[tc.tradeDay].Add(90*time.Minute)) {
			t.Fatalf("profile %q should fill at the historical open: %+v (%v)", tc.profile, trades, err)
		}
		orders, err := worker.GetOrders(ctx, job.ID)
		if err != nil || len(orders) == 0 || !orders[0].SubmittedAt.Equal(days[tc.tradeDay-1].Add(7*time.Hour)) {
			t.Fatalf("profile %q should submit at the historical close: %+v (%v)", tc.profile, orders, err)
		}
	}
}

type fixtureDailySnapshot string

func (f *fixtureDailySnapshot) LatestDailySnapshot(context.Context) (string, error) {
	return string(*f), nil
}

type fixtureIndicatorRevision string

func (f *fixtureIndicatorRevision) LatestIndicatorRevision(context.Context) (string, error) {
	return string(*f), nil
}

type jobSnapshotProbe struct {
	want          string
	wantIndicator string
	calls         int
	next          domexec.StrategyExecutor
}

func (p *jobSnapshotProbe) Execute(ctx context.Context, req domexec.Request) (*domexec.Result, error) {
	p.calls++
	if req.DailySnapshotID != p.want {
		return nil, fmt.Errorf("replay read daily snapshot %q, want %q", req.DailySnapshotID, p.want)
	}
	if req.IndicatorRevision != p.wantIndicator || req.OwnerID != 1 {
		return nil, fmt.Errorf("replay used indicator revision %q or caller %d", req.IndicatorRevision, req.OwnerID)
	}
	return p.next.Execute(ctx, req)
}

func TestPostgres_PinnedDailySnapshotSurvivesRetry(t *testing.T) {
	db := openPg(t).db
	fx := newFixture(t)
	days := daily(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 5)
	fx.provider.SetCalendar(days)
	fx.provider.SetBars("000001", linearBars(days, 10, 0))
	ctx := context.Background()
	snapshot := fixtureDailySnapshot("7")
	indicator := fixtureIndicatorRevision("13")
	probe := &jobSnapshotProbe{want: string(snapshot), wantIndicator: "13", next: fx.executor}
	deps := fx.deps
	deps.Jobs = infraPg.NewJobRepository(db)
	deps.Executor = probe
	deps.DailySnapshots = &snapshot
	deps.IndicatorVersions = &indicator
	svc := appBacktest.NewService(deps)

	created, err := svc.Create(ctx, appBacktest.CreateBacktestRequest{
		UserID: 1, Formula: "C>0", FormulaProfile: "tdx_daily_v1", Universe: []string{"000001"},
		InitialCapital: 100000, Range: valueobject.DateRange{Start: days[0], End: days[len(days)-1]},
	})
	if err != nil || created.Job.DailySnapshotID != "7" || created.Job.IndicatorRevision != "13" {
		t.Fatalf("snapshot not captured: %+v (%v)", created, err)
	}
	job := created.Job
	if err := job.MarkRunning(fx.clock); err != nil {
		t.Fatal(err)
	}
	if err := job.MarkFailed(fx.clock, "fixture retry"); err != nil {
		t.Fatal(err)
	}
	if err := job.MarkQueued(fx.clock); err != nil {
		t.Fatal(err)
	}
	if err := deps.Jobs.Update(ctx, job); err != nil {
		t.Fatal(err)
	}
	snapshot = "9"
	indicator = "17"
	if err := appBacktest.NewService(deps).RunQueued(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	got, err := deps.Jobs.Get(ctx, job.ID)
	if err != nil || got.DailySnapshotID != "7" || got.IndicatorRevision != "13" || probe.calls == 0 {
		t.Fatalf("fixed snapshot was not replayed: job=%+v calls=%d err=%v", got, probe.calls, err)
	}
}
