package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListBacktestsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListBacktestsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListBacktestsLogic {
	return &ListBacktestsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListBacktests returns jobs filtered by user_id. The proto response
// carries a repeated Jobs field; the cursor is passed through from the
// application layer's list result.
func (l *ListBacktestsLogic) ListBacktests(in *pb.ListBacktestsRequest) (*pb.ListBacktestsResponse, error) {
	callerID := userIDFromContext(l.ctx)
	if callerID <= 0 {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated")
	}
	userID := in.UserId
	if userID <= 0 {
		userID = callerID
	}
	if userID != callerID {
		return nil, status.Error(codes.PermissionDenied, "permission denied")
	}
	limit := int(in.Limit)
	jobs, err := l.svcCtx.BacktestSvc.List(l.ctx, backtest.ListJobsQuery{
		UserID:     userID,
		StrategyID: in.StrategyId,
		VersionID:  in.VersionId,
		Limit:      limit,
	})
	if err != nil {
		return nil, err
	}
	pbJobs := make([]*pb.BacktestJob, 0, len(jobs))
	for _, job := range jobs {
		pbJobs = append(pbJobs, jobToProto(job))
	}
	return &pb.ListBacktestsResponse{Jobs: pbJobs}, nil
}
