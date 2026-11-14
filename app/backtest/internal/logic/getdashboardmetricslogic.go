package logic

import (
	"context"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GetDashboardMetricsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetDashboardMetricsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetDashboardMetricsLogic {
	return &GetDashboardMetricsLogic{ctx: ctx, svcCtx: svcCtx}
}

func (l *GetDashboardMetricsLogic) GetDashboardMetrics(in *pb.GetDashboardMetricsRequest) (*pb.GetDashboardMetricsResponse, error) {
	if in == nil || in.ActiveSinceUnix <= 0 || in.TodayStartUnix <= in.ActiveSinceUnix || in.TomorrowStartUnix <= in.TodayStartUnix {
		return nil, status.Error(codes.InvalidArgument, "invalid dashboard time window")
	}
	if l.svcCtx == nil || l.svcCtx.DashboardMetrics == nil {
		return nil, status.Error(codes.Unavailable, "dashboard metrics repository unavailable")
	}
	active, today, err := l.svcCtx.DashboardMetrics.DashboardMetrics(l.ctx,
		time.Unix(in.ActiveSinceUnix, 0), time.Unix(in.TodayStartUnix, 0), time.Unix(in.TomorrowStartUnix, 0))
	if err != nil {
		return nil, err
	}
	return &pb.GetDashboardMetricsResponse{ActiveStrategies: active, TodayBacktests: today}, nil
}
