package server

import (
	"context"
	"github.com/agoXQ/QuantLab/app/strategy/internal/logic"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
)

func (s *StrategyServiceServer) CommitPrivateVersion(ctx context.Context, in *pb.PrivateCommand) (*pb.CommandResult, error) {
	return logic.Private(ctx, s.svcCtx.DB, in)
}
func (s *StrategyServiceServer) GetCommandResult(ctx context.Context, in *pb.CommandQuery) (*pb.CommandResult, error) {
	return logic.Private(ctx, s.svcCtx.DB, in)
}
