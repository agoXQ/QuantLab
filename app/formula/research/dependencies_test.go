package research

import (
	"testing"

	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

func TestDailyRules(t *testing.T) {
	const profile = "tdx_daily_v1"
	const valid = "CLOSE>0"
	const future = "REFX(CLOSE,1)>0"
	p := &tradingplan.Plan{BuySteps: []*tradingplan.Step{{Expression: future}}, TrimSteps: []*tradingplan.Step{{Expression: "FILTER(CLOSE>OPEN,3)"}}}
	rules := Rules(valid, valid, valid, valid, valid, valid, valid, p)
	r := Analyze(t.Context(), profile, rules)
	if r.Ready || len(r.Issues) != 2 || r.Issues[0].Rule != "trading_plan.buy_steps[0].expression" || r.Issues[0].Reason != "FUTURE_REFERENCE" || r.Issues[0].Function != "REFX" || r.Issues[1].Rule != "trading_plan.trim_steps[0].expression" || r.Issues[1].Reason != "STATE_HISTORY_REQUIRED" {
		t.Errorf("%+v", r)
	}
	rules = rules[:7]
	clean := Analyze(t.Context(), profile, rules)
	if !clean.Ready || clean.Digest == r.Digest || clean.Digest != Analyze(t.Context(), profile, rules).Digest {
		t.Fatal(clean)
	}
	for i := range rules {
		copyRules := append([]Rule(nil), rules...)
		copyRules[i].Text = "REF(CLOSE,-1)>0"
		bad := Analyze(t.Context(), profile, copyRules)
		if bad.Ready || len(bad.Issues) != 1 || bad.Issues[0].Rule != rules[i].Path || bad.Issues[0].Reason != "FUTURE_REFERENCE" {
			t.Fatal(bad)
		}
	}
}

func TestNoUnfrozenSectionData(t *testing.T) {
	for _, text := range []string{"ADVANCE_RATIO()>0", "LIMIT_UP_COUNT()>0", "INDUSTRY_AVG(CLOSE)>0", "INDUSTRY_RANK(CLOSE)>0"} {
		r := Analyze(t.Context(), "tdx_daily_v1", []Rule{{Path: "selection", Text: text}})
		if r.Ready || len(r.Issues) != 1 || r.Issues[0].Reason != "DEPENDENCY_UNVERIFIED" {
			t.Errorf("%s: %+v", text, r)
		}
	}
}
