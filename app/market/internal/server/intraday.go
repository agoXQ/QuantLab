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
	var upstream *tushare.UpstreamError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, status.Error(codes.NotFound, "未找到该股票在所选日期的资料")
	case errors.Is(err, marketingest.ErrBudget):
		return nil, status.Error(codes.ResourceExhausted, "今日行情查询额度已用完")
	case errors.As(err, &upstream):
		switch {
		case upstream.HTTPStatus == http.StatusForbidden || upstream.Code == 40301:
			return nil, status.Error(codes.PermissionDenied, "历史分钟行情权限不可用")
		case upstream.HTTPStatus == http.StatusTooManyRequests:
			return nil, status.Error(codes.ResourceExhausted, "分时查询较多，请稍后重试")
		}
	}
	// Do not propagate upstream error bodies or provider credentials.
	return nil, status.Error(codes.Unavailable, "分时行情暂时不可用")
}
