package logic

import (
	"context"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	pgrepo "github.com/agoXQ/QuantLab/app/ranking/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/ranking/internal/svc"
	"github.com/agoXQ/QuantLab/app/ranking/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetTrainingRankingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetTrainingRankingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetTrainingRankingLogic {
	return &GetTrainingRankingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetTrainingRankingLogic) GetTrainingRanking(in *pb.GetTrainingRankingRequest) (*pb.GetTrainingRankingResponse, error) {
	if l.svcCtx.Repository == nil {
		return &pb.GetTrainingRankingResponse{Items: []*pb.TrainingRankingItem{}, Cursor: &commonpb.Cursor{}}, nil
	}
	items, cursor, err := l.svcCtx.Repository.ListTraining(l.ctx, pgrepo.TrainingListQuery{
		Type:   in.GetType(),
		Period: in.GetPeriod(),
		Limit:  in.GetLimit(),
		Cursor: cursorValue(in.GetCursor()),
	})
	if err != nil {
		return nil, err
	}
	return &pb.GetTrainingRankingResponse{Items: items, Cursor: cursor}, nil
}
