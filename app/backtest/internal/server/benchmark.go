package server

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/internal/logic"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
)

func (s *BacktestServiceServer) GetBenchmark(ctx context.Context, in *pb.GetBenchmarkRequest) (*pb.GetBenchmarkResponse, error) {
	return logic.GetBenchmark(ctx, s.svcCtx, in)
}
