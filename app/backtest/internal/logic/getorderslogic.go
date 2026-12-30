package logic

import (
	"context"
	"strconv"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
	// Both repositories return the committed stream in (submitted_at, id)
	// order. Zero limit preserves the unpaged internal RPC for old readers.
	start := 0
	if raw := in.GetCursor().GetNextCursor(); raw != "" {
		start, err = strconv.Atoi(raw)
		if err != nil || start < 0 || start > len(orders) {
			return nil, status.Error(codes.InvalidArgument, "invalid order cursor")
		}
	}
	orders = orders[start:]
	var cursor *common.Cursor
	if limit := int(in.Limit); limit > 0 && len(orders) > limit {
		orders = orders[:limit]
		cursor = &common.Cursor{HasMore: true, NextCursor: strconv.Itoa(start + limit)}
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
		var detail *pb.Settlement
		if x := o.Settlement; x != nil {
			detail = &pb.Settlement{
				AvailableBefore: x.AvailableBefore, AvailableAfter: x.AvailableAfter,
				BudgetBefore: x.BudgetBefore, BudgetAfter: x.BudgetAfter,
				Version:        x.Version,
				Sequence:       int64(x.Sequence),
				Intent:         x.Intent,
				CashBefore:     x.CashBefore,
				CashAfter:      x.CashAfter,
				SharesBefore:   x.SharesBefore,
				SharesAfter:    x.SharesAfter,
				SellableBefore: x.SellableBefore,
				SellableAfter:  x.SellableAfter,
				SlotsBefore:    int64(x.SlotsBefore),
				SlotsAfter:     int64(x.SlotsAfter),
				Gross:          x.Gross,
				Commission:     x.Commission,
				StampDuty:      x.StampDuty,
				Slippage:       x.Slippage,
			}
		}
		pbOrders = append(pbOrders, &pb.Order{Settlement: detail,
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
	return &pb.GetOrdersResponse{Orders: pbOrders, Cursor: cursor}, nil
}
