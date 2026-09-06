package logic

import (
	"context"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	pgrepo "github.com/agoXQ/QuantLab/app/ranking/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/ranking/internal/svc"
	"github.com/agoXQ/QuantLab/app/ranking/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetRankingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetRankingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetRankingLogic {
	return &GetRankingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetRankingLogic) GetRanking(in *pb.GetRankingRequest) (*pb.GetRankingResponse, error) {
	if l.svcCtx.Repository == nil {
		return &pb.GetRankingResponse{Items: []*pb.RankingItem{}, Cursor: &commonpb.Cursor{}}, nil
	}
	items, cursor, err := l.svcCtx.Repository.List(l.ctx, pgrepo.ListQuery{
		Type:   in.GetType(),
		Period: in.GetPeriod(),
		Limit:  in.GetLimit(),
		Cursor: cursorValue(in.GetCursor()),
	})
	if err != nil {
		return nil, err
	}

	return &pb.GetRankingResponse{Items: items, Cursor: cursor}, nil
}

func cursorValue(cursor *commonpb.Cursor) string {
	if cursor == nil {
		return ""
	}
	return cursor.GetNextCursor()
}
