package transport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	registry "github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/formula/research"
	"github.com/agoXQ/QuantLab/app/mcp/domain/page"
	strategy "github.com/agoXQ/QuantLab/app/strategy/pb"
	"google.golang.org/grpc"
)

type successfulCompiler struct{ badCompiler }

func (successfulCompiler) Compile(context.Context, *pb.CompileRequest, ...grpc.CallOption) (*pb.CompileResponse, error) {
	return &pb.CompileResponse{Valid: true, FormulaProfile: profile}, nil
}
func (successfulCompiler) GetFunction(context.Context, *pb.GetFunctionRequest, ...grpc.CallOption) (*pb.GetFunctionResponse, error) {
	return &pb.GetFunctionResponse{FormulaProfile: profile, Function: &pb.FunctionDefinition{Name: "FILTER"}}, nil
}
func TestDailyReadiness(t *testing.T) {
	a := Access{Formula: successfulCompiler{}}
	for _, tc := range []struct {
		text   string
		ready  bool
		marker string
	}{
		{"REF(MA(CLOSE,5),1)>0", true, `"required_daily_bars":6`},
		{"REF(CLOSE,-1)>0", false, "FUTURE_REFERENCE"},
		{"FILTER(CLOSE>OPEN,3)", true, "run_start_v1"}, {"EMA(CLOSE,3)>0", false, "STATE_HISTORY_REQUIRED"},
	} {
		r := a.check(t.Context(), object{"text": tc.text, "purpose": "selection"}).StructuredContent.(object)
		if r["compile"] != "passed" || r["backtest_ready"] != tc.ready || !strings.Contains(string(canonical(r)), tc.marker) || r["dependency_digest"] == nil {
			t.Errorf("%s: %s", tc.text, canonical(r))
		}
	}
	r := a.functions(t.Context(), object{"name": "FILTER"}).StructuredContent
	for _, s := range []string{`"stateful":true`, `"supports_backtest":true`, `"backtest_requires":"run_start_v1"`} {
		if !strings.Contains(string(canonical(r)), s) {
			t.Errorf("missing %s in %s", s, canonical(r))
		}
	}
}

type readOnlyStrategy struct{ strategy.StrategyServiceClient }

func (readOnlyStrategy) PreviewVersion(context.Context, *strategy.PreviewVersionRequest, ...grpc.CallOption) (*strategy.PreviewVersionResponse, error) {
	return &strategy.PreviewVersionResponse{}, nil
}
func TestStrategyPreviewShowsStateWithoutSaving(t *testing.T) {
	const expr = "FILTER(CLOSE>OPEN,3)"
	a := Access{Formula: successfulCompiler{}, Strategy: readOnlyStrategy{}}
	check := a.check(t.Context(), object{"text": expr, "purpose": "selection"}).StructuredContent.(object)
	preview := a.preview(t.Context(), object{"draft": draft{Profile: profile, Text: expr, Title: "filter"}, "target": target{Mode: "new"}}).StructuredContent.(object)
	if preview["valid"] != true || preview["persisted"] != false || preview["backtest_ready"] != true || preview["dependency_digest"] != check["dependency_digest"] || preview["filter_mode"] != "run_start_v1" {
		t.Fatalf("%s", canonical(preview))
	}
}

func TestPhaseOneMCPPreview(t *testing.T) {
	a := Access{Formula: successfulCompiler{}, Strategy: readOnlyStrategy{}}
	for _, expr := range []string{"ROUND2(C,2)>1", "LAST(C>O,4,1)", "REFDATE(C,1240105)>0"} {
		check := a.check(t.Context(), object{"text": expr, "purpose": "selection"}).StructuredContent.(object)
		preview := a.preview(t.Context(), object{"draft": draft{Profile: profile, Text: expr, Title: "daily"}, "target": target{Mode: "new"}}).StructuredContent.(object)
		if check["data_status"] != "pending" || check["compile"] != "passed" || preview["data_status"] != "pending" || check["dependency_digest"] != preview["dependency_digest"] {
			t.Errorf("%s %+v %+v", expr, check, preview)
		}
	}
}

type catalogueCompiler struct {
	successfulCompiler
	defs []*pb.FunctionDefinition
}

func (c catalogueCompiler) ListFunctions(context.Context, *pb.ListFunctionsRequest, ...grpc.CallOption) (*pb.ListFunctionsResponse, error) {
	return &pb.ListFunctionsResponse{FormulaProfile: profile, Functions: c.defs}, nil
}

func TestPhaseOnePages(t *testing.T) {
	ds, err := f.WithDailyFieldsCapabilities(f.NewService(nil, nil, nil, nil, nil, registry.NewRegistry())).ListFunctions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	c := catalogueCompiler{}
	names := map[string]bool{}
	var ordered []*pb.FunctionDefinition
	for _, d := range ds {
		def := &pb.FunctionDefinition{Name: d.Name}
		c.defs = append(c.defs, def)
		names[d.Name] = true
		if !function.IsReference(d.Name) {
			ordered = append(ordered, def)
		}
	}
	for _, ref := range function.ReferenceFunctions() {
		d := &pb.FunctionDefinition{Name: ref.Name, Category: ref.Category, Description: ref.Description, ReturnType: ref.ReturnType, DataDependencies: ref.DataDependencies}
		for _, arg := range ref.Args {
			d.Params = append(d.Params, &pb.FunctionParam{Name: arg.Name, ParamType: arg.ArgType})
		}
		ordered = append(ordered, d)
	}
	a := Access{Formula: c, Secret: make([]byte, 32)}
	fetch := func(cursor string) object {
		return a.functions(t.Context(), object{"page": object{"limit": float64(100), "cursor": cursor}}).StructuredContent.(object)
	}
	cursor := ""
	enabled := 0
	for _, count := range []int{100, 68} {
		r := fetch(cursor)
		items, ok := r["items"].([]object)
		if !ok || len(items) != count {
			t.Fatal(len(items), r["error"])
		}
		for _, item := range items {
			name := item["name"].(string)
			if !names[name] || item["capability_version"] != research.Version {
				t.Fatal(name)
			}
			delete(names, name)
			if item["capability"].(research.Capability).Backtest {
				enabled++
			}
		}
		cursor = r["next_cursor"].(string)
	}
	if len(names) != 0 || enabled != 136 || cursor != "" {
		t.Fatal(names, enabled, cursor)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	raw, err := json.Marshal(ordered)
	if err != nil {
		t.Fatal(err)
	}
	binding := func(version string) string {
		return fmt.Sprintf("functions:0:%s:%q:%q:%x", profile, "", "", sha256.Sum256(append(raw, version...)))
	}
	if fetch(page.Sign(a.Secret, binding(research.Version), 100))["count"] != 68 {
		t.Fatal("cursor fixture diverged")
	}
	if !strings.Contains(string(canonical(fetch(page.Sign(a.Secret, binding("daily-dependencies-v2"), 100)))), "INVALID_CURSOR") {
		t.Fatal("obsolete cursor accepted")
	}
}
