package server

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func marketStatus(code codes.Code, reason, message string) error {
	st := status.New(code, message)
	detail, err := st.WithDetails(&errdetails.ErrorInfo{Domain: "market.quantlab", Reason: reason})
	if err != nil {
		return st.Err()
	}
	return detail.Err()
}

func validQuoteDate(s string) bool { return validDate(s) && !strings.HasPrefix(s, "0000-") }

func validStockSeries(q marketingest.StockSeriesQuery) bool {
	if normalizedStockCode(q.Code) == "" || q.Limit < 1 || q.Limit > 240 || !validQuoteDate(q.To) ||
		(q.Period != "day" && q.Period != "week" && q.Period != "month") ||
		(q.Adjustment != "pre" && q.Adjustment != "post" && (q.Adjustment != "none" || q.Period == "day")) {
		return false
	}
	if q.Before == "" {
		return q.Version == "" && q.AnchorDate == "" && q.EffectiveTo == ""
	}
	version, err := strconv.ParseInt(q.Version, 10, 64)
	if err != nil || version < 0 || strconv.FormatInt(version, 10) != q.Version || q.AnchorDate == "" || q.EffectiveTo == "" ||
		!validQuoteDate(q.AnchorDate) || !validQuoteDate(q.EffectiveTo) || !validQuoteDate(q.Before) {
		return false
	}
	before, _ := time.Parse(time.DateOnly, q.Before)
	return (q.Period != "month" || before.Day() == 1) && (q.Period != "week" || before.Weekday() == time.Monday)
}

func (s *DashboardServer) StockSeries(ctx context.Context, in *pb.StockSeriesRequest) (*structpb.Struct, error) {
	if err := s.check(in.GetTo()); err != nil {
		return nil, err
	}
	q := marketingest.StockSeriesQuery{
		Code: strings.ToUpper(strings.TrimSpace(in.GetCode())), Period: in.GetPeriod(), Adjustment: in.GetAdjustment(), To: in.GetTo(), Limit: 60,
		Before: in.GetBefore(), Version: in.GetVersion(), EffectiveTo: in.GetEffectiveTo(), AnchorDate: in.GetAnchorDate()}
	if in != nil && in.Limit != nil {
		q.Limit = int(in.GetLimit())
	}
	if !validStockSeries(q) {
		return nil, status.Error(codes.InvalidArgument, "请选择有效的股票、周期、复权口径和分页参数")
	}
	raw, err := s.chart.StockSeries(ctx, q, time.Now())
	switch {
	case err == nil:
		return payload(raw, nil)
	case errors.Is(err, sql.ErrNoRows):
		return nil, status.Error(codes.NotFound, "未找到该股票在所选日期的资料")
	case errors.Is(err, marketingest.ErrSeriesChanged):
		return nil, marketStatus(codes.AlreadyExists, "SERIES_CHANGED", err.Error())
	case errors.Is(err, marketingest.ErrSeriesFactor):
		return nil, marketStatus(codes.FailedPrecondition, "FACTOR_UNAVAILABLE", err.Error())
	case errors.Is(err, marketingest.ErrSeriesGap):
		return nil, marketStatus(codes.FailedPrecondition, "SERIES_GAP", err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return nil, status.Error(codes.DeadlineExceeded, "行情查询超时")
	default:
		return nil, status.Error(codes.Unavailable, "行情暂时不可用")
	}
}
