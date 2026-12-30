package svc

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"testing"
)

func TestAlignedPlan(t *testing.T) {
	t.Setenv("FORWARD_ENABLED", "true")
	t.Setenv("FORWARD_WORKER_ENABLED", "false")
	t.Setenv("FORWARD_RPC_SECRET", "01234567890123456789012345678901")
	sc := &ServiceContext{DB: &sql.DB{}, MarketDataDB: &sql.DB{}, StrategyResolver: &versionFixture{}}
	sc.startForward(nil, nil)
	invalid := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: "C>0", Config: job.DefaultConfig()}
	invalid.Config.SellRule = "REFX(C,1)>0"
	if err := sc.Forward.Prepare(t.Context(), invalid); err == nil || forward.ProblemFor(err) == nil || forward.ProblemFor(err).Slot != "sell" {
		t.Fatalf("missing sell diagnosis: %v", err)
	}

	for _, f := range []string{"C>0", "INDEX_CLOSE('000300')>SECURITY('000300.SZ',CLOSE)", "FILTER(CLOSE>OPEN,3)"} {
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: f, Config: job.DefaultConfig()}
		if err := sc.Forward.Prepare(context.Background(), j); err != nil || j.Config.DependencyDigest == "" {
			t.Errorf("%s: plan rejected %v", f, err)
		}
	}
}

func TestForwardCatalog(t *testing.T) {
	t.Setenv("FORWARD_ENABLED", "true")
	t.Setenv("FORWARD_WORKER_ENABLED", "false")
	t.Setenv("FORWARD_RPC_SECRET", "01234567890123456789012345678901")
	sc := &ServiceContext{DB: &sql.DB{}, MarketDataDB: &sql.DB{}, StrategyResolver: &versionFixture{}}
	sc.startForward(nil, nil)
	for _, formula := range []string{"MA(C,2)>0", "REF(C,1)>0", "HHV(C,2)>0", "LLV(C,2)>0", "CROSS(C,O)", "SUM(C,2)>0", "COUNT(C>O,2)>0", "STD(C,2)>0", "EVERY(C>O,2)", "EXIST(C>O,2)", "MAX(C,O)>0", "MIN(C,O)>0", "ABS(C)>0", "ROUND(C)>0", "RANK(C)>0", "PERCENT_RANK(C)>0", "UNIVERSE_AVG(C)>0", "FILTER(C>O,3)", "INDEX_CLOSE('000300')>0", "SECURITY('600001.SH',CLOSE)>0"} {
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: formula, Config: job.DefaultConfig()}
		r, history, why := executionRequirements(t.Context(), j, "none")
		if why != "" {
			t.Errorf("invalid catalog sample %s %s %+v", formula, why, r.Issues)
			continue
		}
		if err := sc.Forward.Prepare(t.Context(), j); err != nil || j.Execution == nil || j.Execution.History != history || r.Digest != j.Config.DependencyDigest {
			t.Errorf("plan mismatch %s %v", formula, err)
		}
	}
	for _, f := range []string{"IF(C>O,1,0)>0", "ADVANCE_RATIO()>0", "LIMIT_UP_COUNT()>0", "INDUSTRY_AVG(C)>0", "REFX(C,1)>0"} {
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: f, Config: job.DefaultConfig()}
		_, why := PrepareResearch(t.Context(), j, "none")
		if why == "" || sc.Forward.Prepare(t.Context(), j) == nil {
			t.Errorf("unverified input allowed: %s", f)
		}
	}
}
