package tests

import (
	"context"
	"fmt"
	queue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"testing"
	"time"

	appBacktest "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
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
		{"", 4},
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
		if job.FormulaProfile != "tdx_daily_v1" {
			t.Fatal("default job profile was not fixed")
		}
		if tc.profile == "" {
			original := *job
			original.ID = 0
			original.FormulaProfile = ""
			if err := deps.Jobs.Create(ctx, &original); err != nil {
				t.Fatal(err)
			}
			if err := svc.RunQueued(ctx, original.ID); formulaprofile.Reason(err) != formulaprofile.RetiredReason {
				t.Fatalf("unfrozen legacy delivery: %v", err)
			}
			stored, err := deps.Jobs.Get(ctx, original.ID)
			if err != nil || stored.Status != valueobject.JobStatusQueued || stored.StartedAt != nil {
				t.Fatalf("original mutated: %+v %v", stored, err)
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

func TestOriginalReplay(t *testing.T) {
	fx := openPg(t)
	mem := newFixture(t)
	repo := infraPg.NewJobRepository(fx.db)
	svc := appBacktest.NewService(appBacktest.Dependencies{
		Queue: queue.New(1), Jobs: repo, Orders: infraPg.NewOrderRepository(fx.db), Trades: infraPg.NewTradeRepository(fx.db),
		Portfolios: infraPg.NewPortfolioRepository(fx.db), Reports: infraPg.NewReportRepository(fx.db),
		Executor: mem.executor, Matching: infraMatching.NewNextOpenEngine(infraMatching.EngineConfig{}),
		MarketData: mem.provider, Publisher: infraEvent.Noop{}, Clock: func() time.Time { return mem.clock },
	})
	ctx := context.Background()
	days := daily(time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC), 12)
	bars := linearBars(days, 25, 0.4)
	for i := range bars {
		bars[i].StockCode = "000001"
	}
	source := &backtestjob.BacktestJob{UserID: 42, Formula: "C>0", FormulaProfile: "quantlab_v1", Universe: []string{"000001"}, InitialCapital: 100000, Range: valueobject.DateRange{Start: days[0], End: days[11]}, Config: backtestjob.DefaultConfig(), Status: valueobject.JobStatusCompleted, CreatedAt: days[11]}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(repo.Create(ctx, source))
	read := func(id int64) *backtestjob.BacktestJob { t.Helper(); j, err := repo.Get(ctx, id); must(err); return j }
	source = read(source.ID)
	must(repo.MigrateReplaySource(ctx, source.ID, ""))
	if m := read(source.ID).ReplayMigration; m == nil || m.Reason != "snapshot_unverifiable" {
		t.Fatalf("missing archive: %+v", m)
	}
	archive := backtestjob.ReplayArchive{SourceJobID: source.ID, UserID: source.UserID, OriginalCreatedAt: source.CreatedAt, Calendar: days, Adjustment: "none", Bars: map[string][]marketdata.Bar{"000001": bars}}
	bad := archive
	bad.Calendar = []time.Time{days[0], days[0]}
	if repo.RecordReplayArchive(ctx, source, bad) == nil {
		t.Fatal("accepted duplicate trading day")
	}
	bad = archive
	bad.UserID = 43
	if repo.RecordReplayArchive(ctx, source, bad) == nil {
		t.Fatal("accepted unrelated owner")
	}
	must(repo.RecordReplayArchive(ctx, source, archive))
	_, changeErr := fx.db.Exec("UPDATE backtest_job SET user_id=43 WHERE id=$1", source.ID)
	must(changeErr)
	must(repo.MigrateReplaySource(ctx, source.ID, ""))
	if m := read(source.ID).ReplayMigration; m.TargetJobID != 0 || m.Reason != "permission_denied" {
		t.Errorf("unbound archive transferred to another owner: %+v", m)
	}
	_, changeErr = fx.db.Exec("UPDATE backtest_job SET user_id=42 WHERE id=$1", source.ID)
	must(changeErr)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- repo.MigrateReplaySource(ctx, source.ID, "") }()
	}
	must(<-errs)
	must(<-errs)
	m := read(source.ID).ReplayMigration
	if m.Status != "queued" || m.TargetJobID == 0 {
		t.Fatalf("price-only replay: %+v", m)
	}
	target := read(m.TargetJobID)
	delivery, deliveryErr := repo.NextReplayDelivery(ctx)
	must(deliveryErr)
	if delivery != target.ID {
		t.Fatalf("delivery %d, target %d", delivery, target.ID)
	}
	if target.FormulaProfile != "tdx_daily_v1" || target.UserID != source.UserID || target.Formula != source.Formula {
		t.Fatal("incorrect target")
	}
	for _, user := range []int64{42, 43} {
		jobs, err := repo.List(ctx, backtestjob.ListQuery{UserID: user})
		must(err)
		n, err := repo.Count(ctx, backtestjob.ListQuery{UserID: user})
		must(err)
		if int(n) != len(jobs) || user == 42 && (n != 1 || jobs[0].ID != source.ID) || user == 43 && n != 0 {
			t.Fatalf("user %d list %v count %d", user, jobs, n)
		}
	}
	_, err := fx.db.Exec("UPDATE backtest_job SET status='RUNNING' WHERE id=$1", target.ID)
	must(err)
	must(svc.RunQueued(ctx, target.ID))
	if m := read(source.ID).ReplayMigration; m.Status != "failed" || m.Reason != "execution_failed" {
		t.Fatalf("interrupted: %+v", m)
	}
	_, err = svc.Retry(ctx, target.ID)
	must(err)
	_, err = svc.Cancel(ctx, target.ID, "cancel replay")
	must(err)
	must(svc.RunQueued(ctx, target.ID))
	if m := read(source.ID).ReplayMigration; m.Status != "cancelled" {
		t.Fatalf("cancel: %+v", m)
	}
	_, err = svc.Retry(ctx, target.ID)
	must(err)
	must(svc.RunQueued(ctx, target.ID))
	if j := read(target.ID); j.ReplayMigration.Status != "succeeded" {
		t.Fatalf("target: %+v", j)
	}
	if j := read(source.ID); j.Status != source.Status || j.FormulaProfile != "quantlab_v1" || j.ReplayMigration.Status != "succeeded" {
		t.Fatalf("original: %+v", j)
	}
	_, err = fx.db.Exec("UPDATE backtest_job SET user_id=43 WHERE id=$1", target.ID)
	must(err)
	if read(source.ID).ReplayMigration != nil || read(target.ID).ReplayMigration != nil {
		t.Fatal("leaked other owner task link")
	}
	if _, err := repo.ArchivedInput(ctx, target.ID); err == nil {
		t.Fatal("archive accessible after owner mismatch")
	}
	var count int
	must(fx.db.QueryRow("SELECT count(*) FROM backtest_job").Scan(&count))
	if count != 2 {
		t.Fatal("duplicate target")
	}
}
