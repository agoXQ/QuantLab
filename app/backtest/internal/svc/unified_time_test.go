package svc

import (
	"context"
	"testing"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/formula/research"
)

func TestUnifiedTime(t *testing.T) {
	db := phaseDB(t)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	run := func(q string) {
		t.Helper()
		if _, e := tx.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	phaseTables(run)
	run(`update market_ingest.daily_revision set visible_at=(trade_date+time '23:59:59.999999') at time zone 'Asia/Shanghai' where dataset='index_daily';
 update market_ingest.daily_revision set visible_at=visible_at+interval '1 microsecond' where id=392;
 create schema bao_history_v1;
 create table bao_history_v1.latest(id bigint,trade_date date,is_index boolean,symbol text,verdict text,bar jsonb,evidence jsonb);
 insert into bao_history_v1.latest values(1,'2025-02-09',true,'sh.000300','INDEX_MATCH','[0,0,0,49]','{"reference":{"revision_ids":{"index_daily":392},"index_daily":{"close":49}}}')`)
	for _, research := range []bool{false, true} {
		j := phaseJob("INDEX_CLOSE('000300')", "prices", "408", "2025-02-10")
		j.Config.ResearchIndex = research
		j.Range.Start = j.Range.End.AddDate(0, 0, -3)
		r, why, e := prepareV7Evidence(t.Context(), tx, j, "none")
		if e != nil || why == "" || r.Ready || j.Config.ReplayData != nil {
			t.Errorf("middle gap accepted research=%v reason=%s %v", research, why, e)
		}
		out := map[string]any{}
		r.AddTo(out)
		if len(r.Windows) != 3 || r.Windows[0].End != "2025-02-08" || r.Windows[2].Start != "2025-02-10" || out["first_gap"] != "2025-02-09" || out["first_usable"] != "2025-02-07" {
			t.Errorf("missing segment evidence: %v %v", out["first_gap"], out["first_usable"])
		}
	}
	j := phaseJob("MA(INDEX_CLOSE('000300'),2)", "prices", "408", "2025-02-10")
	if _, why, e := prepareV7Evidence(t.Context(), tx, j, "none"); e != nil || why != "REFERENCE_WARMUP_GAP" {
		t.Fatalf("late warmup %s %v", why, e)
	}
	for _, tc := range []struct{ change, why string }{
		{"withdrawn=true", "REFERENCE_WITHDRAWN_GAP"},
		{"revision_scope='partial'", "REFERENCE_PARTIAL_GAP"},
	} {
		run("savepoint change")
		run("update market_ingest.daily_revision set " + tc.change + " where id=402")
		j := phaseJob("INDEX_CLOSE('000300')", "prices", "408", "2025-02-10")
		if _, why, e := prepareV7Evidence(t.Context(), tx, j, "none"); e != nil || why != tc.why {
			t.Errorf("%s: %s %v", tc.change, why, e)
		}
		run("rollback to change")
	}
	run("update market_ingest.daily_revision set withdrawn=true where id=395")
	fields := phaseJob("FINANCE(1)", "prices", "408", "2025-02-10")
	fields.Range.Start = fields.Range.End.AddDate(0, 0, -2)
	if report, why, e := prepareV7Evidence(t.Context(), tx, fields, "none"); e != nil || why == "" || len(report.Windows) != 3 || report.Windows[1].Start != "2025-02-09" {
		t.Fatalf("field windows %s %v %v", why, e, report.Windows)
	}
	for _, delta := range []string{"0", "-1"} {
		run("update market_ingest.daily_revision set visible_at='2025-02-09 15:59:59.999999+00'::timestamptz+interval '" + delta + " microsecond' where id=392")
		j := phaseJob("INDEX_CLOSE('000300')", "prices", "408", "2025-02-09")
		if _, why, e := prepareV7Evidence(t.Context(), tx, j, "none"); why != "" || e != nil {
			t.Fatal(why, e)
		}
	}
}

// Only tests for previously signed research evidence may opt into reconstruction.
func legacySnapshot(ctx context.Context, db snapshotReader, j *job.BacktestJob, adjustment string, sources ...library.IndicatorSource) (research.Report, string, error) {
	return snapshotPolicy(research.AnalyzeLegacyThrough).prepareSnapshot(ctx, db, j, adjustment, true, sources...)
}

// Archived fixtures exercise the loaders, not admission for new requests.
var prepareV7Evidence = snapshotPolicy(research.AnalyzeV7Through).prepare
