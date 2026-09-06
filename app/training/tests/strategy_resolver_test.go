package tests

import (
	"context"
	"testing"

	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	infraStrategy "github.com/agoXQ/QuantLab/app/training/infrastructure/strategy"
	"google.golang.org/grpc"
)

func TestStrategyResolverResolveFormula(t *testing.T) {
	resolver := infraStrategy.NewResolver(fakeStrategyClient{formula: "C > 0"})
	formula, err := resolver.ResolveFormula(context.Background(), 42, "1001")
	if err != nil {
		t.Fatalf("ResolveFormula() error = %v", err)
	}
	if formula != "C > 0" {
		t.Fatalf("formula = %q", formula)
	}
}

type fakeStrategyClient struct {
	strategypb.StrategyServiceClient
	formula string
}

func (f fakeStrategyClient) GetVersion(ctx context.Context, in *strategypb.GetVersionRequest, opts ...grpc.CallOption) (*strategypb.GetVersionResponse, error) {
	return &strategypb.GetVersionResponse{Version: &strategypb.StrategyVersion{Id: in.VersionId, FormulaText: f.formula}}, nil
}
