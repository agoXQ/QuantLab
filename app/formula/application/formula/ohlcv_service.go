package formula

import (
	"context"
	"fmt"
	"strings"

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

func (s *ohlcvService) availableFunction(name string) bool {
	switch strings.ToUpper(name) {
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
	return s.checkNode(node)
}

func (s *ohlcvService) checkNode(node ast.Node) error {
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
		return s.checkNode(n.Value)
	case *ast.Program:
		for _, stmt := range n.Statements {
			if err := s.checkNode(stmt); err != nil {
				return err
			}
		}
	case *ast.BinaryExpression:
		if err := s.checkNode(n.Left); err != nil {
			return err
		}
		return s.checkNode(n.Right)
	case *ast.UnaryExpression:
		return s.checkNode(n.Operand)
	case *ast.FunctionCall:
		if function.IsNumberedFunction(n.Name) {
			expanded, err := function.ExpandNumberedCall(n)
			if err != nil {
				return err
			}
			return s.checkNode(expanded)
		}
		if !s.availableFunction(n.Name) {
			return fmt.Errorf("函数 %s 已下架：数据支持或算法验证尚未完成", n.Name)
		}
		for _, arg := range n.Args {
			if err := s.checkNode(arg); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *ohlcvService) Validate(ctx context.Context, expression string) (*validator.ValidationResult, error) {
	if err := s.checkCapabilities(ctx, expression); err != nil {
		return &validator.ValidationResult{Valid: false, Errors: []validator.ValidationError{{
			Code: domerr.ErrTypeError, CodeStr: "CAPABILITY_UNAVAILABLE", Message: err.Error(), Severity: validator.SeverityError,
		}}}, nil
	}
	return s.Service.Validate(ctx, expression)
}

func (s *ohlcvService) Compile(ctx context.Context, expression string) (*CompileResult, error) {
	if err := s.checkCapabilities(ctx, expression); err != nil {
		return &CompileResult{Valid: false, ErrorCode: domerr.ErrTypeError, ErrorMsg: err.Error()}, nil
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
		if s.availableFunction(def.Name) {
			out = append(out, s.describeFunction(def))
		}
	}
	return out, nil
}

func (s *ohlcvService) GetFunction(ctx context.Context, name string) (*function.FunctionDefinition, error) {
	if !s.availableFunction(name) {
		return nil, nil
	}
	def, err := s.Service.GetFunction(ctx, name)
	if err != nil || def == nil {
		return def, err
	}
	out := s.describeFunction(*def)
	return &out, nil
}

func (s *ohlcvService) describeFunction(def function.FunctionDefinition) function.FunctionDefinition {
	if !s.dailyFields && def.Name == function.DynaInfo {
		def.Description = function.DynaInfoAmountDescription
	}
	return def
}
