package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"

	"github.com/zeromicro/go-zero/core/logx"
)

type RetryBacktestLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRetryBacktestLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RetryBacktestLogic {
	return &RetryBacktestLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RetryBacktest resets a failed/cancelled job and enqueues it again.
func (l *RetryBacktestLogic) RetryBacktest(in *pb.RetryBacktestRequest) (*pb.RetryBacktestResponse, error) {
	if _, err := ensureJobOwner(l.ctx, l.svcCtx.BacktestSvc, in.JobId); err != nil {
		return nil, err
	}
	job, err := l.svcCtx.BacktestSvc.Retry(l.ctx, in.JobId)
	if err != nil {
		return nil, formulaprofile.RPCError(err)
	}
	return &pb.RetryBacktestResponse{Job: jobToProto(job)}, nil
}
