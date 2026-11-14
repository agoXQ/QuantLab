package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/user/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CountCreatorsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCountCreatorsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CountCreatorsLogic {
	return &CountCreatorsLogic{ctx: ctx, svcCtx: svcCtx}
}

func (l *CountCreatorsLogic) CountCreators(_ *pb.CountCreatorsRequest) (*pb.CountCreatorsResponse, error) {
	if l.svcCtx == nil || l.svcCtx.CreatorCounter == nil {
		return nil, status.Error(codes.Unavailable, "creator counter unavailable")
	}
	count, err := l.svcCtx.CreatorCounter.CountCreators(l.ctx)
	if err != nil {
		return nil, err
	}
	return &pb.CountCreatorsResponse{Count: count}, nil
}
