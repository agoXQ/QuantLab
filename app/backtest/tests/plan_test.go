package tests

import (
	"encoding/json"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"strings"
	"testing"
)

func planConfig(t *testing.T) job.Config {
	c := job.Config{SellRule: "clear", CommissionRate: 1e-20}
	if err := json.Unmarshal([]byte(`{"trading_plan":{"version":2,"entry_mode":"direct","position_mode":"equal","max_positions":2,"exit_mode":"staged","buy_steps":[{"ratio":0.4},{"ratio":0.3,"expression":"second"},{"ratio":0.3,"expression":"third"}],"trim_steps":[{"ratio":0.5,"expression":"firstTrim"},{"ratio":0.5,"expression":"secondTrim"}]}}`), &c); err != nil {
		t.Fatal(err)
	}
	return c
}
func TestPlanSnapshot(t *testing.T) {
	c := planConfig(t)
	c.Normalize()
	data, _ := json.Marshal(c)
	if !strings.Contains(string(data), "secondTrim") || c.DecisionPolicy == nil || c.DecisionPolicy.Version != 2 {
		t.Fatal("plan lost or downgraded")
	}
}
func TestPlanReplay(t *testing.T) {
	s := &scriptedDecision{signals: func(f string, d int) string {
		switch f {
		case "select":
			return "ABC"
		case "second":
			if d >= 3 {
				return "A"
			}
		case "third":
			return "AB"
		case "firstTrim":
			if d >= 5 {
				return "AB"
			}
		case "secondTrim":
			if d >= 6 {
				return "AB"
			}
		case "clear":
			if d == 6 {
				return "B"
			}
		}
		return ""
	}}
	r, err := replayDecision(t, s, planConfig(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Trades) != 8 || s.calls["third"] != 1 || s.calls["secondTrim"] != 1 {
		t.Fatalf("expected 2 entries, 2 adds, 3 trims, 1 clear; got %d %v", len(r.Trades), s.calls)
	}
}
