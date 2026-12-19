package postgres

import (
	"database/sql"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"os"
	"strings"
	"testing"
)

func TestRecoveryAfterDisconnect(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("requires PG")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QL_BACKTEST_DIAGNOSTICS_DIR", dir)
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(q string) {
		t.Helper()
		if _, e := db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	name := "recovery_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec("create schema " + name)
	defer exec("drop schema " + name + " cascade")
	exec("set search_path to " + name)
	exec(migrations.Schema())
	offline, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	if e = offline.Close(); e != nil {
		t.Fatal(e)
	}
	repo := NewJobRepository(offline)
	for n := int64(1); n <= 4; n++ {
		exec(`insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status)values(7,'secret','{}',100,current_date,current_date,'RUNNING');
 insert into backtest_dispatch(job_id,input_digest,coverage,generation,lease_until)select max(id),'a','b',2,now()+interval '5 minutes' from backtest_job`)
		j := &job.BacktestJob{ID: n, Generation: 2, Status: "FAILED", ErrorMessage: "secret", Formula: "secret"}
		j.Phase("POST_RUN_VERIFICATION")
		j.Config.Execution.Code = "DATABASE_UNAVAILABLE"
		if e := repo.Update(t.Context(), j); e == nil {
			t.Fatal("expected disconnected write")
		}
	}
	files, e := os.ReadDir(dir)
	if e != nil || len(files) != 4 {
		t.Fatal("missing durable fallback", len(files), e)
	}
	for _, f := range files {
		b, e := os.ReadFile(dir + "/" + f.Name())
		info, _ := f.Info()
		if e != nil || strings.Contains(string(b), "secret") || info.Mode().Perm()&0077 != 0 {
			t.Fatal("unsafe fallback")
		}
	}
	exec("update backtest_job set status='COMPLETED' where id=2;update backtest_job set status='CANCELLED' where id=3;update backtest_dispatch set generation=3 where job_id=4")
	for range 2 {
		if _, e := NewJobRepository(db).NextDelivery(t.Context()); e != nil {
			t.Fatal(e)
		}
	}
	var states, code string
	if e := db.QueryRow("select string_agg(status,',' order by id),max(config->'execution'->>'error_code') from backtest_job").Scan(&states, &code); e != nil || states != "FAILED,COMPLETED,CANCELLED,RUNNING" || code != "DATABASE_UNAVAILABLE" {
		t.Fatal(states, code, e)
	}
}
