package memory

import (
	"context"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func TestBacktestCountUsesOwnerAndStatus(t *testing.T) {
	repo := NewJobRepository()
	for _, job := range []*backtestjob.BacktestJob{
		{UserID: 7, Status: valueobject.JobStatusCompleted},
		{UserID: 7, Status: valueobject.JobStatusFailed},
		{UserID: 8, Status: valueobject.JobStatusCompleted},
	} {
		if err := repo.Create(context.Background(), job); err != nil {
			t.Fatal(err)
		}
	}
	count, err := repo.Count(context.Background(), backtestjob.ListQuery{UserID: 7, Status: valueobject.JobStatusCompleted})
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
}

func TestDashboardMetricsCountStartedJobsAndUniqueStrategies(t *testing.T) {
	ctx := context.Background()
	repo := NewJobRepository()
	today := time.Date(2026, 9, 16, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	activeSince := today.Add(-29 * 24 * time.Hour)
	tomorrow := today.AddDate(0, 0, 1)
	before := activeSince.Add(-time.Second)
	yesterday := today.Add(-time.Hour)
	now := today.Add(time.Hour)
	for _, job := range []*backtestjob.BacktestJob{
		{StrategyID: 1, StartedAt: &yesterday},
		{StrategyID: 1, StartedAt: &now},
		{StrategyID: 2, StartedAt: &now},
		{StrategyID: 0, StartedAt: &now},
		{StrategyID: 3, StartedAt: &before},
		{StrategyID: 4}, // created but never executed
	} {
		if err := repo.Create(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	active, todayCount, err := repo.DashboardMetrics(ctx, activeSince, today, tomorrow)
	if err != nil {
		t.Fatal(err)
	}
	if active != 2 || todayCount != 3 {
		t.Fatalf("active=%d today=%d, want 2 and 3", active, todayCount)
	}
}
