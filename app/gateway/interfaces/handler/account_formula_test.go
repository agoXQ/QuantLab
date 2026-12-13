package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

type accountRouteClient struct {
	pb.AccountFormulaServiceClient
	callers []string
}

func (s *accountRouteClient) Get(ctx context.Context, _ *emptypb.Empty, _ ...grpc.CallOption) (*pb.AccountFormulaSnapshot, error) {
	return s.record(ctx, nil), nil
}

func (s *accountRouteClient) Replace(ctx context.Context, req *pb.AccountFormulaData, _ ...grpc.CallOption) (*pb.AccountFormulaSnapshot, error) {
	return s.record(ctx, req), nil
}

func (s *accountRouteClient) Revoke(ctx context.Context, _ *emptypb.Empty, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	s.record(ctx, nil)
	return &emptypb.Empty{}, nil
}

func (s *accountRouteClient) record(ctx context.Context, data *pb.AccountFormulaData) *pb.AccountFormulaSnapshot {
	md, _ := metadata.FromOutgoingContext(ctx)
	s.callers = append(s.callers, md.Get("x-user-id")...)
	return &pb.AccountFormulaSnapshot{AccountSnapshotId: "12", Data: data}
}

func TestAccountFormulaRoutesUseAuthenticatedCaller(t *testing.T) {
	client := new(accountRouteClient)
	for _, tc := range []struct {
		method, body string
		signedIn     bool
		status       int
	}{
		{http.MethodGet, "", false, 401},
		{http.MethodPut, `{"owner_id":999}`, true, 400},
		{http.MethodPut, `{"markers":{"600001.SH":"甲"}}`, true, 200},
		{http.MethodGet, "", true, 200},
		{http.MethodDelete, "", true, 200},
	} {
		// Auth middleware normally sets this from a verified bearer token.
		router := gin.New()
		router.Use(func(c *gin.Context) {
			if tc.signedIn {
				c.Set("gateway_caller_id", int64(71))
			}
		})
		NewHandler(&svc.ServiceContext{AccountFormula: client}).registerAccountFormula(router.Group("/api/v1"))
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, "/api/v1/watchlist/formula-data?owner_id=999", strings.NewReader(tc.body))
		req.Header.Set("X-User-Id", "999")
		router.ServeHTTP(w, req)
		if w.Code != tc.status || (tc.signedIn && w.Header().Get("Cache-Control") != "private, no-store") {
			t.Fatalf("%s: HTTP %d %s", tc.method, w.Code, w.Body)
		}
	}
	if !slices.Equal(client.callers, []string{"71", "71", "71"}) {
		t.Fatalf("unexpected downstream identities: %v", client.callers)
	}
}
