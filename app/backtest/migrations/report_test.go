package migrations

import (
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

func TestLargeSettlementReport(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("isolated PostgreSQL")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	run := func(stmt string) {
		t.Helper()
		if _, e := tx.Exec(stmt); e != nil {
			t.Fatal(e)
		}
	}
	schema := "returns_" + uuid.NewString()[:8]
	run("create schema " + schema + ";set local search_path to " + schema)
	run(initial)
	run(`insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status) values(7,'C','{}',1000000,current_date,current_date,'COMPLETED');
 insert into backtest_report(job_id,start_date,end_date,initial_capital,final_asset,total_return,annual_return,volatility,sharpe_ratio,max_drawdown,win_rate)
 values(1,current_date,current_date,1000000,900000,-0.123456,-0.002345,0,0,0,0)`)
	run(Schema())
	run(Schema())
	var preserved bool
	if e := tx.QueryRow("select total_return=-0.123456 and annual_return=-0.002345 from backtest_report where job_id=1").Scan(&preserved); e != nil || !preserved {
		t.Fatal(e, preserved)
	}
	run("update backtest_report set total_return=444692.064622382,annual_return=71605.36759414713 where job_id=1")
	if e := tx.QueryRow("select total_return=444692.064622 and annual_return=71605.367594 from backtest_report where job_id=1").Scan(&preserved); e != nil || !preserved {
		t.Fatal(e, preserved)
	}
}
