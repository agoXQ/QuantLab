package server

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/internal/logic"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
)

func (s *BacktestServiceServer) HideBacktest(ctx context.Context, in *pb.HideBacktestRequest) (*pb.HideBacktestResponse, error) {
	return &pb.HideBacktestResponse{}, logic.Hide(ctx, s.svcCtx.BacktestSvc, in.GetJobId())
}
