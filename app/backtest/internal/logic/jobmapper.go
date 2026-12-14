package logic

import (
	"context"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func ensureJobOwner(ctx context.Context, svc backtest.Service, jobID int64) (*backtestjob.BacktestJob, error) {
	job, err := svc.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	callerID := userIDFromContext(ctx)
	if callerID <= 0 {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated")
	}
	if job.UserID != callerID {
		return nil, status.Error(codes.PermissionDenied, "permission denied")
	}
	return job, nil
}

// jobToProto maps a domain BacktestJob to the proto projection. Shared
// by GetBacktest and ListBacktests so the two views never drift apart.
func jobToProto(job *backtestjob.BacktestJob) *pb.BacktestJob {
	var finishedAt int64
	if job.FinishedAt != nil {
		finishedAt = job.FinishedAt.Unix()
	}
	var replay *pb.ReplayMigration
	if m := job.ReplayMigration; m != nil {
		replay = &pb.ReplayMigration{SourceJobId: m.SourceJobID, TargetJobId: m.TargetJobID, Status: m.Status, Reason: m.Reason}
	}
	return &pb.BacktestJob{
		ReplayMigration:   replay,
		Id:                job.ID,
		StrategyId:        job.StrategyID,
		VersionId:         job.VersionID,
		UserId:            job.UserID,
		Status:            string(job.Status),
		StartDate:         job.Range.Start.Format("2006-01-02"),
		EndDate:           job.Range.End.Format("2006-01-02"),
		Benchmark:         job.Benchmark,
		InitialCapital:    job.InitialCapital,
		CreatedAt:         job.CreatedAt.Unix(),
		FinishedAt:        finishedAt,
		Name:              job.Name,
		Formula:           job.Formula,
		FormulaProfile:    job.FormulaProfile,
		DailySnapshotId:   job.DailySnapshotID,
		AccountSnapshotId: job.AccountSnapshotID,
		Progress:          job.Progress,
		ErrorMessage:      job.ErrorMessage,
	}
}
