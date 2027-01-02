package logic

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/metadata"
)

func TestJobExclusionDetail(t *testing.T) {
	j := &backtestjob.BacktestJob{ID: 123, UserID: 7, Universe: []string{"000792", "600000"}}
	sc := &svc.ServiceContext{BacktestSvc: &benchmarkJobs{job: j}}
	get := func(owner string) (string, error) {
		ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-user-id", owner))
		result, e := NewGetBacktestLogic(ctx, sc).GetBacktest(&pb.GetBacktestRequest{JobId: 123})
		if e != nil {
			return "", e
		}
		b, e := json.Marshal(result.Job)
		return string(b), e
	}
	if old, e := get("7"); e != nil || strings.Contains(old, "backtest_exclusion") {
		t.Fatal(old, e)
	}
	j.ApplyBacktestExclusions(map[string]bool{"000792": true})
	if data, e := get("7"); e != nil || !strings.Contains(data, `"backtest_exclusion":`) || !strings.Contains(data, `"excluded_symbols":["000792"]`) {
		t.Fatal("missing owner disclosure", data, e)
	}
	if data, e := get("8"); e == nil || data != "" {
		t.Fatal("other user saw job")
	}
}
