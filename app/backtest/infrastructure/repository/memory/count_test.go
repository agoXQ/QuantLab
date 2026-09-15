package memory

import (
	"context"
	"testing"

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
