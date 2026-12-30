package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetExplanationsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetExplanationsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetExplanationsLogic {
	return &GetExplanationsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetExplanations returns the day-by-day decision log for a job.
func (l *GetExplanationsLogic) GetExplanations(in *pb.GetExplanationsRequest) (*pb.GetExplanationsResponse, error) {
	if _, err := ensureJobOwner(l.ctx, l.svcCtx.BacktestSvc, in.JobId); err != nil {
		return nil, err
	}
	logs, err := l.svcCtx.BacktestSvc.GetExplanations(l.ctx, in.JobId, int(in.Limit))
	if err != nil {
		return nil, err
	}
	out := make([]*pb.BacktestExplanation, 0, len(logs))
	for _, log := range logs {
		out = append(out, mapExplanation(log))
	}
	return &pb.GetExplanationsResponse{Items: out}, nil
}

func mapExplanation(log explain.DailyLog) *pb.BacktestExplanation {
	return &pb.BacktestExplanation{
		JobId:             log.JobID,
		TradeDate:         log.TradeDate.Format("2006-01-02"),
		UniverseSize:      int32(log.UniverseSize),
		Evaluated:         log.Evaluated,
		ExecutionMode:     log.ExecutionMode,
		RebalanceReason:   log.RebalanceReason,
		BuySignals:        mapExplanationSignals(log.BuySignals),
		SellSignals:       mapExplanationSignals(log.SellSignals),
		RankingSignals:    mapExplanationSignals(log.RankingSignals),
		SubmittedOrders:   mapExplanationOrders(log.SubmittedOrders),
		MatchedOrders:     mapExplanationOrders(log.MatchedOrders),
		Trades:            mapExplanationTrades(log.Trades),
		PortfolioSnapshot: mapExplanationPortfolio(log.PortfolioSnapshot),
	}
}

func mapExplanationSignals(signals []explain.Signal) []*pb.ExplanationSignal {
	out := make([]*pb.ExplanationSignal, 0, len(signals))
	for _, sig := range signals {
		out = append(out, &pb.ExplanationSignal{
			StockCode: sig.StockCode,
			Action:    sig.Action,
			Score:     sig.Score,
			Reason:    sig.Reason,
		})
	}
	return out
}

func mapExplanationOrders(orders []explain.OrderEvent) []*pb.ExplanationOrder {
	out := make([]*pb.ExplanationOrder, 0, len(orders))
	for _, ord := range orders {
		out = append(out, &pb.ExplanationOrder{OrderId: ord.OrderID, FilledQty: ord.FilledQty,
			StockCode: ord.StockCode,
			Side:      ord.Side,
			Quantity:  ord.Quantity,
			Price:     ord.Price,
			Status:    ord.Status,
			Reason:    ord.Reason,
		})
	}
	return out
}

func mapExplanationTrades(trades []explain.TradeEvent) []*pb.ExplanationTrade {
	out := make([]*pb.ExplanationTrade, 0, len(trades))
	for _, tr := range trades {
		out = append(out, &pb.ExplanationTrade{
			StockCode:  tr.StockCode,
			Side:       tr.Side,
			Quantity:   tr.Quantity,
			Price:      tr.Price,
			Commission: tr.Commission,
		})
	}
	return out
}

func mapExplanationPortfolio(port explain.PortfolioState) *pb.ExplanationPortfolio {
	return &pb.ExplanationPortfolio{
		Cash:          port.Cash,
		MarketValue:   port.MarketValue,
		TotalAsset:    port.TotalAsset,
		PositionCount: int32(port.PositionCount),
	}
}
