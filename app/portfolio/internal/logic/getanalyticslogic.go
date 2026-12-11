package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/portfolio/internal/svc"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetAnalyticsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetAnalyticsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAnalyticsLogic {
	return &GetAnalyticsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetAnalyticsLogic) GetAnalytics(in *pb.GetAnalyticsRequest) (*pb.GetAnalyticsResponse, error) {
	_, err := (portfolioStore{l.svcCtx.DB}).get(l.ctx, in.PortfolioId)
	if err != nil {
		return nil, err
	}
	return &pb.GetAnalyticsResponse{}, nil
}
