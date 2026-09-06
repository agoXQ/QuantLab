package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListUserContentsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListUserContentsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListUserContentsLogic {
	return &ListUserContentsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListUserContentsLogic) ListUserContents(in *pb.ListUserContentsRequest) (*pb.ListUserContentsResponse, error) {
	result, err := l.svcCtx.CommunitySvc.ListUserContents(l.ctx, in.UserId, pageRequest(in.Cursor, in.Limit))
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.ListUserContentsResponse{Contents: contentsToProto(result.Contents), Cursor: cursorToProto(result.Cursor)}, nil
}
