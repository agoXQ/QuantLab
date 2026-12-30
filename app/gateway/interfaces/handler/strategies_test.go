package handler

import (
	"context"
	"encoding/json"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"net/http"
	"net/http/httptest"
	"testing"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

type strategyViewClient struct {
	strategypb.StrategyServiceClient
	strategy    *strategypb.Strategy
	viewCount   int64
	recordCalls int
}

func TestStrategyVersionPayloadHidesFormulaForNonOwner(t *testing.T) {
	version := &strategypb.StrategyVersion{
		Id:          11,
		StrategyId:  22,
		VersionNo:   "1",
		TradingPlan: &tradingplan.Plan{Version: 2}, FormulaText: "ROE > 0",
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
	raw, _ := json.Marshal(payload["trading_plan"])
	if string(raw) != "null" || strategyVersionPayload(version, true)["trading_plan"] != version.TradingPlan {
		t.Fatal("incorrect plan visibility")
	}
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

func (c *strategyViewClient) GetStrategy(context.Context, *strategypb.GetStrategyRequest, ...grpc.CallOption) (*strategypb.GetStrategyResponse, error) {
	return &strategypb.GetStrategyResponse{Strategy: c.strategy}, nil
}

func (c *strategyViewClient) RecordStrategyView(context.Context, *strategypb.RecordStrategyViewRequest, ...grpc.CallOption) (*strategypb.RecordStrategyViewResponse, error) {
	c.recordCalls++
	c.viewCount++
	return &strategypb.RecordStrategyViewResponse{ViewCount: c.viewCount}, nil
}

func setupStrategyGateway(t *testing.T, client strategypb.StrategyServiceClient) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewHandler(&svc.ServiceContext{Strategy: client}).registerStrategies(router.Group("/api/v1"))
	return router
}

func TestStrategyGetRecordsAuthorizedPublicView(t *testing.T) {
	client := &strategyViewClient{
		strategy: &strategypb.Strategy{
			Id:         7,
			Title:      "public",
			Status:     commonpb.Status_PUBLISHED,
			Visibility: commonpb.Visibility_PUBLIC,
		},
		viewCount: 4,
	}
	router := setupStrategyGateway(t, client)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/strategies/7", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if client.recordCalls != 1 {
		t.Fatalf("record calls=%d, want 1", client.recordCalls)
	}
	var envelope struct {
		Data struct {
			Strategy struct {
				ViewCount int64 `json:"view_count"`
			} `json:"strategy"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := envelope.Data.Strategy.ViewCount; got != 5 {
		t.Fatalf("view_count=%d, want 5", got)
	}
}

func TestStrategyGetDoesNotRecordForbiddenView(t *testing.T) {
	client := &strategyViewClient{
		strategy: &strategypb.Strategy{
			Id:         7,
			AuthorId:   99,
			Title:      "private",
			Status:     commonpb.Status_DRAFT,
			Visibility: commonpb.Visibility_PRIVATE,
		},
	}
	router := setupStrategyGateway(t, client)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/strategies/7", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status=%d, want 403 body=%s", w.Code, w.Body.String())
	}
	if client.recordCalls != 0 {
		t.Fatalf("record calls=%d, want 0", client.recordCalls)
	}
}

func TestStrategyVersionPayloadIncludesCalculationProfile(t *testing.T) {
	version := &strategypb.StrategyVersion{FormulaProfile: "tdx_daily_v1"}
	if got := strategyVersionPayload(version, true)["formula_profile"]; got != "tdx_daily_v1" {
		t.Fatalf("calculation profile lost: %v", got)
	}
	version.FormulaProfile = ""
	if got := strategyVersionPayload(version, true)["formula_profile"]; got != "quantlab_v1" {
		t.Fatalf("old version did not default to QuantLab: %v", got)
	}
}

type pickerClient struct {
	strategyViewClient
	request *strategypb.ListStrategiesRequest
}

func (p *pickerClient) ListStrategies(_ context.Context, q *strategypb.ListStrategiesRequest, _ ...grpc.CallOption) (*strategypb.ListStrategiesResponse, error) {
	p.request = q
	return &strategypb.ListStrategiesResponse{}, nil
}
func TestForwardPicker(t *testing.T) {
	p := &pickerClient{}
	h := NewHandler(&svc.ServiceContext{Strategy: p})
	for _, id := range []string{"7", "8"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/strategies?purpose=forward&author_id="+id, nil)
		c.Set("gateway_caller_id", int64(7))
		p.request = nil
		h.strategyList(c)
		if id == "8" && (p.request != nil || w.Code != 403) {
			t.Error("another owner's list requested")
		}
		if id == "7" && (!p.request.GetExcludeArchived() || w.Code != 503) {
			t.Error("unfiltered page accepted")
		}
	}
}
