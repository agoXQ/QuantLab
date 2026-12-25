package logic

import (
	"context"

	stratErr "github.com/agoXQ/QuantLab/app/strategy/domain/errors"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type DeleteStrategyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteStrategyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteStrategyLogic {
	return &DeleteStrategyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeleteStrategyLogic) DeleteStrategy(in *pb.DeleteStrategyRequest) (*pb.DeleteStrategyResponse, error) {
	if err := l.svcCtx.StrategySvc.Delete(l.ctx, in.StrategyId, userIDFromContext(l.ctx)); err != nil {
		return nil, archiveError(err)
	}
	return &pb.DeleteStrategyResponse{}, nil
}

func archiveError(err error) error {
	switch err {
	case stratErr.ErrInUse:
		return status.Error(codes.AlreadyExists, stratErr.ErrInUse.Message)
	case stratErr.ErrArchiving:
		return status.Error(codes.AlreadyExists, stratErr.ErrArchiving.Message)
	case stratErr.ErrNotOwner:
		return status.Error(codes.PermissionDenied, "仅作者可删除")
	case stratErr.ErrStrategyNotFound:
		return status.Error(codes.NotFound, "策略不存在")
	case stratErr.ErrReferenceUnavailable:
		return status.Error(codes.Unavailable, stratErr.ErrReferenceUnavailable.Message)
	default:
		return status.Error(codes.Internal, "归档失败")
	}
}
