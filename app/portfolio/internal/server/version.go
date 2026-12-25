package server

import (
	"context"
	"github.com/agoXQ/QuantLab/app/portfolio/internal/logic"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"
)

func (s *PortfolioServiceServer) SaveVersion(ctx context.Context, in *pb.VersionPlan) (*pb.VersionPlan, error) {
	return logic.SaveVersion(ctx, s.svcCtx.DB, s.svcCtx.Available, in)
}

func (s *PortfolioServiceServer) ReadVersion(ctx context.Context, in *pb.VersionKey) (*pb.VersionPlan, error) {
	return logic.ReadVersion(ctx, s.svcCtx.DB, in)
}
