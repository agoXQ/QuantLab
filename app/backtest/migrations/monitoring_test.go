package migrations

import (
	"database/sql"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"os"
	"strings"
	"testing"
)

func TestBacktestTelemetry(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("isolated PG required")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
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
	name := "ops_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec("CREATE SCHEMA " + name)
	defer exec("DROP SCHEMA " + name + " CASCADE")
	exec("set search_path to " + name)
	exec(Schema())
	exec(Schema())
	exec("insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status,started_at) values(7,'x','{}',100,current_date,current_date,'RUNNING',now())")
	exec("update backtest_job set status='FAILED',error_message='secret' where id=1")
	exec("update backtest_job set status='FAILED' where id=1")
	var present bool
	if e = db.QueryRow("select to_regclass('backtest_outcome') is not null").Scan(&present); e != nil {
		t.Fatal(e)
	}
	if !present {
		t.Fatal("no durable terminal counters")
	}
	var n int
	if e = db.QueryRow("select count(*) from backtest_outcome where job_id=1 and status='FAILED' and code='UNKNOWN'").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}
