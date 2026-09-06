package handler

import (
	"net/http/httptest"
	"testing"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/gin-gonic/gin"
)

func TestStrategyVersionPayloadHidesFormulaForNonOwner(t *testing.T) {
	version := &strategypb.StrategyVersion{
		Id:            11,
		StrategyId:    22,
		VersionNo:     "1",
		FormulaText:   "ROE > 0",
		BuyRule:       "BUY",
		SellRule:      "SELL",
		RiskRule:      "RISK",
		PositionRule:  "POSITION",
		RebalanceRule: "REBALANCE",
		ChangeLog:     "init",
		CreatedBy:     7,
		CreatedAt:     1700000000,
	}

	payload := strategyVersionPayload(version, false)
	for _, key := range []string{"formula_text", "buy_rule", "sell_rule", "risk_rule", "position_rule", "rebalance_rule"} {
		if got := payload[key]; got != "" {
			t.Fatalf("expected %s hidden, got %#v", key, got)
		}
	}
	if got := payload["can_view_formula"]; got != false {
		t.Fatalf("expected can_view_formula=false, got %#v", got)
	}
	if got := payload["can_execute_strategy"]; got != true {
		t.Fatalf("expected can_execute_strategy=true, got %#v", got)
	}
}

func TestCanViewStrategyFormulaAllowsPublicAndOwner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	strategy := &strategypb.Strategy{
		Id:         22,
		AuthorId:   7,
		Status:     commonpb.Status_PUBLISHED,
		Visibility: commonpb.Visibility_PUBLIC,
	}

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	if !canViewStrategyFormula(ctx, strategy) {
		t.Fatal("anonymous caller should view public formula")
	}

	ctx, _ = gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("gateway_caller_id", int64(8))
	if !canViewStrategyFormula(ctx, strategy) {
		t.Fatal("non-owner caller should view public formula")
	}

	privateStrategy := &strategypb.Strategy{
		Id:         23,
		AuthorId:   7,
		Status:     commonpb.Status_DRAFT,
		Visibility: commonpb.Visibility_PRIVATE,
	}

	ctx, _ = gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("gateway_caller_id", int64(8))
	if canViewStrategyFormula(ctx, privateStrategy) {
		t.Fatal("non-owner caller should not view private formula")
	}

	ctx, _ = gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("gateway_caller_id", int64(7))
	if !canViewStrategyFormula(ctx, privateStrategy) {
		t.Fatal("owner should view formula")
	}
}
