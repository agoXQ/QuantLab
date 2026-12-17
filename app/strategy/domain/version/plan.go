package version

import (
	"context"
	"fmt"

	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/application/tradingrules"
	infraFunc "github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	infraLexer "github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	infraOptimizer "github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
	infraParser "github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	infraPlanner "github.com/agoXQ/QuantLab/app/formula/infrastructure/planner"
	infraValidator "github.com/agoXQ/QuantLab/app/formula/infrastructure/validator"
	infraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	stratErr "github.com/agoXQ/QuantLab/app/strategy/domain/errors"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

func newCompiler() appFormula.Service {
	funcReg := infraFunc.NewRegistry()
	varReg := infraVar.NewRegistry()

	return appFormula.NewService(
		infraLexer.NewLexer(),
		infraParser.NewParser(funcReg, varReg),
		infraValidator.NewValidator(funcReg, varReg),
		infraOptimizer.NewOptimizer(),
		infraPlanner.NewPlanner(),
		funcReg,
	)
}

func (v *StrategyVersion) validatePlan() error {
	if err := tradingrules.CheckRules(v.FormulaText, v.RankingRule, v.BuyRule, v.SellRule, v.RiskRule, v.PositionRule, v.RebalanceRule, v.TradingPlan); err != nil {
		return fmt.Errorf("%w: %v", stratErr.ErrInvalidVersion, err)
	}
	p := v.TradingPlan
	if p == nil {
		return nil
	}
	if err := p.Validate(v.BuyRule, v.SellRule, v.PositionRule, v.RebalanceRule); err != nil {
		return fmt.Errorf("%w: %v", stratErr.ErrInvalidVersion, err)
	}
	ctx, err := formulaprofile.With(context.Background(), v.FormulaProfile)
	if err != nil {
		return err
	}
	svc := appFormula.WithDailyFieldsCapabilities(newCompiler())
	check := func(path, expr string) error {
		if expr == "" {
			return nil
		}
		res, err := svc.Compile(ctx, expr)
		if err != nil {
			return fmt.Errorf("%w: %s %v", stratErr.ErrInvalidVersion, path, err)
		}
		if !res.Valid {
			return fmt.Errorf("%w: %s %s", stratErr.ErrInvalidVersion, path, res.ErrorMsg)
		}
		return nil
	}
	for _, field := range [][2]string{{"formula_text", v.FormulaText}, {"ranking_rule", v.RankingRule}, {"buy_rule", v.BuyRule}, {"sell_rule", v.SellRule}, {"position_rule", v.PositionRule}, {"rebalance_rule", v.RebalanceRule}, {"risk_rule", v.RiskRule}} {
		if err := check(field[0], field[1]); err != nil {
			return err
		}
	}
	for i, step := range p.BuySteps {
		if err := check(fmt.Sprintf("trading_plan.buy_steps[%d].expression", i), step.Expression); err != nil {
			return err
		}
	}
	for i, step := range p.TrimSteps {
		if err := check(fmt.Sprintf("trading_plan.trim_steps[%d].expression", i), step.Expression); err != nil {
			return err
		}
	}
	return nil
}
