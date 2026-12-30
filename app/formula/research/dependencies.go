// Package research assembles a read-only daily formula analyzer shared by
// strategy preview, MCP discovery and signed backtest preflight.
package research

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"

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

// Read once so a request cannot straddle two capability versions.
// The switch restricts new admissions only. Frozen jobs retain their inputs.
var phaseOneEnabled = os.Getenv("QL_FORMULA_PHASE_ONE") != "off"

// Version is shared by cursors, previews, forward analysis and signed jobs.
var Version = func() string {
	if !phaseOneEnabled {
		return "daily-dependencies-v3-baseline"
	}
	if phaseThreeEnabled {
		return "daily-dependencies-v8"
	}
	if phaseTwoEnabled {
		return "daily-dependencies-v6-phase-two"
	}
	return "daily-dependencies-v3"
}()

func baseline(name string) bool {
	switch name {
	case "FILTER", "RANK", "PERCENT_RANK", "UNIVERSE_AVG", "INDEX_CLOSE", "SECURITY",
		"MA", "REF", "HHV", "LLV", "CROSS", "SUM", "COUNT", "STD", "EVERY", "EXIST",
		"IF", "MAX", "MIN", "ABS", "ROUND":
		return true
	}
	return false
}

type Capability struct {
	Hint      string `json:"backtest_hint,omitempty"`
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
	case "IF", "ABS", "ACOS", "AMO", "ASIN", "ATAN", "BETWEEN", "CEILING", "CODE", "CODELIKE",
		"CON2STR", "COS", "DATE", "DTPRICE", "EXP", "FINDSTR", "FLOOR", "FRACPART", "IFC", "IFN", "INTPART",
		"ISVALID", "LN", "LOG", "MAX", "MAX6", "MIN", "MIN6", "POW", "RANGE", "REVERSE", "ROUND", "ROUND2",
		"SIN", "SQRT", "STR2CON", "STRCAT", "STRCAT6", "STRCMP", "STRLEN", "STRSPACE", "SUBSTR", "TAN",
		"TESTSKIP", "VAR2STR", "VARCAT", "VARCAT6", "ZTPRICE":
		c.Backtest = true
		c.Window = "arguments"
	default:
		if w := windows[name]; w != point {
			c.Backtest = true
			c.Window = "finite"
			c.Requires = "bounded_window"
			if w == dateReference {
				c.Window = "calendar"
				c.Requires = "fixed_date_and_range"
			}
		}
		if fn.IsFutureReference(name) {
			c.Future = true
			c.Screening = false
			c.Indicator = false
		}
		if c.Stateful && !c.Backtest {
			c.Window = "state_history"
		}
	}
	if phaseTwoEnabled && fn.ReplayHistory(name) {
		c.Backtest = true
		c.Stateful = true
		c.Window = "state_history"
		c.Requires = "verified_listing_history"
	}
	if phaseTwoEnabled && evidenceCall(name) || phaseThreeEnabled && extendedCall(name) {
		c.Backtest = true
		c.Window = "as_of_snapshot"
		c.Requires = "verified_daily_inputs"
	}
	if name == "FILTER" {
		c.Window = "run_start"
		c.Requires = "run_start_v1"
	}
	if hint := admissionHint(name); hint != "" {
		c.Hint = hint
		if !partial(name) {
			c.Backtest = false
			c.Hint += "。核验并发布后请重新预检"
		}
	}
	if !phaseOneEnabled && !baseline(name) {
		c.Backtest = false
		c.Requires = ""
		c.Window = "unverified"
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
	Deferred bool   `json:"-"` // Internal admission decision. Wire reason stays DEPENDENCY_UNVERIFIED.
	Detail   string `json:"detail,omitempty"`
	Rule     string `json:"rule"`
	Function string `json:"function,omitempty"`
	Position string `json:"position"`
	Reason   string `json:"reason"`
}
type DependencyWindow struct {
	Start  string `json:"start"`
	End    string `json:"end"`
	Reason string `json:"reason,omitempty"`
}
type Report struct {
	FilterBars int                `json:"filter_bars,omitempty"`
	RunFilter  bool               `json:"run_filter,omitempty"`
	Windows    []DependencyWindow `json:"dependency_windows,omitempty"`

	References []string `json:"references,omitempty"`
	Ready      bool     `json:"backtest_ready"`
	Version    string   `json:"capability_version"`
	Digest     string   `json:"dependency_digest"`
	Fields     []string `json:"required_fields"`
	Bars       int      `json:"required_daily_bars"`
	Issues     []Issue  `json:"backtest_issues"`
}

