package validator

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
	domainValidator "github.com/agoXQ/QuantLab/app/formula/domain/validator"
	domainVar "github.com/agoXQ/QuantLab/app/formula/domain/variable"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

type validator struct {
	funcRegistry domainFunc.Registry
	varRegistry  domainVar.Registry
	tdxDaily     bool
	userVars     map[string]string // user-defined variable names (from assignments)
}

// NewValidator creates a new validator instance.
func NewValidator(funcRegistry domainFunc.Registry, varRegistry domainVar.Registry) domainValidator.Validator {
	return &validator{
		funcRegistry: funcRegistry,
		varRegistry:  varRegistry,
	}
}

func (validatorTemplate *validator) Validate(ctx context.Context, node domainAST.Node) (*domainValidator.ValidationResult, error) {
	v := &validator{
		funcRegistry: validatorTemplate.funcRegistry,
		varRegistry:  validatorTemplate.varRegistry,
		userVars:     make(map[string]string),
		tdxDaily:     formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1,
	}

	errs := v.validateNode(node, "")
	if len(errs) > 0 {
		return &domainValidator.ValidationResult{
			Valid:  false,
			Errors: errs,
		}, nil
	}
	return &domainValidator.ValidationResult{Valid: true}, nil
}

func (v *validator) validateNode(node domainAST.Node, contextType string) []domainValidator.ValidationError {
	switch n := node.(type) {
	case *domainAST.BinaryExpression:
		return v.validateBinaryExpr(n)
	case *domainAST.UnaryExpression:
		return v.validateUnaryExpr(n)
	case *domainAST.FunctionCall:
		return v.validateFunctionCall(n)
	case *domainAST.Identifier:
		return v.validateIdentifier(n)
	case *domainAST.NumberLiteral:
		return nil
	case *domainAST.StringLiteral:
		return nil
	case *domainAST.BoolLiteral:
		return nil
	case *domainAST.Assignment:
		return v.validateAssignment(n)
	case *domainAST.Program:
		return v.validateProgram(n)
	default:
		return []domainValidator.ValidationError{{
			Code:     0,
			CodeStr:  "UNKNOWN_NODE",
			Message:  fmt.Sprintf("unknown AST node type: %T", node),
			Severity: domainValidator.SeverityError,
		}}
	}
}

func (v *validator) validateAssignment(assign *domainAST.Assignment) []domainValidator.ValidationError {
	var errs []domainValidator.ValidationError

	// Validate the value expression
	errs = append(errs, v.validateNode(assign.Value, "")...)

	// Register the assigned name as a user-defined variable
	resultType := ""
	if v.tdxDaily {
		if typ := v.inferType(assign.Value); isStringType(typ) {
			resultType = typ
		}
	}
	v.userVars[strings.ToLower(assign.Name)] = resultType

	return errs
}

func (v *validator) validateProgram(prog *domainAST.Program) []domainValidator.ValidationError {
	var errs []domainValidator.ValidationError

	for _, stmt := range prog.Statements {
		errs = append(errs, v.validateNode(stmt, "")...)
	}

	return errs
}

