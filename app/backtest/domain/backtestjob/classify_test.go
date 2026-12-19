package backtestjob

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"testing"
)

func TestFailureBoundary(t *testing.T) {
	j := &BacktestJob{}
	j.Phase("PRE_RUN_VERIFICATION")
	for _, x := range []struct {
		err  error
		want string
	}{
		{errors.New("WORKER_LEASE_EXPIRED: secret"), "WORKER_LEASE_EXPIRED"},
		{errors.New("INPUT_INTEGRITY_FAILED: secret"), "INPUT_INTEGRITY_FAILED"},
		{errors.New("RESULT_PERSIST_FAILED: secret"), "RESULT_PERSIST_FAILED"},
		{errors.New("FORMULA_RUNTIME_ERROR: secret"), "FORMULA_RUNTIME_ERROR"},
		{fmt.Errorf("verify: %w", errors.New("MARKET_DATA_READ_FAILED: secret")), "MARKET_DATA_READ_FAILED"},
		{fmt.Errorf("load: %w", driver.ErrBadConn), "DATABASE_UNAVAILABLE"},
		{errors.New("research reference snapshot unavailable"), "INPUT_SNAPSHOT_CHANGED"},
		{errors.New("research adjustment unavailable"), "INPUT_SNAPSHOT_UNAVAILABLE"},
	} {
		if got := j.FailureCode(x.err); got != x.want {
			t.Errorf("%s want %s", got, x.want)
		}
	}
}
