package server

import (
	"context"
	"github.com/agoXQ/QuantLab/app/strategy/internal/logic"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
)

func (s *StrategyServiceServer) PreviewVersion(ctx context.Context, in *pb.PreviewVersionRequest) (*pb.PreviewVersionResponse, error) {
	return logic.PreviewVersion(ctx, s.svcCtx, in)
}
