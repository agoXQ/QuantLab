package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListCommentsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListCommentsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCommentsLogic {
	return &ListCommentsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListCommentsLogic) ListComments(in *pb.ListCommentsRequest) (*pb.ListCommentsResponse, error) {
	result, err := l.svcCtx.CommunitySvc.ListComments(l.ctx, in.ContentId, pageRequest(in.Cursor, in.Limit))
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.ListCommentsResponse{Comments: commentsToProto(result.Comments), Cursor: cursorToProto(result.Cursor)}, nil
}
