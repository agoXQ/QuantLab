package svc

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"os"
	"testing"
	"time"
)

type auditResolver struct {
	snap *strategysync.StrategySnapshot
}

func (v auditResolver) Resolve(context.Context, int64, int64) (*strategysync.StrategySnapshot, error) {
	return v.snap, nil
}
func (v auditResolver) ForwardAvailable(context.Context, int64) (bool, error) { return true, nil }
func TestReleaseWindow(t *testing.T) {
	var a []json.RawMessage
	if json.Unmarshal([]byte(os.Getenv("QL_RUN_FIXTURE")), &a) != nil || len(a) != 2 {
		t.Fatal("fixture")
	}
	var j job.Config
	var spec struct {
		Text string `json:"formula_text"`
	}
	if json.Unmarshal(a[0], &j) != nil || json.Unmarshal(a[0], &spec) != nil {
		t.Fatal("input")
	}
	var dates []string
	if json.Unmarshal([]byte(os.Getenv("QUOTE_DATES")), &dates) != nil || len(dates) != 305 {
		t.Fatal("dates")
	}
	plan := &job.BacktestJob{Config: j, Formula: spec.Text, FormulaProfile: "tdx_daily_v1"}
	plan.Range.Start, _ = time.Parse(time.DateOnly, "2025-12-26")
	plan.Range.End, _ = time.Parse(time.DateOnly, "2026-12-25")
	rpt, history, why := executionRequirements(t.Context(), plan, "none")
	t.Log("backtest input periods", rpt.Bars, "listing history", history, "reason", why)
	if why != "" || history || rpt.Bars != 61 {
		t.Fatal("window mismatch")
	}
	qs := map[string]float64{}
	for _, d := range dates {
		qs[d] = 1
	}
	qs[dates[0]] = 0
	_, fail := referenceWindows(qs, map[string]string{dates[0]: "NOT_PUBLISHED"}, "2025-12-26", rpt.Bars, false)
	t.Log("without first quote", dates[0], fail)
	if fail != "REFERENCE_WARMUP_GAP" {
		t.Fatal("expected missing warmup")
	}
	qs[dates[0]] = 1
	_, fail = referenceWindows(qs, map[string]string{}, "2025-12-26", rpt.Bars, false)
	if fail != "" {
		t.Fatal(fail)
	}
	withExchange(t, spec.Text, true, func(db *sql.DB, s *forward.Service) {
		s.Resolver = auditResolver{&strategysync.StrategySnapshot{StrategyID: 1, VersionID: 92, AuthorID: 7, VersionNo: "V92", FormulaProfile: "tdx_daily_v1", FormulaText: spec.Text, TradingPlan: j.TradingPlan, BuyRule: j.BuyRule, SellRule: j.SellRule, RiskRule: j.RiskRule, PositionRule: j.PositionRule, RankingRule: j.RankingRule, RebalanceRule: j.RebalanceRule}}
		if _, err := db.Exec("delete from market_ingest.session where trade_date>'2026-12-30';create table market_ingest.forward_calendar(source text,exchange text,trade_date date,is_open bool)"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("insert into market_ingest.forward_calendar select 'daoshare','SSE',key::date,value::boolean from jsonb_each_text($1::jsonb)", os.Getenv("PLAN_DAYS")); err != nil {
			t.Fatal(err)
		}
		s.Now = func() time.Time { return time.Date(2026, 12, 31, 8, 0, 0, 0, time.FixedZone("CN", 28800)) }
		p := map[string]any{"strategy_id": "1", "version_id": "92", "start_date": "2026-12-31", "capital": "300000", "mode": "private"}
		out, e := s.Call(t.Context(), 7, "preview", "", p)
		if e != nil {
			t.Fatal(e)
		}
		t.Log(out["first_close"], out["earliest_open"], out["rules"])
		if out["first_close"] != "2026-12-31T15:00:00+08:00" || out["earliest_open"] != "2027-01-04T09:30:00+08:00" {
			t.Fatal("cross-year preview")
		}
		var n int
		if db.QueryRow("select count(*) from forward_accounts").Scan(&n) != nil || n != 0 {
			t.Fatal("unexpected account")
		}
	}, false)
}