func (v *validator) validateBinaryExpr(expr *domainAST.BinaryExpression) []domainValidator.ValidationError {
	var errs []domainValidator.ValidationError

	errs = append(errs, v.validateNode(expr.Left, "")...)
	errs = append(errs, v.validateNode(expr.Right, "")...)

	switch strings.ToUpper(expr.Operator) {
	case "AND", "OR":
		leftType := v.inferType(expr.Left)
		rightType := v.inferType(expr.Right)
		if leftType != "" && leftType != "Boolean" && leftType != "Signal" && leftType != "Series" {
			errs = append(errs, domainValidator.ValidationError{
				Code:     domainErrors.ErrTypeError,
				CodeStr:  "TYPE_ERROR",
				Message:  fmt.Sprintf("AND/OR requires boolean operands, got %s", leftType),
				Severity: domainValidator.SeverityError,
			})
		}
		if rightType != "" && rightType != "Boolean" && rightType != "Signal" && rightType != "Series" {
			errs = append(errs, domainValidator.ValidationError{
				Code:     domainErrors.ErrTypeError,
				CodeStr:  "TYPE_ERROR",
				Message:  fmt.Sprintf("AND/OR requires boolean operands, got %s", rightType),
				Severity: domainValidator.SeverityError,
			})
		}
	case ">", "<", ">=", "<=", "=", "==", "!=":
		leftType := v.inferType(expr.Left)
		rightType := v.inferType(expr.Right)
		if v.tdxDaily && (isStringType(leftType) || isStringType(rightType)) {
			op := expr.Operator
			if (op == "=" || op == "==" || op == "!=") &&
				(leftType == "" || isStringType(leftType)) && (rightType == "" || isStringType(rightType)) {
				return errs
			}
			return append(errs, domainValidator.ValidationError{
				Code: domainErrors.ErrTypeError, CodeStr: "TYPE_ERROR",
				Message: "string operands require equality or inequality with another string", Severity: domainValidator.SeverityError,
			})
		}
		if leftType != "" && rightType != "" && leftType != rightType {
			if v.tdxDaily && (leftType == "Boolean" || rightType == "Boolean") &&
				(leftType == "Series" || rightType == "Series" || leftType == "Number" || rightType == "Number") {
				return errs
			}
			// Allow Series vs Number comparison (element-wise comparison produces filter)
			if !(leftType == "Series" && rightType == "Number") && !(leftType == "Number" && rightType == "Series") {
				errs = append(errs, domainValidator.ValidationError{
					Code:     domainErrors.ErrTypeError,
					CodeStr:  "TYPE_ERROR",
					Message:  fmt.Sprintf("cannot compare %s with %s", leftType, rightType),
					Severity: domainValidator.SeverityError,
				})
			}
		}
	case "+", "-", "*", "/", "%":
		leftType := v.inferType(expr.Left)
		rightType := v.inferType(expr.Right)
		if leftType != "" && leftType != "Number" && leftType != "Series" {
			errs = append(errs, domainValidator.ValidationError{
				Code:     domainErrors.ErrTypeError,
				CodeStr:  "TYPE_ERROR",
				Message:  fmt.Sprintf("arithmetic requires numeric operands, got %s", leftType),
				Severity: domainValidator.SeverityError,
			})
		}
		if rightType != "" && rightType != "Number" && rightType != "Series" {
			errs = append(errs, domainValidator.ValidationError{
				Code:     domainErrors.ErrTypeError,
				CodeStr:  "TYPE_ERROR",
				Message:  fmt.Sprintf("arithmetic requires numeric operands, got %s", rightType),
				Severity: domainValidator.SeverityError,
			})
		}
	}

	return errs
}

func (v *validator) validateUnaryExpr(expr *domainAST.UnaryExpression) []domainValidator.ValidationError {
	errs := v.validateNode(expr.Operand, "")
	if v.tdxDaily && isStringType(v.inferType(expr.Operand)) {
		errs = append(errs, domainValidator.ValidationError{
			Code: domainErrors.ErrTypeError, CodeStr: "TYPE_ERROR",
			Message: "unary operator requires a numeric or boolean operand", Severity: domainValidator.SeverityError,
		})
	}
	return errs
}

