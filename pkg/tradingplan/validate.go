package tradingplan

import (
	"fmt"
	"google.golang.org/protobuf/proto"
	"math"
	"strings"
)

func (p *Plan) Clone() *Plan {
	if p == nil {
		return nil
	}
	return proto.Clone(p).(*Plan)
}
func (p *Plan) Validate(buy, sell, position, rebalance string) error {
	if p == nil {
		return nil
	}
	invalid := func(path string) error { return fmt.Errorf("trading_plan.%s 配置无效", path) }
	if p.Version != 2 {
		return invalid("version")
	}
	has := func(s string) bool { return strings.TrimSpace(s) != "" }
	if p.EntryMode != "direct" && p.EntryMode != "signal" || (p.EntryMode == "signal") != has(buy) {
		return invalid("entry_mode")
	}
	if p.ExitMode != "clear" && p.ExitMode != "staged" && p.ExitMode != "external" || (p.ExitMode != "external") != has(sell) || (p.ExitMode == "staged") != (len(p.TrimSteps) > 0) {
		return invalid("exit_mode")
	}
	if len(p.BuySteps) == 0 || len(p.BuySteps) > 5 {
		return invalid("buy_steps")
	}
	if len(p.TrimSteps) > 5 {
		return invalid("trim_steps")
	}
	total := 0.
	for i, s := range p.BuySteps {
		if s == nil || !(s.Ratio > 0 && s.Ratio <= 1) || (i > 0) != has(s.Expression) {
			return invalid(fmt.Sprintf("buy_steps[%d]", i))
		}
		total += s.Ratio
	}
	if math.Abs(total-1) > 1e-9 {
		return invalid("buy_steps.ratio")
	}
	for i, s := range p.TrimSteps {
		if s == nil || !(s.Ratio > 0 && s.Ratio < 1) || !has(s.Expression) {
			return invalid(fmt.Sprintf("trim_steps[%d]", i))
		}
	}
	if p.MaxPositions < 1 {
		return invalid("max_positions")
	}
	if p.PositionMode != "equal" && p.PositionMode != "fixed" && p.PositionMode != "formula" || (p.PositionMode == "formula") != has(position) {
		return invalid("position_mode")
	}
	if !(p.BudgetRatio >= 0 && p.BudgetRatio <= 1) || (p.PositionMode == "fixed") != (p.BudgetRatio > 0) {
		return invalid("budget_ratio")
	}
	if p.Rebalance != "" && p.Rebalance != "weight" && p.Rebalance != "rotate" {
		return invalid("rebalance")
	}
	if p.Period != "" && p.Period != "daily" && p.Period != "weekly" && p.Period != "monthly" || has(rebalance) && p.Period != "" || (p.Rebalance != "") != (p.Period != "" || has(rebalance)) {
		return invalid("period")
	}
	if !(p.FreezeDrawdown >= 0 && p.FreezeDrawdown <= 1) {
		return invalid("freeze_drawdown")
	}
	if !(p.LiquidateDrawdown >= 0 && p.LiquidateDrawdown <= 1) || p.LiquidateDrawdown > 0 && p.LiquidateDrawdown < p.FreezeDrawdown {
		return invalid("liquidate_drawdown")
	}
	return nil
}
