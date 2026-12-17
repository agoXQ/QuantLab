// Package research assembles a read-only daily formula analyzer shared by
// strategy preview, MCP discovery and signed backtest preflight.
package research

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domerr "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	fn "github.com/agoXQ/QuantLab/app/formula/domain/function"
	tokens "github.com/agoXQ/QuantLab/app/formula/domain/lexer"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/planner"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/validator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

const Version = "daily-dependencies-v2"

type Capability struct {
	Screening bool   `json:"supports_screening"`
	Indicator bool   `json:"supports_indicator"`
	Realtime  bool   `json:"supports_realtime"`
	Backtest  bool   `json:"supports_backtest"`
	Requires  string `json:"backtest_requires,omitempty"`
	Stateful  bool   `json:"stateful"`
	Window    string `json:"lookback_mode"`
	Future    bool   `json:"future_function"`
}

// CapabilityFor describes a function already present in the public daily catalog.
func CapabilityFor(name string) Capability {
	name = strings.ToUpper(name)
	c := Capability{Screening: true, Indicator: true, Window: "unverified", Stateful: fn.TDXStateRequiresHistory(name)}
	switch name {
	case "FILTER":
		c.Backtest = true
		c.Window = "state_history"
		c.Requires = "verified_listing_history"
	case "RANK", "PERCENT_RANK", "UNIVERSE_AVG":
		c.Backtest = true
		c.Window = "as_of_universe"
	case "INDEX_CLOSE", "SECURITY":
		c.Backtest = true
		c.Window = "common_sessions"
	case "MA", "REF", "HHV", "LLV", "CROSS", "SUM", "COUNT", "STD", "EVERY", "EXIST":
		c.Backtest = true
		c.Window = "finite"
	case "IF", "MAX", "MIN", "ABS", "ROUND":
		c.Backtest = true
		c.Window = "arguments"
	default:
		if fn.IsFutureReference(name) {
			c.Future = true
			c.Screening = false
			c.Indicator = false
		}
		if c.Stateful {
			c.Window = "state_history"
		}
	}
	return c
}

type Rule struct{ Path, Text string }

func Rules(selection, buy, sell, risk, rebalance, position, ranking string, p *tradingplan.Plan) []Rule {
	rules := []Rule{{"selection", selection}, {"buy", buy}, {"sell", sell}, {"risk", risk}, {"rebalance", rebalance}, {"position", position}, {"ranking", ranking}}
	for _, group := range []struct {
		name  string
		steps []*tradingplan.Step
	}{{"buy_steps", p.GetBuySteps()}, {"trim_steps", p.GetTrimSteps()}} {
		for i, s := range group.steps {
			rules = append(rules, Rule{fmt.Sprintf("trading_plan.%s[%d].expression", group.name, i), s.GetExpression()})
		}
	}
	return rules
}

type Issue struct {
	Rule     string `json:"rule"`
	Function string `json:"function,omitempty"`
	Position string `json:"position"`
	Reason   string `json:"reason"`
}
type Report struct {
	References []string `json:"references,omitempty"`
	Ready      bool     `json:"backtest_ready"`
	Version    string   `json:"capability_version"`
	Digest     string   `json:"dependency_digest"`
	Fields     []string `json:"required_fields"`
	Bars       int      `json:"required_daily_bars"`
	Issues     []Issue  `json:"backtest_issues"`
}

func (r Report) AddTo(out map[string]any) {
	out["backtest_ready"] = r.Ready
	out["capability_version"] = r.Version
	out["dependency_digest"] = r.Digest
	out["backtest_issues"] = r.Issues
	out["required_daily_bars"] = r.Bars
	out["required_fields"] = r.Fields
	if len(r.References) > 0 {
		out["references"] = r.References
	}
}

