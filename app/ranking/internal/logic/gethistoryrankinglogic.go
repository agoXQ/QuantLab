package logic

import (
	"context"

	pgrepo "github.com/agoXQ/QuantLab/app/ranking/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/ranking/internal/svc"
	"github.com/agoXQ/QuantLab/app/ranking/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetHistoryRankingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetHistoryRankingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetHistoryRankingLogic {
	return &GetHistoryRankingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetHistoryRankingLogic) GetHistoryRanking(in *pb.GetHistoryRankingRequest) (*pb.GetHistoryRankingResponse, error) {
	if l.svcCtx.Repository == nil {
		return &pb.GetHistoryRankingResponse{History: []*pb.HistoryPoint{}}, nil
	}
	history, err := l.svcCtx.Repository.History(l.ctx, pgrepo.HistoryQuery{
		StrategyID: in.GetStrategyId(),
		Type:       in.GetType(),
		StartTime:  in.GetStartTime(),
		EndTime:    in.GetEndTime(),
	})
	if err != nil {
		return nil, err
	}

	return &pb.GetHistoryRankingResponse{History: history}, nil
}
