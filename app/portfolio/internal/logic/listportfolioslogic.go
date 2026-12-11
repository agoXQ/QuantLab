package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/portfolio/internal/svc"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListPortfoliosLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPortfoliosLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPortfoliosLogic {
	return &ListPortfoliosLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPortfoliosLogic) ListPortfolios(in *pb.ListPortfoliosRequest) (*pb.ListPortfoliosResponse, error) {
	return (portfolioStore{l.svcCtx.DB}).list(l.ctx, in)
}
