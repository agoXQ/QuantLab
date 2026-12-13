package formula

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domerr "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/validator"
	domainVar "github.com/agoXQ/QuantLab/app/formula/domain/variable"
	fn "github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

// This is the public release surface, not the internal indicator library.
// Keep this guard OUTSIDE persistent caches so a previously valid plan cannot
// re-enable a withdrawn capability. Both standalone Formula and Backtest use it.
type ohlcvService struct {
	Service
	dailyFields bool
}

func WithOHLCVCapabilities(inner Service) Service { return &ohlcvService{Service: inner} }

func WithDailyFieldsCapabilities(inner Service) Service {
	return &ohlcvService{Service: inner, dailyFields: true}
}

func (s *ohlcvService) availableFunction(ctx context.Context, name string) bool {
	name = strings.ToUpper(name)
	if _, ok := function.TDXCompany(name); ok || function.IsTDXAccount(name) {
		return s.dailyFields && formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1
	}
	if _, ok := function.TDXCross(name); ok {
		return formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1 && (s.dailyFields || name == function.CalcStockIndex)
	}
	if _, ok := function.TDXBlock(name); ok {
		return s.dailyFields && formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1
	}
	if function.IsTDXSecurity(name) {
		return formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1 && (s.dailyFields || !function.NeedsSecurityNames(name))
	}
	_, stateFunction := function.TDXDailyStateType(name)
	_, stringFunction := function.TDXStringArity(name)
	if stateFunction || stringFunction || function.IsTDXControl(name) || name == "FILTER" || function.IsTDXDailyBasic(name) || function.IsTDXDailyHistory(name) {
		return formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1
	}
	switch name {
	case function.Finance:
		return s.dailyFields
	case function.DynaInfo, "MACD_DIF", "MACD_DEA", "MACD_HIST", "BOLL_MID", "BOLL_UP", "BOLL_DOWN", "TR", "ATR", "EMA", "SMA", "MACD", "RSI", "MA", "WMA", "STD", "ROC", "BOLL", "CCI", "WR",
		"ABS", "MAX", "MIN", "SUM", "AVG", "COUNT", "REF", "HHV", "LLV",
		"HHVBARS", "LLVBARS", "BARSLAST", "CROSS", "CROSSDOWN", "LONGCROSS", "EVERY", "EXIST":
		return true
	}
	return false
}

func unavailableVariable(name string) bool {
	switch strings.ToUpper(name) {
	case "PE", "PB", "PS", "ROE", "ROA", "EPS", "REVENUEGROWTH", "PROFITGROWTH", "MARKETCAP", "FLOATMARKETCAP":
		return true
	}
	return false
}

// Validate original capabilities before optimization and cache lookup.
func (s *ohlcvService) checkCapabilities(ctx context.Context, expression string) error {
	tokens, err := lexer.NewLexer().Tokenize(ctx, expression)
	if err != nil {
		return err
	}
	node, err := parser.NewParser(fn.NewRegistry(), variable.NewRegistry()).Parse(ctx, tokens)
	if err != nil {
		return err
	}
	return s.checkNode(ctx, node)
}

func (s *ohlcvService) checkNode(ctx context.Context, node ast.Node) error {
	switch n := node.(type) {
	case *ast.Identifier:
		if unavailableVariable(n.Name) {
			return fmt.Errorf("变量 %s 已下架：当前仅提供开高低收、成交量和成交额", n.Name)
		}
		if !s.dailyFields && domainVar.IsDailyField(n.Name) {
			return fmt.Errorf("变量 %s 需要配置 DaoShare 日线数据", n.Name)
		}
	case *ast.Assignment:
		if unavailableVariable(n.Name) {
			return fmt.Errorf("变量 %s 已下架，不能重新定义", n.Name)
		}
		return s.checkNode(ctx, n.Value)
	case *ast.Program:
		for _, stmt := range n.Statements {
			if err := s.checkNode(ctx, stmt); err != nil {
				return err
			}
		}
	case *ast.BinaryExpression:
		if err := s.checkNode(ctx, n.Left); err != nil {
			return err
		}
		return s.checkNode(ctx, n.Right)
	case *ast.UnaryExpression:
		return s.checkNode(ctx, n.Operand)
	case *ast.FunctionCall:
		if function.IsNumberedFunction(n.Name) {
			expanded, err := function.ExpandNumberedCall(n)
			if err != nil {
				return err
			}
			return s.checkNode(ctx, expanded)
		}
		if !s.availableFunction(ctx, n.Name) {
			return fmt.Errorf("函数 %s 已下架：数据支持或算法验证尚未完成", n.Name)
		}
		for _, arg := range n.Args {
			if err := s.checkNode(ctx, arg); err != nil {
				return err
			}
		}
	}
	return nil
}

