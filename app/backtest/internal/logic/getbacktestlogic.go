package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetBacktestLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetBacktestLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetBacktestLogic {
	return &GetBacktestLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetBacktest returns the job aggregate and its config.
func (l *GetBacktestLogic) GetBacktest(in *pb.GetBacktestRequest) (*pb.GetBacktestResponse, error) {
	job, err := ensureJobOwner(l.ctx, l.svcCtx.BacktestSvc, in.JobId)
	if err != nil {
		return nil, err
	}
	detail := jobToProto(job)
	if l.svcCtx.DB != nil {
		if err := l.svcCtx.DB.QueryRowContext(l.ctx, "SELECT EXISTS(SELECT FROM backtest_dispatch WHERE job_id=$1)", job.ID).Scan(&detail.McpCharged); err != nil {
			return nil, err
		}
	}
	return &pb.GetBacktestResponse{
		Job: detail,
		Config: &pb.BacktestConfig{
			TradingPlan: job.Config.TradingPlan.Clone(), DecisionPolicy: writeDecision(job.Config.DecisionPolicy), JobId: job.ID,
			CommissionRate:   job.Config.CommissionRate,
			SlippageRate:     job.Config.SlippageRate,
			TaxRate:          job.Config.StampDutyRate,
			RebalancePeriod:  string(job.Config.RebalanceFrequency),
			MaxPositionCount: int32(job.Config.MaxPositionCount),
			ExecutionMode:    string(job.Config.ExecutionMode),
		},
	}, nil
}
