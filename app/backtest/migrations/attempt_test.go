package migrations

import (
	"database/sql"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"os"
	"strings"
	"testing"
)

func TestAttemptJournal(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("requires isolated pg")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	run := func(q string) {
		if _, e := tx.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	name := "diag_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	run("CREATE SCHEMA " + name + "; SET LOCAL search_path TO " + name)
	run(Schema())
	run(Schema())
	run(`insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status) values(7,'secret','{}',100,current_date,current_date,'RUNNING');
 insert into backtest_dispatch(job_id,input_digest,coverage,generation)values(1,'a','b',3);
 update backtest_job set config='{"execution":{"stage":"LOADING_DATA","sequence":3}}' where id=1;
 update backtest_job set config='{"execution":{"stage":"PRE_RUN_VERIFICATION","sequence":2}}' where id=1`)
	var exists bool
	if e = tx.QueryRow("select to_regclass('backtest_attempt') is not null").Scan(&exists); e != nil || !exists {
		t.Fatal("missing durable diagnostics")
	}
	check := func(expected string) {
		var stage string
		if e = tx.QueryRow("select execution->>'stage' from backtest_attempt where job_id=1 and generation=3").Scan(&stage); e != nil || stage != expected {
			t.Fatal(stage, e)
		}
	}
	check("LOADING_DATA")
	run(`update backtest_job set status='FAILED',config='{"execution":{"stage":"POST_RUN_VERIFICATION","sequence":4,"error_code":"MARKET_DATA_READ_FAILED"}}' where id=1`)
	check("POST_RUN_VERIFICATION")
}
