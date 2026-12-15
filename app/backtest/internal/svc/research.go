package svc

import (
	"context"
	"database/sql"
	"errors"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	vo "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"strings"
	"time"
)

// Check the compiled tree, including local assignments, rather than guessing
// data dependencies from substrings in user expressions.
func dayBars(node ast.Node, locals map[string]bool, amount *bool) bool {
	switch n := node.(type) {
	case *ast.Program:
		for _, stmt := range n.Statements {
			if !dayBars(stmt, locals, amount) {
				return false
			}
		}
		return true
	case *ast.Assignment:
		if !dayBars(n.Value, locals, amount) {
			return false
		}
		locals[strings.ToUpper(n.Name)] = true
		return true
	case *ast.BinaryExpression:
		return dayBars(n.Left, locals, amount) && dayBars(n.Right, locals, amount)
	case *ast.UnaryExpression:
		return dayBars(n.Operand, locals, amount)
	case *ast.NumberLiteral, *ast.BoolLiteral:
		return true
	case *ast.Identifier:
		name := strings.ToUpper(n.Name)
		if locals[name] {
			return true
		}
		switch name {
		case "CLOSE", "OPEN", "HIGH", "LOW", "VOL", "VOLUME", "C", "O", "H", "L", "V":
			return true
		case "AMOUNT", "AMO":
			*amount = true
			return true
		}
	case *ast.FunctionCall:
		switch strings.ToUpper(n.Name) {
		case "MA", "REF", "HHV", "LLV", "CROSS", "IF", "MAX", "MIN", "ABS", "SUM", "COUNT", "STD", "EVERY", "EXIST", "ROUND":
			for _, arg := range n.Args {
				if !dayBars(arg, locals, amount) {
					return false
				}
			}
			return true
		}
	}
	return false
}
func Adjustment(raw string) string {
	a := vo.Adjustment(raw)
	if !a.IsValid() {
		a = vo.AdjustmentPre
	}
	return string(a)
}
func PrepareCoverage(ctx context.Context, j *job.BacktestJob, adjustment string) string {
	ctx, e := formulaprofile.With(ctx, j.FormulaProfile)
	if e != nil {
		return "PROFILE_RETIRED"
	}
	compiler, _ := buildFormulaStackWithDailyFields(true)
	c := &j.Config
	c.Adjustment = Adjustment(adjustment)
	rules := []string{j.Formula, c.BuyRule, c.SellRule, c.RiskRule, c.RebalanceRule, c.PositionRule, c.RankingRule}
	if p := c.TradingPlan; p != nil {
		for _, steps := range [][]*tradingplan.Step{p.BuySteps, p.TrimSteps} {
			for _, step := range steps {
				rules = append(rules, step.GetExpression())
			}
		}
	}
	for _, rule := range rules {
		if strings.TrimSpace(rule) == "" {
			continue
		}
		compiled, err := compiler.Compile(ctx, rule)
		if err != nil || compiled == nil || !compiled.Valid {
			return "FORMULA_INVALID"
		}
		n, ok := compiled.RequiredDailyBars()
		if !ok || n > 10000 || !dayBars(compiled.AST, map[string]bool{}, &c.RequiresAmount) {
			return "DEPENDENCY_UNVERIFIED"
		}
		c.LookbackBars = max(c.LookbackBars, n)
	}
	return ""
}
func Coverage(j *job.BacktestJob) *mp.CoverageRequest {
	q := &mp.CoverageRequest{Codes: j.Universe, Start: j.Range.Start.Format(time.DateOnly), End: j.Range.End.Format(time.DateOnly), Warmup: int32(j.Config.LookbackBars), DataVersion: j.DataVersion, Required: []string{"price", "volume"}}
	if j.DataVersion == "tushare-daily-raw-v1" && j.Config.Adjustment != string(vo.AdjustmentNone) {
		q.Required = append(q.Required, "adjustment")
	}
	if j.Config.RequiresAmount {
		q.Required = append(q.Required, "amount")
	}
	return q
}
func VerifyCoverage(db *sql.DB, adjustment string) func(context.Context, *job.BacktestJob) error {
	return func(ctx context.Context, j *job.BacktestJob) error {
		if db == nil || j.Config.Adjustment != Adjustment(adjustment) {
			return errors.New("research adjustment unavailable")
		}
		c, e := market.CheckResearchCoverage(ctx, db, Coverage(j))
		if e != nil || !c.Ready || c.Fingerprint != j.Config.CoverageDigest || c.WarmupStart != j.Config.WarmupStart {
			return errors.New("research input snapshot unavailable")
		}
		return nil
	}
}
