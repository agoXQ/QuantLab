package svc

import (
	"encoding/json"
	"strings"
	"testing"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

func TestResearchRuleReadiness(t *testing.T) {
	j := &job.BacktestJob{Formula: "X:=MA(AMOUNT,5); REF(X,1)>0", FormulaProfile: "tdx_daily_v1"}
	if r := PrepareCoverage(t.Context(), j, ""); r != "" || j.Config.LookbackBars != 6 || !j.Config.RequiresAmount {
		t.Fatalf("plan %s %+v", r, j.Config)
	}
	b, _ := json.Marshal(j.Config)
	if !strings.Contains(string(b), "dependency_digest") {
		t.Error("missing frozen dependency_digest")
	}
	j.Config.TradingPlan = &tradingplan.Plan{TrimSteps: []*tradingplan.Step{{Expression: "FILTER(CLOSE>OPEN,3)"}}}
	before := j.Config.DependencyDigest
	report, r := PrepareResearch(t.Context(), j, "")
	if report.Ready || len(report.Issues) != 1 || report.Issues[0].Reason != "STATE_HISTORY_REQUIRED" || report.Issues[0].Rule != "trading_plan.trim_steps[0].expression" || j.Config.DependencyDigest != before {
		t.Fatalf("invalid rejection %+v", report)
	}
	if r != "DEPENDENCY_UNVERIFIED" {
		t.Fatalf("unexpected %q", r)
	}
}
