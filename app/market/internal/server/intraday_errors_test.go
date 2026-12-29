package server

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestIntradayStatus(t *testing.T) {
	for _, tc := range []struct {
		err    error
		code   codes.Code
		reason string
	}{
		{&tushare.UpstreamError{HTTPStatus: 200, Code: 40301}, codes.PermissionDenied, ""},
		{&tushare.UpstreamError{HTTPStatus: 403}, codes.PermissionDenied, ""},
		{&tushare.UpstreamError{HTTPStatus: 429}, codes.ResourceExhausted, "CHART_RATE_LIMITED"},
		{marketingest.ErrBudget, codes.ResourceExhausted, "CHART_BUDGET_EXHAUSTED"},
		{context.DeadlineExceeded, codes.DeadlineExceeded, ""},
		{errors.New("private provider details"), codes.Unavailable, ""},
	} {
		st := status.Convert(intradayStatus(tc.err, false))
		if st.Code() != tc.code || strings.Contains(st.Message(), "private") {
			t.Fatal(tc, st)
		}
		if tc.reason == "" {
			if len(st.Details()) != 0 {
				t.Fatal(tc, st.Details())
			}
			continue
		}
		if len(st.Details()) != 1 {
			t.Fatal(tc, st.Details())
		}
		info := st.Details()[0].(*errdetails.ErrorInfo)
		if info.Domain != "market.quantlab" || info.Reason != tc.reason {
			t.Fatal(tc, info)
		}
	}
}
