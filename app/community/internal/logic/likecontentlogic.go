package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type LikeContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewLikeContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LikeContentLogic {
	return &LikeContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *LikeContentLogic) LikeContent(in *pb.LikeContentRequest) (*pb.LikeContentResponse, error) {
	if err := l.svcCtx.CommunitySvc.LikeContent(l.ctx, userIDFromContext(l.ctx), in.ContentId); err != nil {
		return nil, rpcError(err)
	}
	return &pb.LikeContentResponse{}, nil
}
