package server

import (
	"context"

	"github.com/agoXQ/QuantLab/app/portfolio/internal/logic"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"
	"github.com/agoXQ/QuantLab/pkg/researchref"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *PortfolioServiceServer) CheckStrategyReferences(ctx context.Context, in *pb.CheckStrategyReferencesRequest) (*pb.CheckStrategyReferencesResponse, error) {
	if !researchref.Local(ctx) {
		return nil, status.Error(codes.PermissionDenied, "internal only")
	}
	found, err := logic.Referenced(ctx, s.svcCtx.DB, in.GetStrategyId())
	if err != nil {
		return nil, err
	}
	return &pb.CheckStrategyReferencesResponse{Referenced: found}, nil
}
