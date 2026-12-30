package svc

import "testing"

func TestIndexEvidenceBoundary(t *testing.T) {
	tx, err := phaseDB(t).Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	exec := func(q string) {
		t.Helper()
		if _, e := tx.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	phaseTables(exec)
	exec(`update market_ingest.daily_revision set visible_at='2025-02-10 07:00:01+00' where id=402;
 update market_ingest.daily_revision_row set object_code='399006.SZ' where revision_id=402;
 create schema bao_history_v1;
 create table bao_history_v1.latest(id bigint,symbol text,trade_date date,is_index bool,bar jsonb,verdict text,evidence jsonb);
 insert into bao_history_v1.latest values(1,'sz.399006','2025-02-10',true,'[0,0,0,50]','INDEX_MATCH','{"reference":{"revision_ids":{"index_daily":402},"index_daily":{"close":50}}}')`)
	check := func(t *testing.T, research, ready, paired bool) {
		t.Helper()
		j := phaseJob("MAINZSHQ(0,0)", "prices", "408", "2025-02-10")
		j.Config.ResearchIndex = research
		_, why, e := legacySnapshot(t.Context(), tx, j, "none")
		if e != nil || (why == "") != ready {
			t.Fatalf("expected ready=%v got %s %v", ready, why, e)
		}
		if ready && (len(j.Config.ReplayData.IndexEvidence) > 0) != paired {
			t.Fatal("wrong proof source")
		}
	}
	check(t, false, false, false)
	check(t, true, true, true)
	for _, mutation := range []string{
		"update market_ingest.daily_revision set withdrawn=true where id=402",
		"update market_ingest.daily_revision set revision_scope='partial' where id=402",
		"update bao_history_v1.latest set evidence=jsonb_set(evidence,'{reference,revision_ids,index_daily}','401')",
		"update bao_history_v1.latest set bar='[0,0,0,51]'",
		"insert into bao_history_v1.latest select 2,symbol,trade_date,is_index,bar,verdict,evidence from bao_history_v1.latest",
	} {
		t.Run(mutation[:6], func(t *testing.T) {
			exec("savepoint isolated")
			defer exec("rollback to isolated")
			exec(mutation)
			check(t, true, false, false)
		})
	}
	exec("update market_ingest.daily_revision set visible_at='2025-02-10 07:00:00+00' where id=402")
	check(t, false, true, false)
	check(t, true, true, false)
}
