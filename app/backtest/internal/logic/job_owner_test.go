package logic

import (
	"context"
	"testing"
	"time"

	appBacktest "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	infraMemory "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestEnsureJobOwnerRequiresAuthenticatedOwner(t *testing.T) {
	svc := appBacktest.NewService(appBacktest.Dependencies{
		Jobs:  infraMemory.NewJobRepository(),
		Clock: func() time.Time { return time.Unix(1700000000, 0).UTC() },
	})

	created, err := svc.Create(context.Background(), appBacktest.CreateBacktestRequest{
		UserID:         7,
		Formula:        "ROE > 0",
		Universe:       []string{"000001"},
		InitialCapital: 100_000,
		Range: valueobject.DateRange{
			Start: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC),
			End:   time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC),
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	cases := []struct {
		name     string
		callerID string
		wantCode codes.Code
	}{
		{name: "missing caller", wantCode: codes.Unauthenticated},
		{name: "different caller", callerID: "8", wantCode: codes.PermissionDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.callerID != "" {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("x-user-id", tc.callerID))
			}
			if _, err := ensureJobOwner(ctx, svc, created.Job.ID); status.Code(err) != tc.wantCode {
				t.Fatalf("expected %s, got err=%v code=%s", tc.wantCode, err, status.Code(err))
			}
		})
	}

	ownerCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "7"))
	job, err := ensureJobOwner(ownerCtx, svc, created.Job.ID)
	if err != nil {
		t.Fatalf("owner should read job: %v", err)
	}
	if job.ID != created.Job.ID || job.UserID != 7 {
		t.Fatalf("unexpected job: %+v", job)
	}
}
