package svc

import (
	"testing"
	"time"

	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
)

func TestAdmissionEndOfDay(t *testing.T) {
	db := phaseDB(t)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	run := func(s string) {
		if _, e := tx.Exec(s); e != nil {
			t.Fatal(e)
		}
	}
	phaseTables(run)
	run(`update market_ingest.daily_revision set dataset='bao_index_close',visible_at=(trade_date+time '23:59:59.999999') at time zone 'Asia/Shanghai' where dataset='index_daily';
 update market_ingest.daily_revision_row set payload=jsonb_build_object('close',payload->'close') where revision_id in (select id from market_ingest.daily_revision where dataset='bao_index_close');
 insert into market_ingest.daily_revision_row select id,'000001.SH','{"close":3000}'::jsonb from market_ingest.daily_revision where dataset='bao_index_close';`)
	end, _ := time.Parse(time.DateOnly, "2025-02-10")
	for _, exact := range []time.Time{end, end.Add(7 * time.Hour)} {
		gaps := map[string]string{}
		_, err := loadIndex(domain.WithDailyCutoff(t.Context(), exact), tx, 408, "000300.SH", "2025-02-10", "2025-02-10", 0, gaps, false, false)
		if err != nil || len(gaps) != 1 {
			t.Error("explicit cutoff ignored", exact, gaps, err)
		}
	}
	for _, f := range []string{"INDEX_CLOSE('000300')", "MAINZSHQ(1,0)", "INDEXA()"} {
		j := phaseJob(f, "prices", "408", "2025-02-10")
		_, why, e := prepareV7Evidence(t.Context(), tx, j, "none")
		if e != nil || (why == "") != (f != "INDEXA()") {
			t.Errorf("%s: %s %v", f, why, e)
		}
	}
	run(`insert into market_ingest.daily_revision(id,dataset,trade_date,visible_at)
 values (409,'index_daily','2025-02-10','2025-02-10 07:00+00');
 insert into market_ingest.daily_revision_row values (409,'000300.SH','{"close":9001}'),(409,'000001.SH','{"close":9002}')`)
	for _, expr := range []string{"MAINZSHQ(1,0)", "INDEX_CLOSE('000300')"} {
		for _, id := range []string{"408", "409"} {
			j := phaseJob(expr, "prices", id, "2025-02-10")
			_, why, e := prepareV7Evidence(t.Context(), tx, j, "none")
			if e != nil || (why == "") != (id == "408") {
				t.Errorf("conflict vs frozen %s %s %s %v", expr, id, why, e)
			}
		}
	}
}

func TestAdmissionVersion(t *testing.T) {
	db := phaseDB(t)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	phaseTables(func(s string) {
		if _, e := tx.Exec(s); e != nil {
			t.Fatal(e)
		}
	})
	j := phaseJob("INDEX_CLOSE('000300')", "prices", "408", "2025-02-10")
	a, why, e := prepareV7Evidence(t.Context(), tx, j, "none")
	if e != nil || why != "" {
		t.Fatal(why, e)
	}
	b, why, e := legacySnapshot(t.Context(), tx, j, "none")
	if e != nil || why != "" {
		t.Fatal(why, e)
	}
	if a.Digest == b.Digest || a.Version == b.Version {
		t.Fatal("legacy and day-end digest collide")
	}
}

func TestDeferredBeforeFreeze(t *testing.T) {
	for _, expr := range []string{"FINANCE(1)", "STKNAME()", "MAINZSHQ(1,0)", "INBLOCK('GN.储能')", "TOTALHQINFO(6)"} {
		j := phaseJob(expr, "prices", "408", "2025-02-10")
		r, why, e := PrepareSnapshot(t.Context(), nil, j, "none")
		if e != nil || why != "DEPENDENCY_UNVERIFIED" || r.Ready || len(r.Issues) == 0 || r.Issues[0].Detail == "" || j.Config.ReplayData != nil {
			t.Error(expr, r, why, e)
		}
	}
}

func TestThreeDayWithdrawal(t *testing.T) {
	db := phaseDB(t)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	run := func(s string) {
		if _, e := tx.Exec(s); e != nil {
			t.Fatal(e)
		}
	}
	phaseTables(run)
	run("update security set listing_date='2025-01-01'")
	next := func() {
		j := phaseJob("MA(SECURITY('300750.SZ',CLOSE),3)", "prices", "408", "2025-02-10")
		j.Range.Start = j.Range.End.AddDate(0, 0, -5)
		r, why, e := PrepareSnapshot(t.Context(), tx, j, "none")
		if e != nil || why != "" || !r.Ready {
			t.Fatal(why, e, r)
		}
	}
	next()
	run("delete from market_bar where trade_date='2025-02-06'")
	j := phaseJob("MA(SECURITY('300750.SZ',CLOSE),3)", "prices", "408", "2025-02-10")
	j.Range.Start = j.Range.End.AddDate(0, 0, -5)
	r, why, e := PrepareSnapshot(t.Context(), tx, j, "none")
	if e != nil || why == "" || r.Ready || j.Config.ReplayData != nil || len(r.Windows) != 3 || r.Windows[1].Start != "2025-02-06" || r.Windows[1].End != "2025-02-08" || r.Windows[0].Reason != "" || r.Windows[2].Reason != "" || len(r.Issues) == 0 || r.Issues[0].Detail == "" {
		t.Fatal(why, e, r)
	}
}
