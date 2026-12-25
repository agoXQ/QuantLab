package memory

import (
	"context"
	"testing"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func TestDeletionTerminalOnly(t *testing.T) {
	r := NewJobRepository()
	var h backtestjob.Repository = r
	ctx := context.Background()
	for _, state := range []string{"FAILED", "CANCELLED", "COMPLETED", "RUNNING", "QUEUED", "CREATED", "UNKNOWN"} {
		j := &backtestjob.BacktestJob{UserID: 7, Status: valueobject.JobStatus(state)}
		if err := r.Create(ctx, j); err != nil {
			t.Fatal(err)
		}
		if err := h.Hide(ctx, j.ID, 8); err == nil {
			t.Fatal("non-owner allowed")
		}
		for i := 0; i < 2; i++ {
			err := h.Hide(ctx, j.ID, 7)
			if (err == nil) != j.Status.IsTerminal() {
				t.Fatalf("hide %s: %v", state, err)
			}
		}
		got, err := r.Get(ctx, j.ID)
		if err != nil || got.Status != j.Status {
			t.Fatal("job modified")
		}

	}
}

func TestDeletionPagination(t *testing.T) {
	ctx := context.Background()
	r := NewJobRepository()
	for i := 0; i < 21; i++ {
		if err := r.Create(ctx, &backtestjob.BacktestJob{UserID: 7, Status: "COMPLETED"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Hide(ctx, 21, 7); err != nil {
		t.Fatal(err)
	}
	q := backtestjob.ListQuery{UserID: 7, VisibleOnly: true, Limit: 20}
	rows, err := r.List(ctx, q)
	if err != nil || len(rows) != 20 || rows[0].ID != 20 || rows[19].ID != 1 {
		t.Fatal(rows, err)
	}
	if n, err := r.Count(ctx, q); err != nil || n != 20 {
		t.Fatal(n, err)
	}
	q.VisibleOnly = false
	if n, err := r.Count(ctx, q); err != nil || n != 21 {
		t.Fatal(n, err)
	}
}
