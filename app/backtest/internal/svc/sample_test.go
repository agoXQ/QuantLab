package svc

import (
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"slices"
	"testing"
)

func TestSampleRejectsIncompleteEvidence(t *testing.T) {
	pool := []string{"A", "B", "C"}
	c := &market.CoverageDetails{CoverageResult: &pb.CoverageResult{Fingerprint: "f", Reason: "PRICE_GAP", Missing: 2}, MissingCodes: []string{"A", "C"}, TradableCodes: []string{"A"}}
	check := func(reason string) {
		t.Helper()
		got, s, r := FilterSample(pool, c)
		if r != reason {
			t.Fatalf("expected %q, got %q", reason, r)
		}
		if r == "" {
			j := &job.BacktestJob{Universe: got}
			j.Config.Sample = s
			if !slices.Equal(got, []string{"B"}) || !slices.Equal(OriginalPool(j), pool) {
				t.Fatal(got, s)
			}
		}
	}
	check("NO_COMPLETE_SAMPLE")
	c.TradableCodes = []string{"B"}
	check("")
	c.Missing = 1
	check("PRICE_GAP")
	c.Missing = 2
	c.MissingCodes = []string{"D"}
	check("PRICE_GAP")
	c.Reason = "CALENDAR_GAP"
	check("CALENDAR_GAP")
	c.Reason = ""
	check("INVALID_COVERAGE")
}
