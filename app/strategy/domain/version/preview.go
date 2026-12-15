package version

import (
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"strings"
)

// Preview validates expressions without inventing a persisted strategy ID.
func (v *StrategyVersion) Preview() (map[string]string, []string) {
	issues := []string{}
	src := map[string]string{"selection": "user", "ranking": "default", "buy": "missing", "sell": "missing", "position": "missing", "rebalance": "disabled", "risk": "disabled"}
	if strings.TrimSpace(v.FormulaText) == "" {
		src["selection"] = "missing"
		issues = append(issues, "formula_text required")
	}
	if v.RankingRule != "" {
		src["ranking"] = "user"
	}
	if v.RiskRule != "" {
		src["risk"] = "user"
	}
	if v.FormulaProfile != string(formulaprofile.TDXDailyV1) {
		issues = append(issues, "formula_profile must be tdx_daily_v1")
	}
	p := v.TradingPlan
	if p == nil {
		return src, append(issues, "trading_plan required")
	}
	if p.EntryMode != "" && len(p.BuySteps) > 0 {
		src["buy"] = "user"
	}
	if p.ExitMode != "" {
		src["sell"] = "user"
	}
	if p.PositionMode != "" && p.MaxPositions > 0 {
		src["position"] = "user"
	}
	if p.Rebalance != "" || v.RebalanceRule != "" {
		src["rebalance"] = "user"
	}
	if p.FreezeDrawdown > 0 || p.LiquidateDrawdown > 0 {
		src["risk"] = "user"
	}
	for _, steps := range [][]*tradingplan.Step{p.BuySteps, p.TrimSteps} {
		for _, step := range steps {
			if step == nil {
				return src, append(issues, "trading_plan empty step")
			}
		}
	}
	if err := v.validatePlan(); err != nil {
		issues = append(issues, err.Error())
	}
	return src, issues
}
