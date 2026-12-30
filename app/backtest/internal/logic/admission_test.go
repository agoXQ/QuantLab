package logic

import (
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	"strings"
	"testing"
	"time"
)

func TestDirectDeferred(t *testing.T) {
	jobs := mem.NewJobRepository()
	s := app.NewService(app.Dependencies{Jobs: jobs, Clock: time.Now})
	req := app.CreateBacktestRequest{UserID: 7, Formula: "C>0", FormulaProfile: "tdx_daily_v1", Universe: []string{"000001"}, InitialCapital: 100000, Range: valueobject.DateRange{Start: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), End: time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC)}}
	req.Config = job.DefaultConfig()
	req.Config.SellRule = "FINANCE(1)>0"
	_, err := s.Create(t.Context(), req)
	n, _ := jobs.Count(t.Context(), job.ListQuery{})
	if err == nil || !strings.Contains(err.Error(), "FINANCE") || n != 0 {
		t.Fatal(err, n)
	}
}
