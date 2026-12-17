package formula

import (
	"math"
	"strings"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/variable"
)

type lookbackResult struct {
	bars  int
	known bool
}

func inferLookbackBars(node domainAST.Node, tdxDaily bool) (int, bool) {
	res := inferLookback(node, map[string]lookbackResult{}, tdxDaily)
	if !res.known {
		return 0, false
	}
	if res.bars < 1 {
		return 1, true
	}
	return res.bars, true
}

func inferLookback(node domainAST.Node, locals map[string]lookbackResult, tdxDaily bool) lookbackResult {
	switch n := node.(type) {
	case *domainAST.Program:
		out := knownLookback(0)
		for _, stmt := range n.Statements {
			res := inferLookback(stmt, locals, tdxDaily)
			out = combineLookbacks(out, res)
		}
		return out
	case *domainAST.Assignment:
		res := inferLookback(n.Value, locals, tdxDaily)
		locals[strings.ToLower(n.Name)] = res
		return res
	case *domainAST.BinaryExpression:
		return combineLookbacks(inferLookback(n.Left, locals, tdxDaily), inferLookback(n.Right, locals, tdxDaily))
	case *domainAST.UnaryExpression:
		return inferLookback(n.Operand, locals, tdxDaily)
	case *domainAST.FunctionCall:
		return inferFunctionLookback(n, locals, tdxDaily)
	case *domainAST.Identifier:
		if res, ok := locals[strings.ToLower(n.Name)]; ok {
			return res
		}
		if isMarketSeriesIdentifier(n.Name) {
			return knownLookback(1)
		}
		return knownLookback(0)
	case *domainAST.NumberLiteral, *domainAST.BoolLiteral, *domainAST.StringLiteral:
		return knownLookback(0)
	default:
		return unknownLookback()
	}
}

func inferFunctionLookback(call *domainAST.FunctionCall, locals map[string]lookbackResult, tdxDaily bool) lookbackResult {
	name := strings.ToUpper(call.Name)
	if function.IsReference(name) {
		return knownLookback(1)
	}
	if _, company := function.TDXCompany(name); tdxDaily && company {
		return unknownLookback()
	}
	if _, cross := function.TDXCross(name); tdxDaily && cross {
		return unknownLookback()
	}
	if _, stateful := function.TDXDailyStateType(name); stateful || (tdxDaily && name == "FILTER") {
		return unknownLookback()
	}
	args := make([]lookbackResult, len(call.Args))
	base := knownLookback(0)
	for i, arg := range call.Args {
		args[i] = inferLookback(arg, locals, tdxDaily)
		base = combineLookbacks(base, args[i])
	}
	if !base.known {
		return base
	}

	switch name {
	case "AMO", "DATE", "ZHBLOCK", "ZDBLOCK", "ZHBLOCKNUM", "ZDBLOCKNUM", "TOKENWORD":
		return knownLookback(1)
	case "REFDATE", "TFILT", "BARSLASTS", "BARSSINCEN", "BARSSINCE", "BARSLASTCOUNT", "HOD", "LOD", "HHVLLV", "MULAR", "SUMBARS", "SUMBARSX", "TOPRANGE", "LOWRANGE", "FINDHIGH", "FINDHIGHBARS", "FINDLOW", "FINDLOWBARS":
		return unknownLookback()
	case "REF", "REFV":
		if len(call.Args) < 2 {
			return base
		}
		offset, ok := numberLiteralInt(call.Args[1])
		if !ok {
			return unknownLookback()
		}
		return knownLookback(args[0].bars + maxInt(offset, 0))
	case "TR":
		return knownLookback(base.bars + 1)
	case "CROSS", "CROSSDOWN":
		return knownLookback(base.bars + 1)
	case "LONGCROSS":
		n, ok := lastNumberLiteral(call.Args)
		if !ok {
			return unknownLookback()
		}
		return knownLookback(base.bars + maxInt(n, 0) + 1)
	case "EVERY", "EXIST", "FILTER":
		n, ok := lastNumberLiteral(call.Args)
		if !ok {
			return unknownLookback()
		}
		return knownLookback(base.bars + maxInt(n, 1) - 1)
	case "ATR", "BARSLAST", "EMA", "SMA", "RSI", "MACD", "MACD_DIF", "MACD_DEA", "MACD_HIST":
		// Recursive state extends beyond the initialization period. Preserve
		// caller history, including through nested calls and assignments.
		return unknownLookback()
	case "TF", "LAST_TF", "ANY_TF", "EVERY_TF":
		if len(args) < 2 {
			return base
		}
		return args[1]
	case "KDJ", "KDJ_K", "KDJ_D", "KDJ_J":
		return sumPeriodLookback(args, call.Args, 1, len(call.Args))
	case "BOLL", "BOLL_MID", "BOLL_UP", "BOLL_DOWN":
		if len(call.Args) < 2 {
			return base
		}
		n, ok := numberLiteralInt(call.Args[1])
		if !ok {
			return unknownLookback()
		}
		return knownLookback(args[0].bars + maxInt(n, 1) - 1)
	default:
		if isRollingPeriodFunction(name) {
			n, ok := lastNumberLiteral(call.Args)
			if !ok {
				return unknownLookback()
			}
			if n == 0 && function.TDXZeroWindow(name) {
				return unknownLookback()
			}
			return knownLookback(base.bars + maxInt(n, 1) - 1)
		}
		return base
	}
}

