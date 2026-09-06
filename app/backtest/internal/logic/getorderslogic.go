package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetOrdersLogic {
	return &GetOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetOrders returns the canonical order stream for a job.
func (l *GetOrdersLogic) GetOrders(in *pb.GetOrdersRequest) (*pb.GetOrdersResponse, error) {
	if _, err := ensureJobOwner(l.ctx, l.svcCtx.BacktestSvc, in.JobId); err != nil {
		return nil, err
	}
	orders, err := l.svcCtx.BacktestSvc.GetOrders(l.ctx, in.JobId)
	if err != nil {
		return nil, err
	}
	pbOrders := make([]*pb.Order, 0, len(orders))
	for _, o := range orders {
		if o == nil {
			continue
		}
		var filledAt int64
		if o.FilledAt != nil && !o.FilledAt.IsZero() {
			filledAt = o.FilledAt.Unix()
		}
		var submittedAt int64
		if !o.SubmittedAt.IsZero() {
			submittedAt = o.SubmittedAt.Unix()
		}
		pbOrders = append(pbOrders, &pb.Order{
			Id:          o.ID,
			JobId:       o.JobID,
			StockCode:   o.StockCode,
			Side:        string(o.Side),
			Quantity:    o.Quantity,
			LimitPrice:  o.LimitPrice,
			Status:      string(o.Status),
			Reason:      o.Reason,
			SubmittedAt: submittedAt,
			FilledAt:    filledAt,
			FilledPrice: o.FilledPrice,
			FilledQty:   o.FilledQty,
		})
	}
	return &pb.GetOrdersResponse{Orders: pbOrders}, nil
}
