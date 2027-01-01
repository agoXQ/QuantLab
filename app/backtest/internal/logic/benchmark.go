package logic

import (
	"context"
	"math"

	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GetBenchmark derives all parameters from the authenticated job. Nothing
// from the current market view is persisted back into its report.
func GetBenchmark(ctx context.Context, sc *svc.ServiceContext, in *pb.GetBenchmarkRequest) (*pb.GetBenchmarkResponse, error) {
	id := in.GetJobId()
	if id <= 0 || id > 1<<53-1 {
		return nil, status.Error(codes.InvalidArgument, "invalid job id")
	}
	job, err := ensureJobOwner(ctx, sc.BacktestSvc, id)
	if err != nil {
		return nil, err
	}
	if job.ID != id {
		return nil, status.Error(codes.PermissionDenied, "permission denied")
	}
	out := &pb.GetBenchmarkResponse{JobId: id, StrategyId: job.StrategyID, VersionId: job.VersionID}
	if job.Benchmark == "000300" || job.Benchmark == "000300.SH" {
		out.Code = "000300.SH"
	}
	if job.InitialCapital > 0 && !math.IsInf(job.InitialCapital, 0) {
		out.InitialCapital = job.InitialCapital
	}
	switch {
	case job.Status != valueobject.JobStatusCompleted:
		out.Status = "not_ready"
	case out.InitialCapital == 0:
		out.Status = "invalid_capital"
	case out.Code == "":
		out.Status = "unsupported"
	case job.Range.Start.IsZero() || job.Range.End.Before(job.Range.Start):
		out.Status = "no_data"
	default:
		if sc.BenchmarkPrices == nil {
			return nil, status.Error(codes.Unavailable, "指数行情暂不可用")
		}
		rows, err := sc.BenchmarkPrices.Closes(ctx, job.Range.Start, job.Range.End)
		if err != nil {
			if ctx.Err() != nil {
				return nil, status.FromContextError(ctx.Err()).Err()
			}
			return nil, status.Error(codes.Unavailable, "指数行情暂不可用")
		}
		out.Status = "no_data"
		for _, p := range rows {
			if p.Close > 0 && !math.IsInf(p.Close, 0) {
				out.Status = "ok"
				out.Points = append(out.Points, &pb.BenchmarkPoint{TradeDate: p.Date, Close: p.Close})
			}
		}
	}
	return out, nil
}