func (r Report) AddTo(out map[string]any) {
	if r.RunFilter {
		out["filter_mode"] = "run_start_v1"
	}
	out["backtest_ready"] = r.Ready
	if len(r.Windows) > 0 {
		out["dependency_windows"] = r.Windows
		found, gap := false, false
		for _, w := range r.Windows {
			if w.Reason == "UNCHECKED" {
				out["diagnostics_incomplete"] = true
				break
			}
			if w.Reason == "" && !found {
				out["first_usable"] = w.Start
				found = true
			}
			if w.Reason != "" && !gap {
				out["first_gap"] = w.Start
				gap = true
			}
		}
	}
	out["data_status"] = "pending"
	for _, issue := range r.Issues {
		if issue.Deferred {
			out["data_status"] = "restricted"
			break
		}
		if issue.Reason == "STATE_HISTORY_REQUIRED" && CapabilityFor(issue.Function).Backtest || issue.Reason == "DEPENDENCY_UNVERIFIED" && CapabilityFor(issue.Function).Requires == "verified_daily_inputs" {
			continue
		}
		if issue.Reason != "DATE_RANGE_REQUIRED" {
			out["data_status"] = "restricted"
			break
		}
	}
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
	return AnalyzeThrough(ctx, profile, rules, time.Time{})
}

// AnalyzeThrough binds calendar references to the final decision date.
// A zero end is a syntax-only preview and cannot certify date coverage.
func AnalyzeThrough(ctx context.Context, profile string, rules []Rule, end time.Time) Report {
	return analyzeVersion(ctx, profile, rules, end, Version)
}

// AnalyzeV7Through reproduces the retired evidence plan for offline comparisons.
func AnalyzeV7Through(ctx context.Context, profile string, rules []Rule, end time.Time) Report {
	return analyzeVersion(ctx, profile, rules, end, "daily-dependencies-v7")
}

// AnalyzeLegacyThrough is for revalidating previously signed, non-frozen
// research jobs only. It does not grant admission to new requests.
func AnalyzeLegacyThrough(ctx context.Context, profile string, rules []Rule, end time.Time) Report {
	version := Version
	if version == "daily-dependencies-v8" {
		version = "daily-dependencies-v6"
	}
	return analyzeVersion(ctx, profile, rules, end, version)
}

func analyzeVersion(ctx context.Context, profile string, rules []Rule, end time.Time, version string) Report {
	r := Report{Version: version, Fields: []string{}, Issues: []Issue{}}
	ctx, err := formulaprofile.With(ctx, profile)
	if err != nil {
		r.Issues = append(r.Issues, Issue{Rule: "profile", Reason: "PROFILE_RETIRED"})
		return r
	}
	funcs, vars := function.NewRegistry(), variable.NewRegistry()
	compiler := f.WithDailyFieldsCapabilities(f.NewService(lexer.NewLexer(), parser.NewParser(funcs, vars), validator.NewValidator(funcs, vars), optimizer.NewOptimizer(), planner.NewPlanner(), funcs))
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	enc.Encode([]string{version, profile})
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
		original := result.SourceAST
		if original == nil {
			original = result.AST
		}
		enc.Encode(rule.Path)
		if err := enc.Encode(original); err != nil {
			r.Issues = append(r.Issues, Issue{Rule: rule.Path, Reason: "FORMULA_INVALID"})
			continue
		}
		if err := enc.Encode(result.AST); err != nil {
			r.Issues = append(r.Issues, Issue{Rule: rule.Path, Reason: "FORMULA_INVALID"})
			continue
		}
		a := analysis{report: &r, path: rule.Path, end: end, locals: map[string]input{}, trading: func(name string) bool {
			def, ok := vars.GetVariable(name)
			return ok && def.Category == "TradingContext"
		}}

		requirement := a.walk(original, "root")
		if result.Valid && requirement.text {
			a.reject("root", "", "TEXT_OUTPUT")
		}
		if !result.Valid {
			a.reject("root", "", "FORMULA_INVALID")
		}

		r.Bars = max(r.Bars, requirement.bars)
		r.FilterBars = max(r.FilterBars, requirement.filterBars)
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
	locals  map[string]input
	end     time.Time
}

func (a *analysis) reject(pos, name, reason string) {
	a.report.Issues = append(a.report.Issues, Issue{Rule: a.path, Function: name, Position: pos, Reason: reason})
}

// Carry requirements through assignments without expanding shared subtrees.
// Section inputs cannot themselves depend on rank or portfolio context.
type input struct {
	filterBars    int
	bars          int
	text          bool
	sectionUnsafe bool
}

