package server

import (
	"encoding/json"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"testing"
)

func TestComparisonLevels(t *testing.T) {
	makeRun := func(n int, proof string) *evidence {
		j := &job.BacktestJob{Config: job.DefaultConfig(), Universe: []string{"A"}, DataVersion: "d", FormulaProfile: "tdx_daily_v1", Formula: "C", InitialCapital: 1, Benchmark: "000300"}
		j.Config.CoverageDigest = "base"
		j.Config.LookbackBars = n
		j.Config.Adjustment = "none"
		json.Unmarshal([]byte(`{"comparison_proof_v1":"`+proof+`"}`), &j.Config)
		return &evidence{j: j, complete: true, engine: engine, report: &report.PerformanceReport{EquityCurve: []report.EquityPoint{{}}}}
	}
	a, b := makeRun(60, "A"), makeRun(61, "A")
	b.j.Config.CoverageDigest = "warm"
	for _, x := range []struct {
		run  *evidence
		want string
	}{{a, "full"}, {b, "conditional"}, {makeRun(61, "B"), "incomparable"}, {makeRun(61, ""), "incomparable"}} {
		reasons, _ := compareInputs(a, x.run, nil)
		if got := comparisonLevel(a, x.run, reasons); got != x.want {
			t.Errorf("%v got %s want %s", reasons, got, x.want)
		}
	}
	for _, mutate := range []func(*evidence){
		func(z *evidence) { z.j.Config.CommissionRate += .01 },
		func(z *evidence) { z.j.Config.ComparisonProof = "actual-price-change" },
		func(z *evidence) { z.j.Universe = []string{"B"} },
		func(z *evidence) { z.j.Range.End = z.j.Range.End.AddDate(0, 0, 1) },
		func(z *evidence) { z.engine = "other" },
		func(z *evidence) { z.j.Config.RankingRule = "HIGH" },
	} {
		z := makeRun(60, "A")
		z.j.Formula = "C>1"
		for _, pair := range [][2]*evidence{{a, z}, {z, a}} {
			why, changes := compareInputs(pair[0], pair[1], []string{"formula_text"})
			if comparisonLevel(pair[0], pair[1], why) != "full" || len(changes) != 1 || changes[0] != "formula_text" {
				t.Fatal(why, changes)
			}
		}
		mutate(z)
		why, _ := compareInputs(a, z, []string{"formula_text"})
		if comparisonLevel(a, z, why) != "incomparable" {
			t.Errorf("uncontrolled change: %v", why)
		}
	}
	b.j.Config.CommissionRate += .01
	reasons, _ := compareInputs(a, b, nil)
	if comparisonLevel(a, b, reasons) != "incomparable" {
		t.Fatal("fee drift ignored")
	}
}
