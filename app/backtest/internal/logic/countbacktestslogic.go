package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CountBacktestsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCountBacktestsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CountBacktestsLogic {
	return &CountBacktestsLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// CountBacktests reports completed backtests, preserving the profile
// counter's existing meaning while sourcing the value from job rows.
func (l *CountBacktestsLogic) CountBacktests(in *pb.CountBacktestsRequest) (*pb.CountBacktestsResponse, error) {
	if in.GetUserId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}
	count, err := l.svcCtx.BacktestSvc.Count(l.ctx, backtest.ListJobsQuery{
		UserID: in.GetUserId(),
		Status: valueobject.JobStatusCompleted,
	})
	if err != nil {
		return nil, err
	}
	return &pb.CountBacktestsResponse{Count: count}, nil
}
