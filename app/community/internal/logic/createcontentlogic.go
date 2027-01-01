package logic

import (
	"context"

	appCommunity "github.com/agoXQ/QuantLab/app/community/application/community"
	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateContentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateContentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateContentLogic {
	return &CreateContentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateContentLogic) CreateContent(in *pb.CreateContentRequest) (*pb.CreateContentResponse, error) {
	content, err := l.svcCtx.CommunitySvc.CreateContent(l.ctx, appCommunity.CreateContentRequest{
		AuthorID: userIDFromContext(l.ctx), ExtraJSON: in.ExtraJson,
		ContentType: in.ContentType,
		ObjectID:    in.ObjectId,
		Title:       in.Title,
		Summary:     in.Summary,
	})
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.CreateContentResponse{ContentId: content.ID}, nil
}
