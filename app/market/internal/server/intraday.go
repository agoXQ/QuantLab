package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func (s *DashboardServer) Intraday(ctx context.Context, in *pb.DashboardSymbolRequest) (*structpb.Struct, error) {
	date := in.GetDate()
	code := strings.ToUpper(strings.TrimSpace(in.GetCode()))
	if err := s.check(date); err != nil {
		return nil, err
	}
	if date == "" || date > time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format(time.DateOnly) || normalizedStockCode(code) == "" {
		return nil, status.Error(codes.InvalidArgument, "请选择有效的股票和交易日")
	}
	raw, err := s.chart.Intraday(ctx, code, date)
	if err == nil {
		return payload(raw, nil)
	}
	return nil, intradayStatus(err, false)
}

func intradayStatus(err error, calendar bool) error {
	var upstream *tushare.UpstreamError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return status.Error(codes.NotFound, "未找到该股票在所选日期的资料")
	case errors.Is(err, marketingest.ErrBudget):
		return marketStatus(codes.ResourceExhausted, "CHART_BUDGET_EXHAUSTED", "今日行情查询额度已用完")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "行情查询超时，请稍后重试")
	case errors.As(err, &upstream):
		switch {
		case upstream.HTTPStatus == http.StatusForbidden || upstream.Code == 40301:
			return status.Error(codes.PermissionDenied, "历史行情权限不可用")
		case upstream.HTTPStatus == http.StatusTooManyRequests:
			return marketStatus(codes.ResourceExhausted, "CHART_RATE_LIMITED", "行情查询较多，请稍后重试")
		case upstream.HTTPStatus == http.StatusGatewayTimeout:
			return status.Error(codes.DeadlineExceeded, "行情查询超时，请稍后重试")
		}
	}
	// Never expose upstream responses or credentials.
	if calendar {
		return marketStatus(codes.Unavailable, "CALENDAR_UNAVAILABLE", "交易日历暂不可用")
	}
	return status.Error(codes.Unavailable, "分时行情暂时不可用")
}

func (s *DashboardServer) IntradaySessions(ctx context.Context, in *pb.IntradaySessionsRequest) (*structpb.Struct, error) {
	now := time.Now()
	to := in.GetTo()
	code := strings.ToUpper(strings.TrimSpace(in.GetCode()))
	if err := s.check(to); err != nil {
		return nil, err
	}
	if normalizedStockCode(code) == "" || !validQuoteDate(to) || to > now.In(time.FixedZone("Asia/Shanghai", 8*3600)).Format(time.DateOnly) {
		return nil, status.Error(codes.InvalidArgument, "请选择有效的股票和截止日期")
	}
	raw, err := s.chart.IntradaySessions(ctx, code, to, now)
	if err == nil {
		return payload(raw, nil)
	}
	return nil, intradayStatus(err, true)
}
