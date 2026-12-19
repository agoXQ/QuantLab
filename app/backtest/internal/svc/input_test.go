package svc

import (
	"context"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"strings"
	"testing"
)

func TestFrozenIdentityFailsClosed(t *testing.T) {
	j := &job.BacktestJob{Config: job.Config{SnapshotID: "sha256:missing", SnapshotFormat: 2}}
	err := VerifyCoverage(nil, "none")(context.Background(), j)
	if err == nil || !strings.Contains(err.Error(), "INPUT_SNAPSHOT_UNAVAILABLE") {
		t.Fatalf("v2 fell through to live verification: %v", err)
	}
}
