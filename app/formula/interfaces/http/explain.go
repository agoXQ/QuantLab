package http

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/gin-gonic/gin"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
)

type explainFunction struct {
	Name        string          `json:"name"`
	Category    string          `json:"category"`
	ReturnType  string          `json:"return_type"`
	Description string          `json:"description"`
	Params      []functionParam `json:"params"`
}

type explainTimeframe struct {
	Function   string `json:"function"`
	Timeframe  string `json:"timeframe"`
	Expression string `json:"expression"`
}

type explainAssignment struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

type explainResponse struct {
	FormulaProfile string              `json:"formula_profile"`
	FormulaHash    string              `json:"formula_hash"`
	Valid          bool                `json:"valid"`
	ErrorCode      int                 `json:"error_code,omitempty"`
	Error          string              `json:"error,omitempty"`
	PlanType       string              `json:"plan_type,omitempty"`
	Summary        string              `json:"summary,omitempty"`
	Variables      []string            `json:"variables,omitempty"`
	Functions      []explainFunction   `json:"functions,omitempty"`
	Timeframes     []explainTimeframe  `json:"timeframes,omitempty"`
	Assignments    []explainAssignment `json:"assignments,omitempty"`
}

type explainCollector struct {
	vars        map[string]struct{}
	funcs       map[string]struct{}
	timeframes  []explainTimeframe
	assignments []explainAssignment
	locals      map[string]struct{}
}

// Explain handles POST /api/v1/formula/explain.
func (h *Handler) Explain(c *gin.Context) {
	var req formulaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	ctx, ok := requestProfile(c, req.FormulaProfile)
	if !ok {
		return
	}
	hash := h.svc.FormulaHash(formulaprofile.HashInput(ctx, req.Formula))
	compiled, err := h.svc.Compile(ctx, req.Formula)
	if err != nil {
		c.JSON(http.StatusOK, explainResponse{
			FormulaProfile: string(formulaprofile.FromContext(ctx)),
			FormulaHash:    hash,
			Valid:          false,
			Error:          err.Error(),
		})
		return
	}
	if compiled == nil {
		c.JSON(http.StatusOK, explainResponse{
			FormulaProfile: string(formulaprofile.FromContext(ctx)),
			FormulaHash:    hash,
			Valid:          false,
			Error:          "formula compile returned empty result",
		})
		return
	}
	if !compiled.Valid {
		c.JSON(http.StatusOK, explainResponse{
			FormulaProfile: string(formulaprofile.FromContext(ctx)),
			FormulaHash:    hash,
			Valid:          false,
			ErrorCode:      compiled.ErrorCode,
			Error:          compiled.ErrorMsg,
		})
		return
	}

	defs, err := h.svc.ListFunctions(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	collector := newExplainCollector()
	collector.collect(compiled.AST)
	planType := ""
	if compiled.Plan != nil {
		planType = string(compiled.Plan.PlanType)
	}

	c.JSON(http.StatusOK, explainResponse{
		FormulaProfile: string(formulaprofile.FromContext(ctx)),
		FormulaHash:    hash,
		Valid:          true,
		PlanType:       planType,
		Summary:        buildExplainSummary(planType, collector),
		Variables:      sortedKeys(collector.vars),
		Functions:      buildExplainFunctions(collector.funcs, defs),
		Timeframes:     collector.timeframes,
		Assignments:    collector.assignments,
	})
}

func newExplainCollector() *explainCollector {
	return &explainCollector{
		vars:   make(map[string]struct{}),
		funcs:  make(map[string]struct{}),
		locals: make(map[string]struct{}),
	}
}

func (c *explainCollector) collect(node domainAST.Node) {
	switch n := node.(type) {
	case *domainAST.Program:
		for _, stmt := range n.Statements {
			c.collect(stmt)
		}
	case *domainAST.Assignment:
		name := strings.ToUpper(n.Name)
		c.locals[name] = struct{}{}
		c.assignments = append(c.assignments, explainAssignment{Name: n.Name, Expression: nodeString(n.Value)})
		c.collect(n.Value)
	case *domainAST.BinaryExpression:
		c.collect(n.Left)
		c.collect(n.Right)
	case *domainAST.UnaryExpression:
		c.collect(n.Operand)
	case *domainAST.FunctionCall:
		upper := strings.ToUpper(n.Name)
		c.funcs[upper] = struct{}{}
		if isExplainTimeframeFunction(upper) && len(n.Args) >= 2 {
			tf := ""
			if lit, ok := n.Args[0].(*domainAST.StringLiteral); ok {
				tf = lit.Value
			}
			c.timeframes = append(c.timeframes, explainTimeframe{
				Function:   upper,
				Timeframe:  tf,
				Expression: nodeString(n.Args[1]),
			})
		}
		for _, arg := range n.Args {
			c.collect(arg)
		}
	case *domainAST.Identifier:
		upper := strings.ToUpper(n.Name)
		if upper == "TRUE" || upper == "FALSE" {
			return
		}
		if _, ok := c.locals[upper]; ok {
			return
		}
		c.vars[upper] = struct{}{}
	}
}

func buildExplainFunctions(used map[string]struct{}, defs []domainFunc.FunctionDefinition) []explainFunction {
	defByName := make(map[string]domainFunc.FunctionDefinition, len(defs))
	for _, def := range defs {
		defByName[strings.ToUpper(def.Name)] = def
	}
	names := sortedKeys(used)
	out := make([]explainFunction, 0, len(names))
	for _, name := range names {
		def, ok := defByName[name]
		if !ok {
			out = append(out, explainFunction{Name: name})
			continue
		}
		params := make([]functionParam, len(def.Args))
		for i, arg := range def.Args {
			params[i] = functionParam{Name: arg.Name, ParamType: arg.ArgType}
		}
		out = append(out, explainFunction{
			Name:        def.Name,
			Category:    def.Category,
			ReturnType:  def.ReturnType,
			Description: def.Description,
			Params:      params,
		})
	}
	return out
}

func buildExplainSummary(planType string, collector *explainCollector) string {
	parts := make([]string, 0, 4)
	if planType != "" {
		parts = append(parts, fmt.Sprintf("公式被规划为 %s 类型", planType))
	}
	if len(collector.vars) > 0 {
		parts = append(parts, fmt.Sprintf("依赖 %d 个变量", len(collector.vars)))
	}
	if len(collector.funcs) > 0 {
		parts = append(parts, fmt.Sprintf("调用 %d 个函数", len(collector.funcs)))
	}
	if len(collector.timeframes) > 0 {
		parts = append(parts, fmt.Sprintf("包含 %d 个多周期引用", len(collector.timeframes)))
	}
	if len(parts) == 0 {
		return "公式可编译，但未发现变量或函数依赖。"
	}
	return strings.Join(parts, "，") + "。"
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func nodeString(node domainAST.Node) string {
	if node == nil {
		return ""
	}
	return node.String()
}

func isExplainTimeframeFunction(name string) bool {
	switch strings.ToUpper(name) {
	case "TF", "LAST_TF", "ANY_TF", "EVERY_TF":
		return true
	default:
		return false
	}
}