func capabilityErrorCode(err error) (int, string) {
	var formulaError *domerr.FormulaError
	if errors.As(err, &formulaError) && formulaError.Code == domerr.ErrFutureFunction {
		return domerr.ErrFutureFunction, "FUTURE_FUNCTION"
	}
	return domerr.ErrTypeError, "CAPABILITY_UNAVAILABLE"
}

func (s *ohlcvService) Validate(ctx context.Context, expression string) (*validator.ValidationResult, error) {
	if err := s.checkCapabilities(ctx, expression); err != nil {
		code, codeStr := capabilityErrorCode(err)
		return &validator.ValidationResult{Valid: false, Errors: []validator.ValidationError{{
			Code: code, CodeStr: codeStr, Message: err.Error(), Severity: validator.SeverityError,
		}}}, nil
	}
	return s.Service.Validate(ctx, expression)
}

func (s *ohlcvService) Compile(ctx context.Context, expression string) (*CompileResult, error) {
	if err := s.checkCapabilities(ctx, expression); err != nil {
		code, _ := capabilityErrorCode(err)
		return &CompileResult{Valid: false, ErrorCode: code, ErrorMsg: err.Error()}, nil
	}
	return s.Service.Compile(ctx, expression)
}

func (s *ohlcvService) GetAST(ctx context.Context, expression string) (ast.Node, error) {
	if err := s.checkCapabilities(ctx, expression); err != nil {
		return nil, err
	}
	return s.Service.GetAST(ctx, expression)
}

func (s *ohlcvService) ListFunctions(ctx context.Context) ([]function.FunctionDefinition, error) {
	defs, err := s.Service.ListFunctions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]function.FunctionDefinition, 0, len(defs))
	for _, def := range defs {
		if s.availableFunction(ctx, def.Name) {
			out = append(out, s.describeFunction(ctx, def))
		}
	}
	return out, nil
}

func (s *ohlcvService) GetFunction(ctx context.Context, name string) (*function.FunctionDefinition, error) {
	if !s.availableFunction(ctx, name) {
		return nil, nil
	}
	def, err := s.Service.GetFunction(ctx, name)
	if err != nil || def == nil {
		return def, err
	}
	out := s.describeFunction(ctx, *def)
	return &out, nil
}

func (s *ohlcvService) describeFunction(ctx context.Context, def function.FunctionDefinition) function.FunctionDefinition {
	if formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1 && function.TDXZeroWindow(def.Name) {
		def.Args = append([]function.ArgDef(nil), def.Args...)
		def.Args[1].ArgType = "Numeric"
		def.Description += "。N=0 从首个有效样本计算，历史覆盖不足时返回未知。"
	}
	switch def.Name {
	case "EMA":
		if formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1 {
			def.Description = "指数均线，首个有效值初始化，权重为 2/(N+1)。历史起点不可核实时返回未知。"
			def.Args = append([]function.ArgDef(nil), def.Args...)
			def.Args[1].ArgType = "Numeric"
		}
	case "FILTER":
		def.Description = "首次条件成立后抑制后续 N 根信号。N=0 时抑制其后的所有信号。"
	case function.Finance:
		def.DataDependencies = []string{"stock_daily_metric"}
	case function.DynaInfo:
		def.DataDependencies = []string{"daily_price"}
		if s.dailyFields {
			def.DataDependencies = append(def.DataDependencies, "stock_price_limit")
		} else {
			def.Description = function.DynaInfoAmountDescription
		}
	case "LONGCROSS":
		if formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1 {
			def.Description = "A 连续 N 根低于 B，并在当前日上穿 B 时返回 1。A 和 B 支持序列或常量。"
			def.Args = append([]function.ArgDef(nil), def.Args...)
			def.Args[0].ArgType = "Numeric"
			def.Args[1].ArgType = "Numeric"
		}
	}
	return def
}
