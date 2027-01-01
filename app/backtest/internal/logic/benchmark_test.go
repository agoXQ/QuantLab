package logic

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type benchmarkJobs struct {
	backtest.Service
	job *backtestjob.BacktestJob
}

func (j *benchmarkJobs) Get(context.Context, int64) (*backtestjob.BacktestJob, error) {
	return j.job, nil
}

type benchmarkPrices struct {
	calls int
	rows  []backtest.BenchmarkClose
}

func (p *benchmarkPrices) Closes(ctx context.Context, start, end time.Time) ([]backtest.BenchmarkClose, error) {
	p.calls++
	if start.Day() != 1 || end.Day() != 2 {
		return nil, context.DeadlineExceeded
	}
	return p.rows, ctx.Err()
}
func TestTrendService(t *testing.T) {
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	job := &backtestjob.BacktestJob{ID: 269, UserID: 7, VersionID: 24, StrategyID: 7, Benchmark: "000300", InitialCapital: 1000000, Range: valueobject.DateRange{Start: start, End: start.AddDate(0, 0, 1)}, Status: valueobject.JobStatusCompleted}
	jobs := &benchmarkJobs{job: job}
	prices := &benchmarkPrices{}
	sc := &svc.ServiceContext{BacktestSvc: jobs, BenchmarkPrices: prices}
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "7"))
	check := func(c context.Context, code codes.Code, want string, calls int) {
		t.Helper()
		prices.calls = 0
		out, err := GetBenchmark(c, sc, &pb.GetBenchmarkRequest{JobId: 269})
		if status.Code(err) != code || out.GetStatus() != want || prices.calls != calls {
			t.Fatalf("got %v %v, calls=%d", out, err, prices.calls)
		}
		if want == "ok" && (out.Code != "000300.SH" || len(out.Points) != 1 || out.VersionId != 24) {
			t.Fatal(out)
		}
	}
	check(context.Background(), codes.Unauthenticated, "", 0)
	for _, id := range []int64{0, 8} {
		job.UserID = id
		check(ctx, codes.PermissionDenied, "", 0)
	}
	job.UserID = 7
	jobs.job = nil
	check(ctx, codes.PermissionDenied, "", 0)
	jobs.job = job
	job.Status = valueobject.JobStatusRunning
	check(ctx, codes.OK, "not_ready", 0)
	job.Status = valueobject.JobStatusCompleted
	job.Benchmark = "000001.SH"
	check(ctx, codes.OK, "unsupported", 0)
	job.Benchmark = "000300.SH"
	job.InitialCapital = math.NaN()
	check(ctx, codes.OK, "invalid_capital", 0)
	job.InitialCapital = 1000000
	check(ctx, codes.OK, "no_data", 1)
	prices.rows = []backtest.BenchmarkClose{{Date: "2020-01-01", Close: 4000}, {Date: "2020-01-02", Close: math.Inf(1)}}
	check(ctx, codes.OK, "ok", 1)
	timeout, cancel := context.WithTimeout(ctx, -time.Second)
	defer cancel()
	check(timeout, codes.DeadlineExceeded, "", 1)
	sc.BenchmarkPrices = nil
	check(ctx, codes.Unavailable, "", 0)
}