func sumPeriodLookback(args []lookbackResult, rawArgs []domainAST.Node, start, end int) lookbackResult {
	if len(rawArgs) == 0 {
		return knownLookback(0)
	}
	base := args[0].bars
	periodSum := 0
	seen := 0
	if end > len(rawArgs) {
		end = len(rawArgs)
	}
	for i := start; i < end; i++ {
		n, ok := numberLiteralInt(rawArgs[i])
		if !ok {
			return unknownLookback()
		}
		periodSum += maxInt(n, 1)
		seen++
	}
	if seen == 0 {
		return knownLookback(base)
	}
	return knownLookback(base + periodSum - seen)
}

func isRollingPeriodFunction(name string) bool {
	switch name {
	case "MA", "EMA", "SMA", "WMA", "STD", "SUM", "AVG", "COUNT",
		"HHV", "LLV", "HHVBARS", "LLVBARS", "RSI", "ROC", "ATR",
		"CCI", "WR":
		return true
	default:
		return false
	}
}

func isMarketSeriesIdentifier(name string) bool {
	switch strings.ToUpper(name) {
	case "OPEN", "O", "HIGH", "H", "LOW", "L", "CLOSE", "C", "VOL", "VOLUME", "V", "AMOUNT":
		return true
	default:
		return variable.IsDailyField(name)
	}
}

func lastNumberLiteral(args []domainAST.Node) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	return numberLiteralInt(args[len(args)-1])
}

func numberLiteralInt(node domainAST.Node) (int, bool) {
	lit, ok := node.(*domainAST.NumberLiteral)
	if !ok || math.IsNaN(lit.Value) || math.IsInf(lit.Value, 0) {
		return 0, false
	}
	return int(lit.Value), true
}

func combineLookbacks(a, b lookbackResult) lookbackResult {
	if !a.known || !b.known {
		return unknownLookback()
	}
	if b.bars > a.bars {
		return b
	}
	return a
}

func knownLookback(bars int) lookbackResult {
	return lookbackResult{bars: bars, known: true}
}

func unknownLookback() lookbackResult {
	return lookbackResult{known: false}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// RequiredDailyBars reports a finite history requirement for a compiled daily
// expression. Recursive or dynamic windows must not be silently truncated.
func (r *CompileResult) RequiredDailyBars() (int, bool) {
	if r == nil || !r.Valid || r.Plan == nil {
		return 0, false
	}
	return inferLookbackBars(r.Plan.Root, true)
}
