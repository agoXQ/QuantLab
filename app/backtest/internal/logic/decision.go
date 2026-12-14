package logic

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
)

func readDecision(p *pb.DecisionPolicy) *backtestjob.DecisionPolicy {
	if p == nil {
		return nil
	}
	return &backtestjob.DecisionPolicy{
		Version:           p.Version,
		MaxPositions:      p.MaxPositions,
		BudgetRatio:       p.BudgetRatio,
		Steps:             p.Steps,
		AddRule:           p.AddRule,
		TrimRule:          p.TrimRule,
		TrimRatio:         p.TrimRatio,
		Rebalance:         p.Rebalance,
		FreezeDrawdown:    p.FreezeDrawdown,
		LiquidateDrawdown: p.LiquidateDrawdown,
	}
}

func writeDecision(p *backtestjob.DecisionPolicy) *pb.DecisionPolicy {
	if p == nil {
		return nil
	}
	return &pb.DecisionPolicy{
		Version:           p.Version,
		MaxPositions:      p.MaxPositions,
		BudgetRatio:       p.BudgetRatio,
		Steps:             p.Steps,
		AddRule:           p.AddRule,
		TrimRule:          p.TrimRule,
		TrimRatio:         p.TrimRatio,
		Rebalance:         p.Rebalance,
		FreezeDrawdown:    p.FreezeDrawdown,
		LiquidateDrawdown: p.LiquidateDrawdown,
	}
}
