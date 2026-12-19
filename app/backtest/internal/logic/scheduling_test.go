package logic

import (
	"database/sql"
	_ "github.com/lib/pq"
	"os"
	"testing"
	"time"
)

func TestQueueProjection(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("requires isolated pg")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	run := func(q string) {
		if _, e := db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	run(`create temp table backtest_job as select id,id as user_id,'QUEUED'::text status,now()-interval '301s' created_at,NULL::timestamptz started_at,'{}'::jsonb config from generate_series(1,2) id;
 create temp table backtest_dispatch as select id job_id,created_at,created_at due from backtest_job`)
	get := func() int64 {
		data := Scheduling(t.Context(), db, 2, []int64{1, 2})
		if len(data) != 1 || data[2] == nil || !data[2].Delayed || data[2].QueuedMs < 301000 || data[2].EstimatedFinishAt != "" || data[2].SampledAt == "" {
			t.Fatalf("queue %v", data)
		}
		return data[2].QueuePosition
	}
	if get() != 2 {
		t.Fatal("not second")
	}
	run("update backtest_job set status='CANCELLED' where id=1")
	if get() != 1 {
		t.Fatal("not first")
	}
	run("update backtest_dispatch set created_at=now()-interval '300 seconds'")
	sample := Scheduling(t.Context(), db, 2, []int64{2})[2]
	if sample == nil || sample.Delayed {
		t.Error("marked delayed at 300 whole seconds")
	}
}

func TestQueueEstimate(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("requires isolated pg")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`CREATE TEMP TABLE backtest_job AS SELECT id,7 user_id,case when id<=5 then 'COMPLETED' else 'QUEUED' end status,now()-interval '5s' created_at,NULL::timestamptz started_at,'{}'::jsonb config,ARRAY['A'] universe,current_date start_date,current_date end_date from generate_series(1,9) id;
 CREATE TEMP TABLE backtest_dispatch AS SELECT id job_id,'v' engine_version,created_at,created_at due FROM backtest_job;
 CREATE TEMP TABLE backtest_outcome AS SELECT id job_id,now() finished,status,'{"execution":60}'::jsonb durations FROM backtest_job WHERE id<=5;
 CREATE TEMP TABLE backtest_worker_health AS SELECT 3 configured,0 active,now() seen`)
	if e != nil {
		t.Fatal(e)
	}
	s := Scheduling(t.Context(), db, 7, []int64{9})[9]
	if s == nil || s.EstimatedFinishAt == "" {
		t.Fatalf("missing estimate: %v", s)
	}
	start, _ := time.Parse(time.RFC3339Nano, s.SampledAt)
	end, _ := time.Parse(time.RFC3339Nano, s.EstimatedFinishAt)
	if end.Sub(start) != 2*time.Minute {
		t.Fatal(s)
	}
}
