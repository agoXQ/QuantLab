package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	domainErr "github.com/agoXQ/QuantLab/app/market/domain/errors"
	mappers "github.com/agoXQ/QuantLab/app/market/interfaces/grpc"
	"github.com/agoXQ/QuantLab/app/market/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
)

type ListSecuritiesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListSecuritiesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListSecuritiesLogic {
	return &ListSecuritiesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListSecuritiesLogic) ListSecurities(in *pb.ListSecuritiesRequest) (*pb.ListSecuritiesResponse, error) {
	q := mappers.ListQueryFromPB(in)
	if q.Pagination != nil && in.Cursor != nil {
		return nil, domainErr.ErrInvalidPage
	}
	res, err := l.svcCtx.MarketService.ListSecurities(l.ctx, q)
	if err != nil {
		return nil, err
	}
	if p := q.Pagination; p != nil {
		return &pb.ListSecuritiesResponse{
			Securities: mappers.SecuritiesToPB(res.Items),
			Pagination: &common.PageResponse{Page: p.Page, PageSize: p.Size, Total: res.Total},
		}, nil
	}
	return &pb.ListSecuritiesResponse{
		Securities: mappers.SecuritiesToPB(res.Items),
		Cursor:     mappers.CursorPB(res.NextCursor, res.HasMore),
	}, nil
}
