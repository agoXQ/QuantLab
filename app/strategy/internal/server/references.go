package server

import (
	"context"

	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/researchref"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *StrategyServiceServer) GetReferenceState(ctx context.Context, in *pb.GetReferenceStateRequest) (*pb.GetReferenceStateResponse, error) {
	if !researchref.Local(ctx) {
		return nil, status.Error(codes.PermissionDenied, "internal only")
	}
	if in.GetStrategyId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "无效策略编号")
	}
	ok, err := s.svcCtx.Available(ctx, in.StrategyId)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "无法核实策略状态")
	}
	return &pb.GetReferenceStateResponse{Available: ok}, nil
}
