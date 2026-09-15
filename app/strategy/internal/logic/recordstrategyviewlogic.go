package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/zeromicro/go-zero/core/logx"
)

// RecordStrategyViewLogic handles the explicit external-view mutation.
type RecordStrategyViewLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRecordStrategyViewLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RecordStrategyViewLogic {
	return &RecordStrategyViewLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *RecordStrategyViewLogic) RecordStrategyView(in *pb.RecordStrategyViewRequest) (*pb.RecordStrategyViewResponse, error) {
	count, err := l.svcCtx.StrategySvc.RecordView(l.ctx, in.GetStrategyId())
	if err != nil {
		return nil, err
	}
	return &pb.RecordStrategyViewResponse{ViewCount: count}, nil
}
