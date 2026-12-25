package logic

import (
	"context"
	common "github.com/agoXQ/QuantLab/api/common/v1"
	"strconv"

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
	if len(in.SummaryVersionIds) > 0 {
		a, e := l.summaries(userID, in.SummaryVersionIds, true)
		return &pb.ListBacktestsResponse{Summaries: a}, e
	}
	var before int64
	if raw := in.GetCursor().GetNextCursor(); raw != "" {
		var e error
		before, e = strconv.ParseInt(raw, 10, 64)
		if e != nil || before < 1 {
			return nil, status.Error(codes.InvalidArgument, "无效游标")
		}
	}
	limit := int(in.Limit)
	fetch := limit
	if in.IncludeSummary && limit > 0 && limit < 200 {
		fetch++
	}
	jobs, err := l.svcCtx.BacktestSvc.List(l.ctx, backtest.ListJobsQuery{
		UserID: userID, BeforeID: before, VisibleOnly: in.VisibleOnly, OwnerOnly: in.IncludeSummary || in.VisibleOnly,
		StrategyID: in.StrategyId,
		VersionID:  in.VersionId,
		Limit:      fetch,
	})
	if err != nil {
		return nil, err
	}
	more := limit > 0 && len(jobs) == fetch
	if more && fetch > limit {
		jobs = jobs[:limit]
	}
	pbJobs := make([]*pb.BacktestJob, 0, len(jobs))
	for _, job := range jobs {
		if !in.IncludeSummary || job.UserID == userID {
			pbJobs = append(pbJobs, jobToProto(job))
		}
	}
	projectQuota(l.ctx, l.svcCtx.DB, userID, pbJobs)
	var active []int64
	for _, j := range pbJobs {
		switch j.Status {
		case "CREATED", "QUEUED", "RUNNING":
			active = append(active, j.Id)
		}
	}
	samples := Scheduling(l.ctx, l.svcCtx.DB, userID, active)
	for _, j := range pbJobs {
		j.Scheduling = samples[j.Id]
	}
	out := &pb.ListBacktestsResponse{SupportedPlanVersion: 2, Jobs: pbJobs}
	if more {
		out.Cursor = &common.Cursor{HasMore: true, NextCursor: strconv.FormatInt(jobs[len(jobs)-1].ID, 10)}
	}
	if in.IncludeSummary {
		ids := make([]int64, len(jobs))
		for i, j := range jobs {
			ids[i] = j.ID
		}
		out.Summaries, err = l.summaries(userID, ids, false)
	}
	return out, err
}
