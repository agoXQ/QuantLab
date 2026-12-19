package logic

import (
	"context"
	"github.com/agoXQ/QuantLab/app/backtest/domain/analysis"
	"github.com/agoXQ/QuantLab/app/backtest/internal/reportview"

	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetReportLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetReportLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetReportLogic {
	return &GetReportLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetReport returns the performance report for a finished job.
func (l *GetReportLogic) GetReport(in *pb.GetReportRequest) (*pb.GetReportResponse, error) {
	job, err := ensureJobOwner(l.ctx, l.svcCtx.BacktestSvc, in.JobId)
	if err != nil {
		return nil, err
	}
	rep, err := l.svcCtx.BacktestSvc.GetReport(l.ctx, in.JobId)
	if err != nil {
		return nil, err
	}
	if rep == nil {
		return &pb.GetReportResponse{}, nil
	}
	curve := make([]*pb.EquityPoint, 0, len(rep.EquityCurve))
	for _, point := range rep.EquityCurve {
		curve = append(curve, &pb.EquityPoint{
			TradeDate:  point.TradeDate.Format("2006-01-02"),
			TotalAsset: point.TotalAsset,
			Drawdown:   point.Drawdown,
			Return:     point.Return,
		})
	}
	v, years, reason := analysis.Compound(job.Range.Start, job.Range.End, job.InitialCapital, rep)
	a, _ := reportview.Research(l.ctx, l.svcCtx.DB, job, rep)["attribution"].(map[string]any)
	cycles := map[string]float64{}
	for _, k := range []string{"cycle_win_rate", "mean_win", "mean_loss", "payoff_ratio", "profit_factor", "closed_cycles", "winning_cycles", "sell_count", "profitable_sells"} {
		switch n := a[k].(type) {
		case int:
			cycles[k] = float64(n)
		case float64:
			cycles[k] = n
		}
	}
	return &pb.GetReportResponse{
		Report: &pb.PerformanceReport{
			JobId: rep.JobID, Cagr: v, Years: years, CagrReason: reason, CycleMetrics: cycles,
			AnnualReturn: rep.AnnualReturn,
			TotalReturn:  rep.TotalReturn,
			SharpeRatio:  rep.SharpeRatio,
			MaxDrawdown:  rep.MaxDrawdown,
			WinRate:      rep.WinRate,
			Volatility:   rep.Volatility,
			EquityCurve:  curve,
		},
	}, nil
}
