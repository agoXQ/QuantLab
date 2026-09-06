package backtest

import (
	"context"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domsecurity "github.com/agoXQ/QuantLab/app/backtest/domain/security"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
)

func TestCreateLoadsDefaultUniverseFromSecuritySource(t *testing.T) {
	jobs := memory.NewJobRepository()
	svc := NewService(Dependencies{
		Jobs:       jobs,
		Securities: domsecurity.StaticSource{Codes: []string{"600519", "000001", "600519"}},
		Clock:      func() time.Time { return time.Unix(1700000000, 0).UTC() },
	})

	created, err := svc.Create(context.Background(), CreateBacktestRequest{
		UserID:         1,
		Formula:        "C > MA(C, 5)",
		InitialCapital: 1_000_000,
		Range: valueobject.DateRange{
			Start: mustTestDate(t, "2024-01-01"),
			End:   mustTestDate(t, "2024-02-01"),
		},
		Config: backtestjob.DefaultConfig(),
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if got, want := created.Job.Universe, []string{"000001", "600519"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("unexpected universe: got %#v want %#v", got, want)
	}
}

func mustTestDate(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := valueobject.ParseDate(value)
	if err != nil {
		t.Fatalf("parse date %s: %v", value, err)
	}
	return parsed
}
