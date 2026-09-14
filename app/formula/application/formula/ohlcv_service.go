package formula

import (
	"context"
	"fmt"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domerr "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/validator"
	fn "github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

// This is the public release surface, not the internal indicator library.
// Keep this guard OUTSIDE persistent caches so a previously valid plan cannot
// re-enable a withdrawn capability. Both standalone Formula and Backtest use it.
type ohlcvService struct{ Service }

func WithOHLCVCapabilities(inner Service) Service { return &ohlcvService{inner} }

func availableFunction(name string) bool {
	switch strings.ToUpper(name) {
	case "MACD_DIF", "MACD_DEA", "MACD_HIST", "BOLL_MID", "BOLL_UP", "BOLL_DOWN", "TR", "ATR", "EMA", "SMA", "MACD", "RSI", "MA", "WMA", "STD", "ROC", "BOLL", "CCI", "WR",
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

// Parse the original expression before optimization and cache lookup. Parser
// state is per request; user variables carry logical-expression provenance so
// assignments cannot bypass the restriction on historical Boolean expressions.
func checkOHLCV(ctx context.Context, expression string) error {
	tokens, err := lexer.NewLexer().Tokenize(ctx, expression)
	if err != nil {
		return err
	}
	node, err := parser.NewParser(fn.NewRegistry(), variable.NewRegistry()).Parse(ctx, tokens)
	if err != nil {
		return err
	}
	_, err = checkOHLCVNode(node, make(map[string]bool))
	return err
}

func checkOHLCVNode(node ast.Node, locals map[string]bool) (bool, error) {
	switch n := node.(type) {
	case *ast.Identifier:
		if unavailableVariable(n.Name) {
			return false, fmt.Errorf("变量 %s 已下架：当前仅提供开高低收、成交量和成交额", n.Name)
		}
		return locals[strings.ToUpper(n.Name)], nil
	case *ast.Assignment:
		if unavailableVariable(n.Name) {
			return false, fmt.Errorf("变量 %s 已下架，不能重新定义", n.Name)
		}
		logical, err := checkOHLCVNode(n.Value, locals)
		locals[strings.ToUpper(n.Name)] = logical
		return logical, err
	case *ast.Program:
		var logical bool
		for _, stmt := range n.Statements {
			var err error
			logical, err = checkOHLCVNode(stmt, locals)
			if err != nil {
				return false, err
			}
		}
		return logical, nil
	case *ast.BinaryExpression:
		left, err := checkOHLCVNode(n.Left, locals)
		if err != nil {
			return false, err
		}
		right, err := checkOHLCVNode(n.Right, locals)
		op := strings.ToUpper(n.Operator)
		return left || right || op == "AND" || op == "OR", err
	case *ast.UnaryExpression:
		logical, err := checkOHLCVNode(n.Operand, locals)
		return logical || strings.EqualFold(n.Operator, "NOT"), err
	case *ast.FunctionCall:
		if !availableFunction(n.Name) {
			return false, fmt.Errorf("函数 %s 已下架：数据支持或算法验证尚未完成", n.Name)
		}
		for _, arg := range n.Args {
			logical, err := checkOHLCVNode(arg, locals)
			if err != nil {
				return false, err
			}
			if logical {
				return false, fmt.Errorf("函数 %s 内暂不支持 AND/OR/NOT 组合条件，请将逻辑组合放在公式最外层", n.Name)
			}
		}
	}
	return false, nil
}

func (s *ohlcvService) Validate(ctx context.Context, expression string) (*validator.ValidationResult, error) {
	if err := checkOHLCV(ctx, expression); err != nil {
		return &validator.ValidationResult{Valid: false, Errors: []validator.ValidationError{{
			Code: domerr.ErrTypeError, CodeStr: "CAPABILITY_UNAVAILABLE", Message: err.Error(), Severity: validator.SeverityError,
		}}}, nil
	}
	return s.Service.Validate(ctx, expression)
}

func (s *ohlcvService) Compile(ctx context.Context, expression string) (*CompileResult, error) {
	if err := checkOHLCV(ctx, expression); err != nil {
		return &CompileResult{Valid: false, ErrorCode: domerr.ErrTypeError, ErrorMsg: err.Error()}, nil
	}
	return s.Service.Compile(ctx, expression)
}

func (s *ohlcvService) GetAST(ctx context.Context, expression string) (ast.Node, error) {
	if err := checkOHLCV(ctx, expression); err != nil {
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
		if availableFunction(def.Name) {
			out = append(out, def)
		}
	}
	return out, nil
}

func (s *ohlcvService) GetFunction(ctx context.Context, name string) (*function.FunctionDefinition, error) {
	if !availableFunction(name) {
		return nil, nil
	}
	return s.Service.GetFunction(ctx, name)
}
