package handler

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	marketpb "github.com/agoXQ/QuantLab/app/market/pb"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

type signalProfileStrategy struct {
	*strategyViewClient
	version *strategypb.StrategyVersion
}

func (s signalProfileStrategy) GetVersion(context.Context, *strategypb.GetVersionRequest, ...grpc.CallOption) (*strategypb.GetVersionResponse, error) {
	return &strategypb.GetVersionResponse{Version: s.version}, nil
}

type signalProfileMarket struct {
	marketpb.MarketResearchServiceClient
	saves int
}

func (s *signalProfileMarket) SaveSignals(context.Context, *marketpb.DashboardSignalBatchRequest, ...grpc.CallOption) (*structpb.Struct, error) {
	s.saves++
	return structpb.NewStruct(map[string]any{"created": true})
}

func TestSaveSignalsChecksTheStoredFormulaProfile(t *testing.T) {
	expression := "LONGCROSS(C,O,2)"
	for _, tc := range []struct {
		name, profile, submittedHashInput string
		want                              int
	}{
		{"default", "", "tdx_daily_v1\x00" + expression, 200},
		{"daily", "tdx_daily_v1", "tdx_daily_v1\x00" + expression, 200},
		{"wrong profile", "tdx_daily_v1", expression, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			market := new(signalProfileMarket)
			strategy := signalProfileStrategy{
				strategyViewClient: &strategyViewClient{strategy: &strategypb.Strategy{Id: 7, AuthorId: 71}},
				version:            &strategypb.StrategyVersion{Id: 12, StrategyId: 7, FormulaText: expression, FormulaProfile: tc.profile},
			}
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", int64(71)) })
			NewHandler(&svc.ServiceContext{Strategy: strategy, MarketResearch: market}).registerMarketResearch(r.Group("/api/v1"))
			body, _ := json.Marshal(map[string]any{
				"version_id": 12, "trade_date": "2026-12-11", "data_version": "fixture",
				"formula_hash": fmt.Sprintf("%x", sha256.Sum256([]byte(tc.submittedHashInput))),
			})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/strategies/7/signals", strings.NewReader(string(body))))
			if w.Code != tc.want || (market.saves == 1) != (tc.want == 200) {
				t.Fatalf("HTTP %d with %d saves, want HTTP %d: %s", w.Code, market.saves, tc.want, w.Body)
			}
		})
	}
}
