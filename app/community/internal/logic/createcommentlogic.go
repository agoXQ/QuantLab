package logic

import (
	"context"

	appCommunity "github.com/agoXQ/QuantLab/app/community/application/community"
	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateCommentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateCommentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateCommentLogic {
	return &CreateCommentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateCommentLogic) CreateComment(in *pb.CreateCommentRequest) (*pb.CreateCommentResponse, error) {
	comment, err := l.svcCtx.CommunitySvc.CreateComment(l.ctx, appCommunity.CreateCommentRequest{
		UserID:    userIDFromContext(l.ctx),
		ContentID: in.ContentId,
		ParentID:  in.ParentId,
		Body:      in.Body,
	})
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.CreateCommentResponse{CommentId: comment.ID}, nil
}
