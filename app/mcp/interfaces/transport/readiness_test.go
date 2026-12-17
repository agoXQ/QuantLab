package transport

import (
	"context"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/formula/pb"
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
		{"FILTER(CLOSE>OPEN,3)", false, "STATE_HISTORY_REQUIRED"},
	} {
		r := a.check(t.Context(), object{"text": tc.text, "purpose": "selection"}).StructuredContent.(object)
		if r["compile"] != "passed" || r["backtest_ready"] != tc.ready || !strings.Contains(string(canonical(r)), tc.marker) || r["dependency_digest"] == nil {
			t.Errorf("%s: %s", tc.text, canonical(r))
		}
	}
	r := a.functions(t.Context(), object{"name": "FILTER"}).StructuredContent
	for _, s := range []string{`"stateful":true`, `"supports_backtest":true`, `"backtest_requires":"verified_listing_history"`} {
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
	if preview["valid"] != true || preview["persisted"] != false || preview["backtest_ready"] != false || preview["dependency_digest"] != check["dependency_digest"] || !strings.Contains(string(canonical(preview["backtest_issues"])), "STATE_HISTORY_REQUIRED") {
		t.Fatalf("%s", canonical(preview))
	}
}
