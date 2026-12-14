package logic

import (
	"context"
	"errors"
	stratErr "github.com/agoXQ/QuantLab/app/strategy/domain/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	appStrategy "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type PublishStrategyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPublishStrategyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PublishStrategyLogic {
	return &PublishStrategyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// PublishStrategy hands the request to the application service so the
// HTTP and gRPC surfaces share state-transition rules.
func (l *PublishStrategyLogic) PublishStrategy(in *pb.PublishStrategyRequest) (*pb.PublishStrategyResponse, error) {
	if _, err := l.svcCtx.StrategySvc.Publish(l.ctx, appStrategy.PublishRequest{
		StrategyID: in.StrategyId,
		CallerID:   userIDFromContext(l.ctx),
		VersionID:  in.VersionId,
	}); err != nil {
		if errors.Is(err, stratErr.ErrInvalidVersion) {
			return nil, status.Error(codes.InvalidArgument, "版本已变化，请重新核对后发布")
		}
		return nil, err
	}
	return &pb.PublishStrategyResponse{}, nil
}
