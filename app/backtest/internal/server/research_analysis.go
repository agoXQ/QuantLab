package server

import (
	"context"
	"github.com/agoXQ/QuantLab/app/backtest/internal/reportview"
)

func (s *BacktestServiceServer) research(ctx context.Context, x *evidence) fields {
	return reportview.Research(ctx, s.svcCtx.DB, x.j, x.report)
}
