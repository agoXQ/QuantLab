package svc

import (
	"slices"
	"strings"
	"testing"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
)

func TestFlagOrdinaryCreate(t *testing.T) {
	db := phaseDB(t)
	if _, e := db.Exec(`create temp table security(stock_code text, delisting_date date,backtest_excluded boolean);
 insert into security values('000792','2026-12-21',true),('600000',null,false)`); e != nil {
		t.Fatal(e)
	}
	j := phaseJob("C>0", "prices", "", "2026-12-21")
	j.Universe = []string{"000792", "600000"}
	if e := pinDirect(t.Context(), db, j); e != nil || !slices.Equal(j.Universe, []string{"600000"}) || j.Config.Sessions != nil {
		t.Fatal("direct pool", j.Universe, e)
	}
	j.Universe = []string{"000792"}
	if e := pinDirect(t.Context(), db, j); e == nil || !strings.Contains(e.Error(), AllExcluded) {
		t.Fatal("empty", e)
	}
	if _, e := db.Exec("update security set backtest_excluded=false"); e != nil {
		t.Fatal(e)
	}
	j.Universe = []string{"000792", "600000"}
	if e := pinDirect(t.Context(), db, j); e != nil || len(j.Universe) != 2 || len(j.Config.BacktestExclusion.Excluded) != 0 {
		t.Fatal("released", e)
	}
}
func TestFlagRestore(t *testing.T) {
	j := &job.BacktestJob{Universe: []string{"000001", "000002", "000792"}}
	j.ApplyBacktestExclusions(map[string]bool{"000792": true})
	j.Universe = j.Universe[:1]
	j.Config.Sample = &job.SampleSelection{Excluded: []string{"000002"}}
	p := OriginalPool(j)
	if !slices.Equal(p, []string{"000001", "000002"}) {
		t.Fatal("manual exclusions entered coverage")
	}
	proof := j.Config.BacktestExclusion
	if restored, ok := proof.Candidates(p); !ok || !slices.Equal(restored, []string{"000001", "000002", "000792"}) {
		t.Fatal("lost original candidates")
	}
	for _, bad := range []string{"000001", "000003", ""} {
		proof.Excluded[0] = bad
		if _, ok := proof.Candidates(p); ok {
			t.Fatal("accepted modified proof", bad)
		}
	}
}
