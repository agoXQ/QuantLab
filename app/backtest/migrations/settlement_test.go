package migrations

import (
	"database/sql"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"os"
	"strings"
	"testing"
)

func TestSettlementOutbox(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("isolated PG required")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	name := "settle_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec("CREATE SCHEMA " + name)
	defer exec("DROP SCHEMA " + name + " CASCADE")
	exec("set search_path to " + name)
	exec(Schema())
	exec(Schema())
	exec("insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status) values(7,'x','{}',100,current_date,current_date,'RUNNING')")
	exec("insert into backtest_dispatch(job_id,input_digest,coverage,generation)values(1,'a','b',3)")
	exec("insert into backtest_command_receipt values(gen_random_uuid(),7,'x',1,'QUEUED','','backtest_run',now())")
	exec("update backtest_job set status='FAILED',error_message='INPUT_SNAPSHOT_CHANGED' where id=1")
	var present bool
	if e = db.QueryRow("select to_regclass('backtest_terminal') is not null").Scan(&present); e != nil {
		t.Fatal(e)
	}
	if !present {
		t.Fatal("terminal transition did not publish a durable outbox")
	}
	var n int
	if e = db.QueryRow("select count(*) from backtest_terminal where job_id=1 and owner_id=7 and generation=3 and cause='INPUT_SNAPSHOT_CHANGED' and started").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

func TestSettlementRoute(t *testing.T) {
	b, e := os.ReadFile("../../../deploy/production/mcp/internal.conf")
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), "location = /backtest.BacktestService/SettleResearch { grpc_pass grpc://127.0.0.1:8092; }") {
		t.Fatal("settlement not reachable via private ingress")
	}
	b, e = os.ReadFile("../../mcp/interfaces/transport/compute.go")
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(b), "创建即消耗") || strings.Contains(string(b), "不退还已用额度") {
		t.Fatal("stale settlement instructions")
	}
}
