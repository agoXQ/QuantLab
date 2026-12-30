package research

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	fn "github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
)

var phaseTwoEnabled = phaseOneEnabled && os.Getenv("QL_FORMULA_PHASE_TWO") != "off"

func evidenceCall(name string) bool {
	switch name {
	case "FINANCE", "DYNAINFO", "DIVFACTOR", "ADVANCE_RATIO", "INDUSTRY_AVG", "INDUSTRY_RANK", "LEVEL1HYBLOCK", "LIMIT_UP_COUNT", "MOREHYBLOCK", "TOTALHQINFO", "CALCSTOCKINDEX":
		return true
	}
	return false
}

func (a *analysis) field(key string) {
	if !slices.Contains(a.report.Fields, key) {
		a.report.Fields = append(a.report.Fields, key)
	}
}

// Keep numbered calls distinct. An amount lookup never requires the limit table.
func (a *analysis) evidence(n *ast.FunctionCall, pos string, out *input) {
	name := strings.ToUpper(n.Name)
	key := name
	switch name {
	case "FINANCE", "DYNAINFO":
		expanded, err := fn.ExpandNumberedCall(n)
		if err != nil {
			a.reject(pos, name, "FORMULA_INVALID")
			return
		}
		if field, ok := expanded.(*ast.Identifier); ok {
			key = field.Name
		} else {
			*out = a.walk(expanded, pos)
			return
		}
	case "DIVFACTOR", "TOTALHQINFO":
		if len(n.Args) != 1 {
			a.reject(pos, name, "FORMULA_INVALID")
			return
		}
		arg, ok := n.Args[0].(*ast.NumberLiteral)
		if !ok {
			a.reject(pos, name, "FORMULA_INVALID")
			return
		}
		key = fmt.Sprintf("%s:%d", name, int(arg.Value))
	case "LEVEL1HYBLOCK", "MOREHYBLOCK":
		out.text = true
	case "CALCSTOCKINDEX":
		if len(n.Args) != 3 {
			a.reject(pos, name, "FORMULA_INVALID")
			return
		}
		code, ok := n.Args[0].(*ast.StringLiteral)
		if !ok {
			a.reject(pos, name, "STATIC_SECURITY_REQUIRED")
			return
		}
		key = name + ":" + strings.ToUpper(code.Value)
	}
	a.field("snapshot:" + key)
	a.reject(pos, name, "DEPENDENCY_UNVERIFIED")
}

func fullWindow(n *ast.FunctionCall) bool {
	if len(n.Args) < 2 || !(fn.TDXZeroWindow(n.Name) || n.Name == "MULAR" || n.Name == "LAST" || n.Name == "EXISTR") {
		return false
	}
	i := len(n.Args) - 1
	if n.Name == "LAST" || n.Name == "EXISTR" {
		i--
	}
	v := optimizer.ConstantNumber(n.Args[i])
	return v != nil && v.Value == 0
}
