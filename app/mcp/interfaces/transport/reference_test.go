package transport

import (
	"context"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/strategy/domain/version"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"google.golang.org/grpc"
)

type oldReferences struct{ legacyContextCompiler }

func (oldReferences) GetFunction(context.Context, *pb.GetFunctionRequest, ...grpc.CallOption) (*pb.GetFunctionResponse, error) {
	return &pb.GetFunctionResponse{FormulaProfile: profile}, nil
}
func (oldReferences) ListFunctions(context.Context, *pb.ListFunctionsRequest, ...grpc.CallOption) (*pb.ListFunctionsResponse, error) {
	return &pb.ListFunctionsResponse{FormulaProfile: profile, Functions: []*pb.FunctionDefinition{{Name: "MA"}, {Name: "SECURITY", Description: "stale"}}}, nil
}

func TestEmbeddedReferenceCatalog(t *testing.T) {
	a := Access{Formula: oldReferences{}, Secret: make([]byte, 32)}
	for _, tc := range []struct{ k, v, marker string }{{"name", "index_close", "index_daily"}, {"query", "SECURITY", "daily_price"}, {"query", "指数", "INDEX_CLOSE"}} {
		r := a.functions(t.Context(), object{tc.k: tc.v}).StructuredContent.(object)
		str := string(canonical(r))
		if r["count"] != 1 || !strings.Contains(str, tc.marker) || !strings.Contains(str, "embedded_daily") || !strings.Contains(str, `"supports_screening":false`) {
			t.Errorf("%s: %s", tc.v, str)
		}
	}
}

func TestEmbeddedReferenceCheck(t *testing.T) {
	a := Access{Formula: oldReferences{}, Strategy: readOnlyStrategy{}}
	for _, tc := range []struct{ text, ref string }{
		{"CLOSE/REF(CLOSE,10)-INDEX_CLOSE('000300')/REF(INDEX_CLOSE('000300'),10)>0", "index:000300.SH"},
		{"SECURITY('000001.SZ',CLOSE)>0", "equity:000001.SZ"},
	} {
		r := a.check(t.Context(), object{"purpose": "selection", "text": tc.text}).StructuredContent.(object)
		if r["compile"] != "passed" || r["validate"] != "passed" || r["compiler"] != "embedded_daily" || r["semantics_verified"] != false || r["reference_evidence"] != "requires_preflight" || !strings.Contains(string(canonical(r["references"])), tc.ref) {
			t.Errorf("%s", canonical(r))
		}
		plan := &tradingplan.Plan{Version: 2, EntryMode: "direct", ExitMode: "external", MaxPositions: 3, PositionMode: "equal", BuySteps: []*tradingplan.Step{{Ratio: 1}}}
		// Both the private save transaction and the strategy RPC call this validator.
		v := version.StrategyVersion{FormulaProfile: profile, FormulaText: tc.text, TradingPlan: plan}
		if _, issues := v.Preview(); len(issues) > 0 {
			t.Fatal(issues)
		}
		preview := a.preview(t.Context(), object{"draft": draft{Profile: profile, Text: tc.text, Title: "rs", Plan: plan}, "target": target{Mode: "new"}}).StructuredContent.(object)
		if preview["valid"] != true || preview["digest"] == nil || r["dependency_digest"] != preview["dependency_digest"] {
			t.Errorf("preview %s", canonical(preview))
		}
	}
	for _, text := range []string{"SECURITY('000001',CLOSE)>0", "SECURITY('000001.SZ',HIGH)>0", "INDEX_CLOSE('333333')>0", "REF(INDEX_CLOSE('000300'),-1)>0", "INDEX_CLOSE('000300')>UNKNOWN", "CLOSE>0"} {
		r := a.check(t.Context(), object{"purpose": "selection", "text": text}).StructuredContent.(object)
		if r["compile"] == "passed" || r["backtest_ready"] == true {
			t.Errorf("%s: %s", text, canonical(r))
		}
	}
}
