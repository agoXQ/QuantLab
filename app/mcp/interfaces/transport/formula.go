package transport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/application/tradingrules"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/formula/research"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/agoXQ/QuantLab/app/mcp/domain/page"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/metadata"
)

func addFormula(s *mcp.Server, c contracts.Catalog, a Access) {
	register(s, c, "formula_functions", "按 name 精确匹配函数，或用 query 搜索。page.limit 1 到 100，默认 20。", a.functions)
	register(s, c, "formula_check", "输入完整日线表达式及 purpose，分别报告校验和编译状态。未执行历史行情。", a.check)
}
func (a Access) rpc(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", strconv.FormatInt(a.Owner, 10))), 4*time.Second)
}
func (a Access) functions(ctx context.Context, in object) *mcp.CallToolResult {
	ctx, cancel := a.rpc(ctx)
	defer cancel()
	name, _ := in["name"].(string)
	q, _ := in["query"].(string)
	if name != "" && q != "" {
		return failure("", "INVALID_INPUT", 0)
	}
	q = strings.ToUpper(q)
	p, _ := in["page"].(object)
	cursor, _ := p["cursor"].(string)
	limit := 20
	if n, ok := p["limit"].(float64); ok {
		limit = int(n)
	}
	var defs []*pb.FunctionDefinition
	// This catalog is also used by the strategy and replay compilers.
	// A legacy standalone service may not yet expose these references.
	for _, ref := range function.ReferenceFunctions() {
		if name != "" && !strings.EqualFold(name, ref.Name) || !strings.Contains(strings.ToUpper(ref.Name+" "+ref.Description), q) {
			continue
		}
		d := &pb.FunctionDefinition{Name: ref.Name, Category: ref.Category, Description: ref.Description, ReturnType: ref.ReturnType, DataDependencies: ref.DataDependencies}
		for _, arg := range ref.Args {
			d.Params = append(d.Params, &pb.FunctionParam{Name: arg.Name, ParamType: arg.ArgType})
		}
		defs = append(defs, d)
	}
	if name != "" && len(defs) == 0 {
		r, err := a.Formula.GetFunction(ctx, &pb.GetFunctionRequest{Name: strings.ToUpper(name), FormulaProfile: profile})
		if err != nil || r.GetFormulaProfile() != profile {
			return failure("", "TEMPORARY_UNAVAILABLE", 1000)
		}
		if r.GetFunction() == nil {
			return failure("", "FUNCTION_NOT_FOUND", 0)
		}
		defs = []*pb.FunctionDefinition{r.Function}
	} else if name == "" {
		r, err := a.Formula.ListFunctions(ctx, &pb.ListFunctionsRequest{FormulaProfile: profile})
		if err != nil || r.GetFormulaProfile() != profile {
			return failure("", "TEMPORARY_UNAVAILABLE", 1000)
		}
		for _, d := range r.Functions {
			if d != nil && !function.IsReference(strings.ToUpper(d.Name)) && strings.Contains(strings.ToUpper(d.Name+" "+d.Description), q) {
				defs = append(defs, d)
			}
		}
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Name < defs[j].Name })
	raw, err := json.Marshal(defs)
	if err != nil {
		return failure("", "INVALID_RESULT", 0)
	}
	binding := fmt.Sprintf("functions:%d:%s:%q:%q:%x", a.Owner, profile, name, q, sha256.Sum256(append(raw, research.Version...)))
	start, e := page.Parse(a.Secret, binding, cursor)
	if e != nil || start > int64(len(defs)) {
		return failure("", "INVALID_CURSOR", 0)
	}
	end := min(int(start)+limit, len(defs))
	next := ""
	if end < len(defs) {
		next = page.Sign(a.Secret, binding, int64(end))
	}
	items := []object{}
	for _, d := range defs[start:end] {
		item := object{"name": d.Name, "category": d.Category, "description": d.Description, "params": d.Params, "return_type": d.ReturnType, "data_dependencies": d.DataDependencies, "capability": research.CapabilityFor(d.Name), "capability_version": research.Version}
		if function.IsReference(d.Name) {
			cap := research.CapabilityFor(d.Name)
			cap.Screening, cap.Indicator = false, false
			cap.Requires = "verified_reference_snapshot"
			item["capability"] = cap
			item["compiler"] = "embedded_daily"
		}
		items = append(items, item)
	}
	return result(object{"items": items, "profile": profile, "count": len(items), "has_more": next != "", "next_cursor": next, "truncated": false})
}

func (a Access) check(ctx context.Context, in object) *mcp.CallToolResult {
	text := in["text"].(string)
	if strings.TrimSpace(text) == "" || len(text) > 256<<10 {
		return failure("", "INVALID_FORMULA_SIZE", 0)
	}
	ctx, cancel := a.rpc(ctx)
	defer cancel()
	out := object{"backtest_ready": false, "profile": profile, "purpose": in["purpose"], "validate": "failed", "compile": "skipped", "semantics_verified": false, "result_type": "unknown", "issues": []object{}}
	purpose, _ := in["purpose"].(string)
	report := research.Analyze(ctx, profile, []research.Rule{{Path: purpose, Text: text}})
	report.AddTo(out)
	issue := func(stage string, code int32, message string) *mcp.CallToolResult {
		out["backtest_ready"] = false
		out["data_status"] = "restricted"
		out["issues"] = []object{{"stage": stage, "code": code, "message": message, "position": nil}}
		return result(out)
	}
	path, _ := in["purpose"].(string)
	if err := tradingrules.Check(path, text); err != nil {
		return issue("validate", 1004, err.Error())
	}
	// Only validated AST references can use the embedded strategy compiler.
	// Field availability, aligned dates and actual prices need signed preflight.
	if len(report.References) > 0 {
		out["reference_evidence"] = "requires_preflight"
		if purpose == "indicator" {
			return issue("validate", 1004, "REFERENCE_REQUIRES_BACKTEST")
		}
		valid := report.Ready || len(report.Issues) > 0
		for _, issue := range report.Issues {
			if !issue.Deferred {
				valid = false
				break
			}
		}
		if valid {
			out["compiler"] = "embedded_daily"
			out["validate"] = "passed"
			out["compile"] = "passed"
			return result(out)
		}
	}
	v, e := a.Formula.Validate(ctx, &pb.ValidateRequest{Formula: text, FormulaProfile: profile})
	if e != nil || v.GetFormulaProfile() != profile {
		return failure("", "TEMPORARY_UNAVAILABLE", 1000)
	}
	// The standalone formula service can predate trading-context variables.
	// For these rules the strategy and replay services both use the embedded
	// daily compiler that produced this report. Never override ordinary errors.
	if !v.Valid && report.Ready && tradingrules.Check("selection", text) != nil {
		out["validate"] = "passed"
		out["compile"] = "passed"
		out["compiler"] = "embedded_daily"
		return result(out)
	}
	if !v.Valid {
		return issue("validate", v.ErrorCode, v.Error)
	}
	out["validate"] = "passed"
	comp, e := a.Formula.Compile(ctx, &pb.CompileRequest{Formula: text, FormulaProfile: profile})
	if e != nil || comp.GetFormulaProfile() != profile {
		r := failure("", "TEMPORARY_UNAVAILABLE", 1000)
		data := r.StructuredContent.(object)
		data["validate"] = "passed"
		data["compile"] = "unavailable"
		r = result(data)
		r.IsError = true
		return r
	}
	if !comp.Valid {
		out["compile"] = "failed"
		return issue("compile", comp.ErrorCode, comp.Error)
	}
	out["compile"] = "passed"
	return result(out)
}
