package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/portfolio/internal/svc"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type PublishPortfolioLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPublishPortfolioLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PublishPortfolioLogic {
	return &PublishPortfolioLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *PublishPortfolioLogic) PublishPortfolio(in *pb.PublishPortfolioRequest) (*pb.PublishPortfolioResponse, error) {
	if in.ExpectedVersion > 0 {
		return &pb.PublishPortfolioResponse{}, (portfolioStore{l.svcCtx.DB}).publishVersion(l.ctx, l.svcCtx.Available, in.PortfolioId, in.ExpectedVersion)
	}
	err := (portfolioStore{l.svcCtx.DB}).publish(l.ctx, l.svcCtx.Available, in.PortfolioId)
	if err != nil {
		return nil, err
	}
	return &pb.PublishPortfolioResponse{}, nil
}
