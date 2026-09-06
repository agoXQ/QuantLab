package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPositionsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPositionsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPositionsLogic {
	return &GetPositionsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPositions returns the portfolio snapshots for a job. Each snapshot
// contains per-stock position data; the proto Position is a flat
// projection of the latest snapshot's holdings.
func (l *GetPositionsLogic) GetPositions(in *pb.GetPositionsRequest) (*pb.GetPositionsResponse, error) {
	if _, err := ensureJobOwner(l.ctx, l.svcCtx.BacktestSvc, in.JobId); err != nil {
		return nil, err
	}
	snapshots, err := l.svcCtx.BacktestSvc.GetSnapshots(l.ctx, in.JobId)
	if err != nil {
		return nil, err
	}

	var positions []*pb.Position
	if in.TradeDate != "" {
		for _, snap := range snapshots {
			if snap.TradeDate.Format("2006-01-02") == in.TradeDate {
				positions = appendSnapshotPositions(positions, in.JobId, snap)
				break
			}
		}
		return &pb.GetPositionsResponse{Positions: positions}, nil
	}

	for i := len(snapshots) - 1; i >= 0; i-- {
		if len(snapshots[i].Positions) == 0 {
			continue
		}
		positions = appendSnapshotPositions(positions, in.JobId, snapshots[i])
		break
	}

	return &pb.GetPositionsResponse{Positions: positions}, nil
}

func appendSnapshotPositions(positions []*pb.Position, jobID int64, snap portfolio.Snapshot) []*pb.Position {
	for _, h := range snap.Positions {
		positions = append(positions, &pb.Position{
			JobId:       jobID,
			StockCode:   h.StockCode,
			Quantity:    h.Quantity,
			CostPrice:   h.CostPrice,
			MarketPrice: h.MarketPrice,
			MarketValue: h.MarketValue,
			TradeDate:   snap.TradeDate.Format("2006-01-02"),
		})
	}
	return positions
}