func (in *input) merge(other input) {
	in.bars = max(in.bars, other.bars)
	in.filterBars = max(in.filterBars, other.filterBars)
	in.sectionUnsafe = in.sectionUnsafe || other.sectionUnsafe
}
func (a *analysis) walk(node ast.Node, pos string) (out input) {
	out.bars = 1
	switch n := node.(type) {
	case *ast.Program:
		for i, s := range n.Statements {
			v := a.walk(s, fmt.Sprintf("%s[%d]", pos, i))
			out.merge(v)
			out.text = v.text
		}
	case *ast.Assignment:
		out = a.walk(n.Value, pos+".value")
		a.locals[strings.ToUpper(n.Name)] = out
	case *ast.BinaryExpression:
		out.merge(a.walk(n.Left, pos+".left"))
		out.merge(a.walk(n.Right, pos+".right"))
	case *ast.UnaryExpression:
		out.merge(a.walk(n.Operand, pos+".operand"))
	case *ast.NumberLiteral, *ast.BoolLiteral:
	case *ast.StringLiteral:
		out.text = true
	case *ast.Identifier:
		name := strings.ToUpper(n.Name)
		if name == "TRUE" || name == "FALSE" {
			return
		}
		if a.trading(name) {
			out.sectionUnsafe = true
			if a.path != "sell" && a.path != "position" && a.path != "risk" && !strings.HasPrefix(a.path, "trading_plan.trim_steps[") {
				a.reject(pos, name, "CONTEXT_NOT_ALLOWED")
			}
			return
		}
		if v, ok := a.locals[name]; ok {
			return v
		}
		field := map[string]string{"CLOSE": "close", "C": "close", "OPEN": "open", "O": "open", "LOW": "low", "L": "low", "HIGH": "high", "H": "high", "VOL": "volume", "V": "volume", "VOLUME": "volume", "AMOUNT": "amount", "AMO": "amount"}[name]
		if field == "" {
			a.reject(pos, name, "DEPENDENCY_UNVERIFIED")
		} else if !slices.Contains(a.report.Fields, field) {
			a.report.Fields = append(a.report.Fields, field)
		}
	case *ast.FunctionCall:
		name := strings.ToUpper(n.Name)
		blocked := false
		if a.report.Version != "daily-dependencies-v6" && a.report.Version != "daily-dependencies-v7" {
			if hint := deferred(name, n.Args); hint != "" {
				blocked = true
				a.report.Issues = append(a.report.Issues, Issue{Rule: a.path, Function: name, Position: pos, Reason: "DEPENDENCY_UNVERIFIED", Deferred: true, Detail: hint})
			}
		}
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
		if name == "AMO" && !slices.Contains(a.report.Fields, "amount") {
			a.report.Fields = append(a.report.Fields, "amount")
		}
		before := len(a.report.Issues)
		c := CapabilityFor(name)
		switch {
		case name == "FILTER" && a.report.Version != Version:
			a.reject(pos, name, "STATE_HISTORY_REQUIRED")
		case name == "FILTER":
			out.filterBars = 1
			a.report.RunFilter = true
			if len(n.Args) != 2 {
				a.reject(pos, name, "FORMULA_INVALID")
			} else if v := optimizer.ConstantNumber(n.Args[1]); v == nil || v.Value < 0 || v.Value >= float64(math.MaxInt) || math.Trunc(v.Value) != v.Value {
				a.reject(pos, name, "FORMULA_INVALID")
			}
		case c.Future:
			a.reject(pos, name, "FUTURE_REFERENCE")
		case phaseThreeEnabled && extendedCall(name):
			a.field("snapshot:extended:" + name)
			a.reject(pos, name, "DEPENDENCY_UNVERIFIED")
			switch name {
			case "GETNAMEOFCODE", "STKNAME", "MAINBUSINESS", "TOKENWORD", "ZDBLOCK", "ZHBLOCK", "DYBLOCK", "HYBLOCK", "HYZSCODE", "GNBLOCK", "FGBLOCK", "ZSBLOCK", "GNBKZSCODE", "FGBKZSCODE":
				out.text = true
			}
		case phaseTwoEnabled && evidenceCall(name):
			a.evidence(n, pos, &out)
		case c.Stateful && c.Window == "state_history" || phaseTwoEnabled && fullWindow(n):
			a.reject(pos, name, "STATE_HISTORY_REQUIRED")
		case !c.Backtest:
			a.reject(pos, name, "DEPENDENCY_UNVERIFIED")
		}
		if blocked && len(a.report.Issues) == before+1 && a.report.Issues[before].Reason == "DEPENDENCY_UNVERIFIED" {
			a.report.Issues = a.report.Issues[:before]
		}
		for i, arg := range n.Args {
			v := a.walk(arg, fmt.Sprintf("%s.args[%d]", pos, i))
			out.merge(v)
			if v.text && ((i == 0 && (name == "REF" || name == "REFV")) || (i > 0 && name == "IFC")) {
				out.text = true
			}
		}
		switch name {
		case "STRCAT", "STRCAT6", "STRSPACE", "SUBSTR", "VARCAT", "VARCAT6", "VAR2STR", "CON2STR", "CODE":
			out.text = true
		}
		if fn.IsSection(name) {
			if out.sectionUnsafe {
				a.reject(pos, name, "CONTEXT_NOT_ALLOWED")
			}
			out.sectionUnsafe = true
		}
		if len(a.report.Issues) == before || windows[name] != point && !fullWindow(n) {
			extra, reason := windows[name].extra(n.Args, a.end)
			if reason != "" {
				a.reject(pos, name, reason)
			} else if out.bars+extra > maxBars {
				a.reject(pos, name, "DEPENDENCY_UNVERIFIED")
			} else {
				out.bars += extra
				if out.filterBars > 0 {
					out.filterBars += extra
				}
			}
		}
	default:
		a.reject(pos, "", "DEPENDENCY_UNVERIFIED")
	}
	return out
}
func negative(node ast.Node) bool {
	if v := optimizer.ConstantNumber(node); v != nil {
		return v.Value < 0
	}
	switch v := node.(type) {
	case *ast.UnaryExpression:
		return v.Operator == "-"
	}
	return false
}