func (v *validator) validateFunctionCall(call *domainAST.FunctionCall) []domainValidator.ValidationError {
	var errs []domainValidator.ValidationError

	if domainFunc.IsReference(call.Name) {
		if _, err := domainFunc.ReferenceKey(call); err != nil {
			return []domainValidator.ValidationError{{Code: domainErrors.ErrTypeError, CodeStr: "AMBIGUOUS_SECURITY", Message: err.Error(), Severity: domainValidator.SeverityError}}
		}
	}
	if isTimeframeFunction(call.Name) {
		return v.validateTimeframeCall(call)
	}

	def, exists := v.funcRegistry.GetFunction(call.Name)
	if !exists {
		errs = append(errs, domainValidator.ValidationError{
			Code:     domainErrors.ErrUnknownFunction,
			CodeStr:  "UNKNOWN_FUNCTION",
			Message:  fmt.Sprintf("unknown function: %s", call.Name),
			Severity: domainValidator.SeverityError,
		})
		return errs
	}

	if len(call.Args) < len(def.Args) {
		requiredCount := 0
		for _, arg := range def.Args {
			if arg.Required {
				requiredCount++
			}
		}
		if len(call.Args) < requiredCount {
			errs = append(errs, domainValidator.ValidationError{
				Code:     domainErrors.ErrInvalidArgCount,
				CodeStr:  "INVALID_ARG_COUNT",
				Message:  fmt.Sprintf("function %s expects at least %d arguments, got %d", call.Name, requiredCount, len(call.Args)),
				Severity: domainValidator.SeverityError,
			})
		}
	}

	for i, arg := range call.Args {
		errs = append(errs, v.validateNode(arg, "")...)
		if i < len(def.Args) {
			argType := v.inferType(arg)
			expectedType := def.Args[i].ArgType
			if v.tdxDaily && i == 1 && (domainFunc.TDXZeroWindow(call.Name) || call.Name == "EMA") {
				expectedType = "Numeric"
			}
			if v.tdxDaily && i < 2 && call.Name == "LONGCROSS" {
				expectedType = "Numeric"
			}
			if v.tdxDaily && i == 0 && call.Name == "FILTER" {
				expectedType = "Condition"
			}
			if v.tdxDaily && i == 0 && (call.Name == "REF" || call.Name == "REFV") && isStringType(argType) {
				expectedType = domainFunc.TypeString
			}
			if argType != "" && argType != expectedType && !compatibleArgType(expectedType, argType, call.Name) {
				errs = append(errs, domainValidator.ValidationError{
					Code:     domainErrors.ErrTypeError,
					CodeStr:  "TYPE_ERROR",
					Message:  fmt.Sprintf("argument %d of %s expects %s, got %s", i+1, call.Name, expectedType, argType),
					Severity: domainValidator.SeverityError,
				})
			}
		}
	}

	if call.Name == "REF" && len(call.Args) >= 2 {
		if numLit, ok := call.Args[1].(*domainAST.NumberLiteral); ok && numLit.Value < 0 {
			errs = append(errs, domainValidator.ValidationError{
				Code:     domainErrors.ErrFutureFunction,
				CodeStr:  "FUTURE_FUNCTION",
				Message:  "future data reference detected: REF with negative index",
				Severity: domainValidator.SeverityError,
			})
		}
	}

	if err := domainFunc.ValidateTDXCompany(call); err != nil {
		return append(errs, historyArgumentError(call.Name, err.Error()))
	}
	if err := domainFunc.ValidateTDXCross(call); err != nil {
		return append(errs, historyArgumentError(call.Name, err.Error()))
	}
	if err := domainFunc.ValidateTDXBlock(call); err != nil {
		return append(errs, historyArgumentError(call.Name, err.Error()))
	}
	_, stateFunction := domainFunc.TDXDailyStateType(call.Name)
	_, stringFunction := domainFunc.TDXStringArity(call.Name)
	if domainFunc.IsTDXAccount(call.Name) || stateFunction || stringFunction || domainFunc.IsTDXSecurity(call.Name) || domainFunc.IsTDXControl(call.Name) || domainFunc.IsTDXDailyHistory(call.Name) {
		if len(call.Args) != len(def.Args) {
			return append(errs, historyArgumentError(call.Name, fmt.Sprintf("expects %d arguments", len(def.Args))))
		}
		if err := validateTDXHistoryCall(call); err != nil {
			errs = append(errs, *err)
		}
	}

	return errs
}

func historyArgumentError(name, message string) domainValidator.ValidationError {
	return domainValidator.ValidationError{
		Code: domainErrors.ErrInvalidArgCount, CodeStr: "INVALID_ARG_COUNT",
		Message: name + ": " + message, Severity: domainValidator.SeverityError,
	}
}

