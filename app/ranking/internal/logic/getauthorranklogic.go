package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/ranking/internal/svc"
	"github.com/agoXQ/QuantLab/app/ranking/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetAuthorRankLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetAuthorRankLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAuthorRankLogic {
	return &GetAuthorRankLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetAuthorRankLogic) GetAuthorRank(in *pb.GetAuthorRankRequest) (*pb.GetAuthorRankResponse, error) {
	if l.svcCtx.Repository == nil {
		return &pb.GetAuthorRankResponse{}, nil
	}
	rank, err := l.svcCtx.Repository.AuthorRank(l.ctx, in.GetAuthorId())
	if err != nil {
		return nil, err
	}

	return &pb.GetAuthorRankResponse{Rank: rank.Rank, AuthorScore: rank.Score}, nil
}
