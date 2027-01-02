package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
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
	if b := job.Config.BacktestExclusion; b != nil {
		detail.BacktestExclusion = &pb.BacktestExclusion{
			Version: int32(b.Version), CandidateCount: int32(b.CandidateCount), CandidateDigest: b.CandidateDigest,
			ExcludedCount: int32(len(b.Excluded)), ExcludedSymbols: b.Excluded, CheckedPoolCount: int32(b.CandidateCount - len(b.Excluded)),
		}
		if len(b.Excluded) > 0 {
			detail.BacktestExclusion.Warning = backtestjob.ExclusionWarning
		}
	}
	detail.Scheduling = Scheduling(l.ctx, l.svcCtx.DB, job.UserID, []int64{job.ID})[job.ID]
	projectQuota(l.ctx, l.svcCtx.DB, job.UserID, []*pb.BacktestJob{detail})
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
