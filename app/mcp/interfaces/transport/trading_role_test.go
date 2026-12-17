package transport

import (
	"context"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/formula/pb"
	"google.golang.org/grpc"
)

type contextCompiler struct{ badCompiler }

func (contextCompiler) Compile(context.Context, *pb.CompileRequest, ...grpc.CallOption) (*pb.CompileResponse, error) {
	return &pb.CompileResponse{Valid: true, FormulaProfile: profile}, nil
}
func TestContextPurposes(t *testing.T) {
	a := Access{Formula: contextCompiler{}}
	for _, purpose := range []string{"sell", "risk", "position", "selection", "buy", "ranking", "indicator", "rebalance"} {
		r := a.check(t.Context(), object{"text": "HOLD_DAYS>=4", "purpose": purpose}).StructuredContent.(object)
		allowed := purpose == "sell" || purpose == "position" || purpose == "risk"
		if (r["compile"] == "passed") != allowed || !allowed && !strings.Contains(string(canonical(r)), "CONTEXT_NOT_ALLOWED") {
			t.Errorf("%s %v", purpose, r)
		}
	}
	r := a.check(t.Context(), object{"text": "HOLD_DAYS:=1;HOLD_DAYS>0", "purpose": "sell"}).StructuredContent.(object)
	if r["validate"] != "failed" {
		t.Fatal("reserved parameter accepted")
	}
}

type legacyContextCompiler struct{ badCompiler }

func (legacyContextCompiler) Validate(context.Context, *pb.ValidateRequest, ...grpc.CallOption) (*pb.ValidateResponse, error) {
	return &pb.ValidateResponse{Valid: false, FormulaProfile: profile, Error: "unknown variable: HOLD_DAYS"}, nil
}
func TestTradingRoleWithLegacyFormulaService(t *testing.T) {
	a := Access{Formula: legacyContextCompiler{}}
	for _, tc := range []struct {
		text  string
		ready bool
	}{{"HOLD_DAYS>=4", true}, {"HOLD_DAYS>=", false}, {"HOLD_DAYS+UNDEFINED>1", false}} {
		r := a.check(t.Context(), object{"purpose": "sell", "text": tc.text}).StructuredContent.(object)
		if (r["compile"] == "passed") != tc.ready || r["backtest_ready"] != tc.ready {
			t.Errorf("%s: %s", tc.text, canonical(r))
		}
	}
}
