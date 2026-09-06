package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type UnlikeContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUnlikeContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnlikeContentLogic {
	return &UnlikeContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UnlikeContentLogic) UnlikeContent(in *pb.UnlikeContentRequest) (*pb.UnlikeContentResponse, error) {
	if err := l.svcCtx.CommunitySvc.UnlikeContent(l.ctx, userIDFromContext(l.ctx), in.ContentId); err != nil {
		return nil, rpcError(err)
	}
	return &pb.UnlikeContentResponse{}, nil
}
