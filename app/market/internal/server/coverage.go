package server

import (
	"context"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/pb"
)

func (s *MarketDataServiceServer) CheckResearchCoverage(ctx context.Context, q *pb.CoverageRequest) (*pb.CoverageResult, error) {
	return postgres.CheckResearchCoverage(ctx, s.svcCtx.DB, q)
}
