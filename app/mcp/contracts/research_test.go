package contracts

import "testing"

func TestResearchSchema(t *testing.T) {
	for _, tool := range []string{"strategy_preview", "strategy_save"} {
		p := Load().Tools[tool].Input().Properties
		plan := p["draft"].Properties["trading_plan"]
		if plan == nil || plan.Properties["buy_steps"] == nil || plan.Properties["buy_steps"].Items.Properties["ratio"] == nil || p["target"].Properties["mode"] == nil {
			t.Error(tool, "missing plan or target details")
		}
	}
	for tool, k := range map[string]string{"backtest_preview": "options", "backtest_compare": "objective", "backtest_report": "range"} {
		if len(Load().Tools[tool].Input().Properties[k].Properties) == 0 {
			t.Error(tool, k)
		}
	}
}

func TestExplicitPool(t *testing.T) {
	schema, err := Load().Tools["backtest_preview"].Input().Properties["options"].Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, codes := range []any{nil, []any{}, []any{"000001", "000001"}, []any{"000001.SZ"}, []any{1.0}} {
		if schema.Validate(map[string]any{"universe": codes}) == nil {
			t.Errorf("accepted invalid pool %v", codes)
		}
	}
}

func TestCapitalSchema(t *testing.T) {
	s, err := Load().Tools["backtest_preview"].Input().Properties["options"].Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(map[string]any{"initial_capital": 100000.01}); err != nil {
		t.Fatal("valid capital rejected", err)
	}
	for _, x := range []any{nil, 0.0, -1.0, 1e13, "10000"} {
		if s.Validate(map[string]any{"initial_capital": x}) == nil {
			t.Fatalf("accepted %v", x)
		}
	}
}

func TestFeeOptionsSchema(t *testing.T) {
	s, e := Load().Tools["backtest_preview"].Input().Properties["options"].Resolve(nil)
	if e != nil {
		t.Fatal(e)
	}
	if e := s.Validate(map[string]any{"commission_rate": 0.0002, "slippage_rate": 0.0, "min_commission": 0.0, "stamp_duty_rate": 0.0005, "stamp_duty_mode": "fixed"}); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []map[string]any{{"commission_rate": 0.0}, {"slippage_rate": 1.0}, {"min_commission": -0.01}, {"stamp_duty_rate": 1.1}, {"stamp_duty_mode": "wrong"}} {
		if s.Validate(bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestPreflightPollingAndQuality(t *testing.T) {
	schema, e := Load().Tools["backtest_preview"].Input().Properties["options"].Resolve(nil)
	if e != nil {
		t.Fatal(e)
	}
	if e := schema.Validate(map[string]any{"preflight_id": "430f67a5-335f-4c50-a5b9-976abc326396", "data_quality_mode": "research"}); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []map[string]any{{"data_quality_mode": "repair"}, {"data_quality_mode": nil}, {"preflight_id": "bad"}} {
		if schema.Validate(bad) == nil {
			t.Fatal(bad)
		}
	}
}

func TestRetryOption(t *testing.T) {
	s, e := Load().Tools["backtest_preview"].Input().Properties["options"].Resolve(nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Validate(map[string]any{"retry_of_job_id": "57"}); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []any{0, "0", "-4", "abc"} {
		if s.Validate(map[string]any{"retry_of_job_id": bad}) == nil {
			t.Fatal(bad)
		}
	}
}
