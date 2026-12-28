//go:build integration && replaybench && (darwin || linux)

package tests

import (
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"testing"
)

func TestHistoryObservationParity(t *testing.T) {
	var original app.HistoryTrace
	for round := 0; round < 2; round++ {
		got := runRecomputation(t, 32)
		record, err := app.TakeHistoryTrace(got.Job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if record.Days != 120 || record.Raw == 0 || record.Decisions == 0 || record.Orders == 0 || record.Trades != len(got.Trades) || record.Evaluations == 0 || record.ObservedNS <= 0 || record.Trace == "" || record.Signal == "" {
			t.Fatal(record)
		}
		if _, err = app.TakeHistoryTrace(got.Job.ID); err == nil {
			t.Fatal("duplicate observation")
		}
		t.Logf("trace=%+v", record)
		record.ObservedNS = 0
		if round == 0 {
			original = record
		} else if original != record {
			t.Fatalf("nondeterministic trace: %+v %+v", original, record)
		}
	}
}