func Analyze(ctx context.Context, profile string, rules []Rule) Report {
	r := Report{Version: Version, Fields: []string{}, Issues: []Issue{}}
	ctx, err := formulaprofile.With(ctx, profile)
	if err != nil {
		r.Issues = append(r.Issues, Issue{Rule: "profile", Reason: "PROFILE_RETIRED"})
		return r
	}
	funcs, vars := function.NewRegistry(), variable.NewRegistry()
	compiler := f.WithDailyFieldsCapabilities(f.NewService(lexer.NewLexer(), parser.NewParser(funcs, vars), validator.NewValidator(funcs, vars), optimizer.NewOptimizer(), planner.NewPlanner(), funcs))
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	enc.Encode([]string{Version, profile})
	for _, rule := range rules {
		if strings.TrimSpace(rule.Text) == "" {
			continue
		}
		result, err := compiler.Compile(ctx, rule.Text)
		if err != nil || result == nil || result.AST == nil {
			issue := Issue{Rule: rule.Path, Position: "root", Reason: "FORMULA_INVALID"}
			if result != nil && result.ErrorCode == domerr.ErrFutureFunction {
				issue.Reason = "FUTURE_REFERENCE"
				// Forbidden calls fail before an AST is available. Locate only real call tokens.
				ts, _ := lexer.NewLexer().Tokenize(ctx, rule.Text)
				for i, t := range ts {
					if t.Type == tokens.TOKEN_IDENTIFIER && i+1 < len(ts) && ts[i+1].Type == tokens.TOKEN_LPAREN && fn.IsFutureReference(strings.ToUpper(t.Literal)) {
						issue.Function = strings.ToUpper(t.Literal)
						issue.Position = fmt.Sprintf("line %d column %d", t.Line, t.Column)
						break
					}
				}
			}
			r.Issues = append(r.Issues, issue)
			enc.Encode(rule)
			continue
		}
		enc.Encode(rule.Path)
		if err := enc.Encode(result.AST); err != nil {
			r.Issues = append(r.Issues, Issue{Rule: rule.Path, Reason: "FORMULA_INVALID"})
			continue
		}
		a := analysis{report: &r, path: rule.Path, locals: map[string]bool{}, trading: func(name string) bool {
			def, ok := vars.GetVariable(name)
			return ok && def.Category == "TradingContext"
		}}
		before := len(r.Issues)
		a.walk(result.AST, "root")
		if !result.Valid {
			a.reject("root", "", "FORMULA_INVALID")
		}
		if len(r.Issues) > before {
			continue
		}
		n, ok := result.RequiredDailyBars()
		switch {

		case !ok || n > 10000:
			a.reject("root", "", "DEPENDENCY_UNVERIFIED")
		default:
			r.Bars = max(r.Bars, n)
		}
	}
	slices.Sort(r.Fields)
	slices.Sort(r.References)
	r.Ready = len(r.Issues) == 0
	enc.Encode(r)
	r.Digest = fmt.Sprintf("sha256:%x", hash.Sum(nil))
	return r
}

type analysis struct {
	trading func(string) bool
	report  *Report
	path    string
	locals  map[string]bool
}

func (a *analysis) reject(pos, name, reason string) {
	a.report.Issues = append(a.report.Issues, Issue{a.path, name, pos, reason})
}
func (a *analysis) walk(node ast.Node, pos string) {
	switch n := node.(type) {
	case *ast.Program:
		for i, s := range n.Statements {
			a.walk(s, fmt.Sprintf("%s[%d]", pos, i))
		}
	case *ast.Assignment:
		a.walk(n.Value, pos+".value")
		a.locals[strings.ToUpper(n.Name)] = true
	case *ast.BinaryExpression:
		a.walk(n.Left, pos+".left")
		a.walk(n.Right, pos+".right")
	case *ast.UnaryExpression:
		a.walk(n.Operand, pos+".operand")
	case *ast.NumberLiteral, *ast.BoolLiteral:
	case *ast.Identifier:
		name := strings.ToUpper(n.Name)
		if a.trading(name) {
			if a.path != "sell" && a.path != "position" && a.path != "risk" && !strings.HasPrefix(a.path, "trading_plan.trim_steps[") {
				a.reject(pos, name, "CONTEXT_NOT_ALLOWED")
			}
			return
		}
		if a.locals[name] {
			return
		}
		field := map[string]string{"CLOSE": "close", "C": "close", "OPEN": "open", "O": "open", "LOW": "low", "L": "low", "HIGH": "high", "H": "high", "VOL": "volume", "V": "volume", "VOLUME": "volume", "AMOUNT": "amount", "AMO": "amount"}[name]
		if field == "" {
			a.reject(pos, name, "DEPENDENCY_UNVERIFIED")
		} else if !slices.Contains(a.report.Fields, field) {
			a.report.Fields = append(a.report.Fields, field)
		}
	case *ast.FunctionCall:
		name := strings.ToUpper(n.Name)
		if fn.IsReference(name) {
			key, err := fn.ReferenceKey(n)
			if err != nil {
				a.reject(pos, name, "AMBIGUOUS_SECURITY")
				return
			}
			if !slices.Contains(a.report.References, key) {
				a.report.References = append(a.report.References, key)
			}
			return
		}
		c := CapabilityFor(name)
		switch {
		case c.Future || (name == "REF" || name == "REFV") && len(n.Args) > 1 && negative(n.Args[1]):
			a.reject(pos, name, "FUTURE_REFERENCE")
		case c.Stateful:
			a.reject(pos, name, "STATE_HISTORY_REQUIRED")
		case !c.Backtest:
			a.reject(pos, name, "DEPENDENCY_UNVERIFIED")
		}
		for i, arg := range n.Args {
			a.walk(arg, fmt.Sprintf("%s.args[%d]", pos, i))
		}
	default:
		a.reject(pos, "", "DEPENDENCY_UNVERIFIED")
	}
}
func negative(node ast.Node) bool {
	switch v := node.(type) {
	case *ast.NumberLiteral:
		return v.Value < 0
	case *ast.UnaryExpression:
		return v.Operator == "-"
	}
	return false
}
