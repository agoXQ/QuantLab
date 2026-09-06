package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type UnfavoriteContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUnfavoriteContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnfavoriteContentLogic {
	return &UnfavoriteContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UnfavoriteContentLogic) UnfavoriteContent(in *pb.UnfavoriteContentRequest) (*pb.UnfavoriteContentResponse, error) {
	if err := l.svcCtx.CommunitySvc.UnfavoriteContent(l.ctx, userIDFromContext(l.ctx), in.ContentId); err != nil {
		return nil, rpcError(err)
	}
	return &pb.UnfavoriteContentResponse{}, nil
}