func validateTDXHistoryCall(call *domainAST.FunctionCall) *domainValidator.ValidationError {
	var issue domainValidator.ValidationError
	switch call.Name {
	case "REFV":
		switch offset := call.Args[1].(type) {
		case *domainAST.NumberLiteral:
			if offset.Value >= 0 {
				return nil
			}
		case *domainAST.UnaryExpression:
			if _, literal := offset.Operand.(*domainAST.NumberLiteral); !literal || offset.Operator != "-" {
				return nil
			}
		default:
			return nil
		}
		issue = domainValidator.ValidationError{
			Code: domainErrors.ErrFutureFunction, CodeStr: "FUTURE_FUNCTION",
			Message: "REFV: negative offsets reference future data", Severity: domainValidator.SeverityError,
		}
	case "BARSSINCEN":
		if n, ok := call.Args[1].(*domainAST.NumberLiteral); ok && n.Value > 0 &&
			n.Value < float64(math.MaxInt) && math.Trunc(n.Value) == n.Value {
			return nil
		}
		issue = historyArgumentError(call.Name, "N must be a positive integer literal")
	case "TFILT":
		start, startOK := dailyDateLiteral(call.Args[1])
		end, endOK := dailyDateLiteral(call.Args[3])
		m1, m1OK := call.Args[2].(*domainAST.NumberLiteral)
		m2, m2OK := call.Args[4].(*domainAST.NumberLiteral)
		if startOK && endOK && start <= end && m1OK && m2OK && m1.Value == 0 && m2.Value == 0 {
			return nil
		}
		issue = historyArgumentError(call.Name, "expected ordered daily DATE codes and zero time arguments")
	default:
		return nil
	}
	return &issue
}

func dailyDateLiteral(arg domainAST.Node) (int, bool) {
	n, ok := arg.(*domainAST.NumberLiteral)
	if !ok || n.Value < 101 || n.Value > 80_991_231 || math.Trunc(n.Value) != n.Value {
		return 0, false
	}
	code := int(n.Value)
	t := time.Date(1900+code/10000, time.Month(code/100%100), code%100, 0, 0, 0, 0, time.UTC)
	return code, domainFunc.TDExchangeDate(t) == code
}

func isStringType(typ string) bool {
	return typ == domainFunc.TypeString || typ == domainFunc.TypeStringSeries
}

func compatibleArgType(expectedType, argType, fnName string) bool {
	if expectedType == domainFunc.TypeString && isStringType(argType) {
		return true
	}
	if expectedType == "Series" && (argType == "Boolean" || argType == "Signal") {
		return true
	}
	if (expectedType == "Boolean" || expectedType == "Signal") && argType == "Series" {
		return true
	}
	if expectedType == "Condition" {
		switch argType {
		case "Series", "Number", "Boolean", "Signal":
			return true
		}
		return false
	}
	if expectedType == "Numeric" {
		return argType == "Series" || argType == "Number"
	}
	if expectedType == "Any" {
		return true
	}
	if expectedType == "Number" && argType == "Series" {
		switch strings.ToUpper(fnName) {
		case "ABS", "MAX", "MIN", "REF":
			return true
		}
	}
	if expectedType == "Signal" && argType == "Boolean" {
		return true
	}
	if expectedType == "Boolean" && argType == "Signal" {
		return true
	}
	return false
}

func (v *validator) validateTimeframeCall(call *domainAST.FunctionCall) []domainValidator.ValidationError {
	var errs []domainValidator.ValidationError
	if len(call.Args) != 2 {
		return []domainValidator.ValidationError{{
			Code:     domainErrors.ErrInvalidArgCount,
			CodeStr:  "INVALID_ARG_COUNT",
			Message:  fmt.Sprintf("function %s expects 2 arguments, got %d", call.Name, len(call.Args)),
			Severity: domainValidator.SeverityError,
		}}
	}
	lit, ok := call.Args[0].(*domainAST.StringLiteral)
	if !ok {
		errs = append(errs, domainValidator.ValidationError{
			Code:     domainErrors.ErrTypeError,
			CodeStr:  "TYPE_ERROR",
			Message:  fmt.Sprintf("argument 1 of %s expects String", call.Name),
			Severity: domainValidator.SeverityError,
		})
	} else if strings.TrimSpace(lit.Value) == "" {
		errs = append(errs, domainValidator.ValidationError{
			Code:     domainErrors.ErrTypeError,
			CodeStr:  "TYPE_ERROR",
			Message:  fmt.Sprintf("argument 1 of %s cannot be empty", call.Name),
			Severity: domainValidator.SeverityError,
		})
	}
	errs = append(errs, v.validateNode(call.Args[1], "")...)
	return errs
}

func isTimeframeFunction(name string) bool {
	switch strings.ToUpper(name) {
	case "TF", "LAST_TF", "ANY_TF", "EVERY_TF":
		return true
	default:
		return false
	}
}

