package evaluator

import (
	"errors"
	"fmt"
	"math"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
)

var errTestSkip = errors.New("formula evaluation stopped by TESTSKIP")

func (e *evaluator) evalTDXControl(c *stockContext, call *ast.FunctionCall) (value, error) {
	want := 1
	if call.Name == function.IFC {
		want = 3
	}
	if len(call.Args) != want {
		return value{}, domainErrors.NewError(domainErrors.ErrInvalidArgCount, fmt.Sprintf("%s expects %d arguments", call.Name, want))
	}
	cond, err := e.evalNode(c, call.Args[0])
	if err != nil {
		return value{}, err
	}
	if cond.kind == valueKindString {
		return value{}, stringTypeError(call.Name)
	}
	last := cond.asNumber()
	valid := !math.IsNaN(last) && !math.IsInf(last, 0)
	if call.Name == function.TestSkip {
		if valid && last != 0 {
			return value{}, errTestSkip
		}
		// A continuing guard has no numeric output of its own.
		return value{}, nil
	}
	if !valid {
		return value{}, nil
	}
	if last != 0 {
		return e.evalNode(c, call.Args[1])
	}
	return e.evalNode(c, call.Args[2])
}
