package tests

import (
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
)

func TestDecisionPostgresClaim(t *testing.T) {
	fx := openPg(t)
	repo := pg.NewJobRepository(fx.db)
	ctx := ctxBg()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	c := backtestjob.DefaultConfig()
	c.DecisionPolicy = &backtestjob.DecisionPolicy{Version: 1, MaxPositions: 5, Steps: []float64{.4, .6}, AddRule: "CLOSE>10"}
	c.Normalize()
	j := &backtestjob.BacktestJob{UserID: 1, StrategyID: 1, Formula: "CLOSE>0", FormulaProfile: "tdx_daily_v1", Universe: []string{"000001"}, Benchmark: "000300", InitialCapital: 100000, Range: vo.DateRange{Start: now, End: now.AddDate(0, 0, 3)}, Config: c, Status: vo.JobStatusQueued, CreatedAt: now}
	if err := repo.Create(ctx, j); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, j.ID)
	if err != nil || got.Config.DecisionPolicy == nil || got.Config.DecisionPolicy.Steps[0] != .4 {
		t.Fatal(err, "missing policy")
	}
	if _, err := fx.db.ExecContext(ctx, "INSERT INTO backtest_order(job_id,stock_code,side,quantity,status,submitted_at) VALUES($1,'000001','BUY',100,'PENDING',$2)", j.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := got.MarkRunning(now); err != nil {
		t.Fatal(err)
	}
	if ok, err := repo.ClaimRun(ctx, got); !ok || err != nil {
		t.Fatal(ok, err)
	}
	var n int
	if err := fx.db.QueryRowContext(ctx, "SELECT count(*) FROM backtest_order WHERE job_id=$1", j.ID).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if ok, err := repo.ClaimRun(ctx, got); ok || err != nil {
		t.Fatal("duplicate claim", ok, err)
	}
}

func TestPlanPostgres(t *testing.T) {
	fx := openPg(t)
	ctx := ctxBg()
	repo := pg.NewJobRepository(fx.db)
	c := planConfig(t)
	c.Normalize()
	now := time.Now().UTC()
	j := &backtestjob.BacktestJob{UserID: 1, StrategyID: 1, VersionID: 4, Formula: "CLOSE>0", FormulaProfile: "tdx_daily_v1", Universe: []string{"000001"}, Benchmark: "000300", InitialCapital: 100000, Range: vo.DateRange{Start: now, End: now.AddDate(0, 0, 3)}, Config: c, Status: vo.JobStatusQueued, CreatedAt: now}
	if err := repo.Create(ctx, j); err != nil {
		t.Fatal(err)
	}
	c.TradingPlan.BuySteps[1].Expression = "modified"
	got, err := repo.Get(ctx, j.ID)
	if err != nil || got.VersionID != 4 || !got.Config.ValidPolicy() || got.Config.TradingPlan.BuySteps[1].Expression != "second" {
		t.Fatal("changed snapshot", err)
	}
}
