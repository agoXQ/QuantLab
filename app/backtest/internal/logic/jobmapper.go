package logic

import (
	"context"
	"errors"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func ensureJobOwner(ctx context.Context, svc backtest.Service, jobID int64) (*backtestjob.BacktestJob, error) {
	callerID := userIDFromContext(ctx)
	if callerID <= 0 {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated")
	}
	job, err := svc.Get(ctx, jobID)
	if err != nil && !errors.Is(err, bterr.ErrJobNotFound) {
		return nil, err
	}
	if job == nil || job.UserID != callerID {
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
	d := backtestjob.Project(string(job.Status), job.Progress, job.Config.Execution)
	msg := job.ErrorMessage
	if d.Code != "" {
		msg = d.Code
	}
	if d.Code == backtestjob.DelistedHolding {
		msg = "持仓证券已退市，回测已停止。请调整股票池或回测区间后重新预检。"
	}
	return &pb.BacktestJob{FilterMode: job.Config.FilterMode, FilterStart: job.Config.FilterStart, SettlementVersion: job.Config.SettlementVersion, MaxPositionCount: int32(job.Config.MaxPositionCount),
		Differences: PublicDifferences(d.Code, job.Config.Execution),
		ErrorCode:   d.Code, Stage: d.Stage, Retryable: d.Retry, RequiresNewPreview: d.Preview, DiagnosticId: d.ID, QuotaStatus: d.Quota, StageElapsedMs: d.Elapsed,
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
		Progress:          d.Progress,
		ErrorMessage:      msg,
	}
}

func PublicDifferences(code string, x *backtestjob.Execution) []*pb.InputDifference {
	if x == nil || code != "INPUT_SNAPSHOT_CHANGED" && code != "INPUT_INTEGRITY_FAILED" {
		return nil
	}
	var out []*pb.InputDifference
	for _, d := range x.Differences {
		if d.Valid() {
			out = append(out, &pb.InputDifference{Field: d.Field, Start: d.Start, End: d.End, Expected: d.Expected, Actual: d.Actual, Count: d.Count})
		}
		if len(out) == 8 {
			break
		}
	}
	return out
}
