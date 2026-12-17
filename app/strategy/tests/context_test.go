package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/strategy/domain/version"
)

func TestContextRestrictions(t *testing.T) {
	v := version.StrategyVersion{StrategyID: 7, FormulaText: "CLOSE>0", FormulaProfile: "tdx_daily_v1", SellRule: "HOLD_DAYS>=4"}
	if err := json.Unmarshal([]byte(strings.Replace(planJSON, "external", "clear", 1)), &v); err != nil {
		t.Fatal(err)
	}
	if _, issues := v.Preview(); len(issues) > 0 {
		t.Errorf("valid sell: %v", issues)
	}
	v.FormulaText = "x:=HOLD_DAYS; x>0"
	if _, issues := v.Preview(); len(issues) == 0 || !strings.Contains(issues[0], "CONTEXT_NOT_ALLOWED") {
		t.Errorf("selection: %v", issues)
	}
}
