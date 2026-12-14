package backtestjob

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"math"
	"reflect"
	"slices"
	"strings"
)

// DecisionPolicy is an opt-in, versioned snapshot. Nil preserves historical execution.
type DecisionPolicy struct {
	Version           int32     `json:"version"`
	MaxPositions      int32     `json:"max_positions"`
	BudgetRatio       float64   `json:"budget_ratio"`
	Steps             []float64 `json:"steps"`
	AddRule           string    `json:"add_rule"`
	TrimRule          string    `json:"trim_rule"`
	TrimRatio         float64   `json:"trim_ratio"`
	Rebalance         string    `json:"rebalance"`
	FreezeDrawdown    float64   `json:"freeze_drawdown"`
	LiquidateDrawdown float64   `json:"liquidate_drawdown"`
}

func (c *Config) normalizePolicy() {
	if plan := c.TradingPlan.Clone(); plan != nil {
		c.TradingPlan = plan
		p := &DecisionPolicy{Version: 2, MaxPositions: plan.MaxPositions, BudgetRatio: plan.BudgetRatio, Rebalance: plan.Rebalance, FreezeDrawdown: plan.FreezeDrawdown, LiquidateDrawdown: plan.LiquidateDrawdown}
		for _, s := range plan.BuySteps {
			p.Steps = append(p.Steps, s.GetRatio())
		}
		if plan.Period != "" {
			c.RebalanceFrequency = valueobject.RebalanceFrequency(plan.Period)
		}
		c.DecisionPolicy = p
	}
	if c.DecisionPolicy == nil {
		return
	}
	p := *c.DecisionPolicy
	if p.MaxPositions == 0 {
		p.MaxPositions = int32(c.MaxPositionCount)
		if p.MaxPositions == 0 {
			p.MaxPositions = int32(DefaultConfig().MaxPositionCount)
		}
	}
	c.MaxPositionCount = int(p.MaxPositions)
	if p.BudgetRatio == 0 {
		p.BudgetRatio = 1 / float64(p.MaxPositions)
	}
	p.Steps = slices.Clone(p.Steps)
	if len(p.Steps) == 0 {
		p.Steps = []float64{1}
	}
	p.TrimRule = strings.TrimSpace(p.TrimRule)
	p.AddRule = strings.TrimSpace(p.AddRule)
	c.DecisionPolicy = &p
}

func (p *DecisionPolicy) Valid() bool { return p == nil || p.Version == 1 && p.validFields() }
func (p *DecisionPolicy) validFields() bool {
	if p == nil {
		return true
	}
	if (p.Version != 1 && p.Version != 2) || p.MaxPositions <= 0 || !(p.BudgetRatio > 0 && p.BudgetRatio <= 1) {
		return false
	}
	if p.Rebalance != "" && p.Rebalance != "weight" && p.Rebalance != "rotate" {
		return false
	}
	for _, v := range []float64{p.TrimRatio, p.FreezeDrawdown, p.LiquidateDrawdown} {
		if !(v >= 0 && v <= 1) {
			return false
		}
	}
	if p.LiquidateDrawdown > 0 && p.FreezeDrawdown > p.LiquidateDrawdown {
		return false
	}
	if (p.TrimRule != "") != (p.TrimRatio > 0) || p.Version == 1 && (len(p.Steps) > 1) != (p.AddRule != "") {
		return false
	}
	sum := 0.0
	for _, v := range p.Steps {
		if !(v > 0 && v <= 1) {
			return false
		}
		sum += v
	}
	return math.Abs(sum-1) < 1e-9
}

func (c Config) ValidPolicy() bool {
	if c.TradingPlan == nil {
		return c.DecisionPolicy == nil || c.DecisionPolicy.Version == 1 && c.DecisionPolicy.Valid()
	}
	if c.DecisionPolicy == nil || c.DecisionPolicy.Version != 2 || !c.DecisionPolicy.validFields() || c.TradingPlan.Validate(c.BuyRule, c.SellRule, c.PositionRule, c.RebalanceRule) != nil {
		return false
	}
	// A partial or inconsistent replay snapshot must never run as another policy.
	expected := c
	expected.normalizePolicy()
	return reflect.DeepEqual(c.DecisionPolicy, expected.DecisionPolicy) && expected.MaxPositionCount == c.MaxPositionCount && expected.RebalanceFrequency == c.RebalanceFrequency
}