func (v *validator) validateIdentifier(ident *domainAST.Identifier) []domainValidator.ValidationError {
	name := strings.ToUpper(ident.Name)
	_, stateFunction := domainFunc.TDXDailyStateType(name)
	_, stringFunction := domainFunc.TDXStringArity(name)
	_, blockFunction := domainFunc.TDXBlock(name)
	_, crossFunction := domainFunc.TDXCross(name)
	_, companyFunction := domainFunc.TDXCompany(name)
	newDaily := domainFunc.IsTDXAccount(name) || companyFunction || stateFunction || stringFunction || blockFunction || crossFunction || domainFunc.IsTDXSecurity(name) || domainFunc.IsTDXControl(name) || domainFunc.IsTDXDailyBasic(name) || domainFunc.IsTDXDailyHistory(name)
	if v.varRegistry.Exists(ident.Name) || (v.funcRegistry.Exists(ident.Name) && !newDaily) {
		return nil
	}

	// Check user-defined variables
	if _, ok := v.userVars[strings.ToLower(ident.Name)]; ok {
		return nil
	}

	upper := strings.ToUpper(ident.Name)
	if upper == "TRUE" || upper == "FALSE" {
		return nil
	}

	return []domainValidator.ValidationError{{
		Code:     domainErrors.ErrUnknownVariable,
		CodeStr:  "UNKNOWN_VARIABLE",
		Message:  fmt.Sprintf("unknown variable: %s", ident.Name),
		Severity: domainValidator.SeverityError,
	}}
}

func (v *validator) inferType(node domainAST.Node) string {
	switch n := node.(type) {
	case *domainAST.NumberLiteral:
		return "Number"
	case *domainAST.StringLiteral:
		return "String"
	case *domainAST.BoolLiteral:
		return "Boolean"
	case *domainAST.Assignment:
		return v.inferType(n.Value)
	case *domainAST.Program:
		if len(n.Statements) > 0 {
			return v.inferType(n.Statements[len(n.Statements)-1])
		}
		return ""
	case *domainAST.Identifier:
		upper := strings.ToUpper(n.Name)
		if upper == "TRUE" || upper == "FALSE" {
			return "Boolean"
		}
		if varDef, ok := v.varRegistry.GetVariable(n.Name); ok {
			return string(varDef.VarType)
		}
		if v.tdxDaily {
			return v.userVars[strings.ToLower(n.Name)]
		}
		return ""
	case *domainAST.FunctionCall:
		switch strings.ToUpper(n.Name) {
		case "REF", "REFV":
			if v.tdxDaily && len(n.Args) > 0 && isStringType(v.inferType(n.Args[0])) {
				return domainFunc.TypeStringSeries
			}
		case domainFunc.IFC, domainFunc.TestSkip:
			return "" // Flow expressions lack a single static result shape.
		case "ANY_TF", "EVERY_TF":
			return "Boolean"
		case "TF", "LAST_TF":
			if len(n.Args) != 2 {
				return ""
			}
			return timeframeReturnType(v.inferType(n.Args[1]))
		}
		if def, ok := v.funcRegistry.GetFunction(n.Name); ok {
			return def.ReturnType
		}
		return ""
	case *domainAST.BinaryExpression:
		op := strings.ToUpper(n.Operator)
		switch op {
		case "AND", "OR":
			return "Boolean"
		case ">", "<", ">=", "<=", "=", "==", "!=":
			return "Boolean"
		default:
			// Arithmetic: if either operand is Series, the result is Series.
			// e.g. REF(VOL,1) * 1.5 -> Series, CLOSE + 10 -> Series
			leftType := v.inferType(n.Left)
			rightType := v.inferType(n.Right)
			if leftType == "Series" || rightType == "Series" {
				return "Series"
			}
			return "Number"
		}
	case *domainAST.UnaryExpression:
		op := strings.ToUpper(n.Operator)
		if op == "NOT" {
			return "Boolean"
		}
		return v.inferType(n.Operand)
	default:
		return ""
	}
}

func timeframeReturnType(inner string) string {
	switch inner {
	case "Boolean", "Signal":
		return "Boolean"
	case "Series", "Number":
		return "Number"
	default:
		return inner
	}
}
