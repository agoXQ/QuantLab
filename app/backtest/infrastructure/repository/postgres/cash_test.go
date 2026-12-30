package postgres

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

func TestCashOrder(t *testing.T) {
	if (&pb.Order{}).ProtoReflect().Descriptor().Fields().ByName("settlement") == nil {
		t.Error("wire drops settlement")
	}
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("isolated PostgreSQL")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	name := "cash_" + uuid.New().String()[:8]
	run := func(q string) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	run("create schema " + name)
	defer db.Exec("drop schema " + name + " cascade")
	run("set search_path to " + name)
	run(migrations.Schema())
	run(migrations.Schema())
	run("insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status) values(7,'x','{}',100,current_date,current_date,'RUNNING')")
	r := NewOrderRepository(db)
	ctx := t.Context()
	o := &order.Order{JobID: 1, StockCode: "300750", Quantity: 1000, SubmittedAt: time.Now(), Status: vo.OrderStatusPending, Side: vo.OrderSideBuy}
	if e = r.BulkInsert(ctx, []*order.Order{o}); e != nil {
		t.Fatal(e)
	}
	o.Status = vo.OrderStatusFilled
	o.FilledQty = 900
	o.Reason = "reduced_cash"
	o.Settlement = &order.Settlement{CashAfter: "995.00000001", Sequence: 1}
	if e = r.BulkUpdateStatus(ctx, []*order.Order{o}); e != nil {
		t.Fatal(e)
	}
	v, e := r.ListByJob(ctx, 1)
	if e != nil || len(v) != 1 || v[0].Settlement == nil || *v[0].Settlement != *o.Settlement {
		t.Error("lost audit", e)
	}
	if e = r.BulkUpdateStatus(ctx, []*order.Order{o}); e == nil {
		t.Error("duplicate finalization")
	}
}

func TestCashFence(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("isolated PostgreSQL")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	name := "cash_" + uuid.New().String()[:8]
	run := func(q string) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	run("create schema " + name)
	defer db.Exec("drop schema " + name + " cascade")
	run("set search_path to " + name)
	run(migrations.Schema())
	run(migrations.Schema())

	// Cancelling a transaction can replace its connection. Pin the schema
	// in the DSN so a replacement also stays in the test namespace.
	scoped := dsn + " search_path=" + name
	if strings.HasPrefix(dsn, "postgres") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		scoped = dsn + sep + "search_path=" + name
	}
	worker, e := sql.Open("postgres", scoped)
	if e != nil {
		t.Fatal(e)
	}
	defer worker.Close()
	other, e := sql.Open("postgres", scoped)
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	other.SetMaxOpenConns(1)
	if _, e = other.Exec("SET search_path to " + name); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	jobs, peer := NewJobRepository(worker), NewJobRepository(other)
	orders := NewOrderRepository(worker)
	for n := int64(1); n <= 5; n++ {
		run("insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status,config) values(7,'x','{}',10000,current_date,current_date,'QUEUED','{\"settlement_version\":\"cash_v1\"}')")
		if n < 4 {
			run("insert into backtest_dispatch(job_id,input_digest,coverage) select max(id),'d','c' from backtest_job")
		}
		j := &job.BacktestJob{ID: n, Config: job.Config{SettlementVersion: "cash_v1"}}
		o := &order.Order{JobID: n, StockCode: "300750", Quantity: 1000, SubmittedAt: time.Now(), Status: vo.OrderStatusFilled, FilledQty: 900, Side: vo.OrderSideBuy, Settlement: &order.Settlement{CashAfter: "995"}}
		if n == 1 {
			if err := orders.BulkInsert(ctx, []*order.Order{o}); err != nil {
				t.Fatal(err)
			}
			if claimed, err := jobs.ClaimRun(ctx, j); claimed || err == nil {
				t.Error("partial output accepted")
			}
			continue
		}
		if ok, e := jobs.ClaimRun(ctx, j); !ok || e != nil {
			t.Fatal(e)
		}
		if ok, e := peer.ClaimRun(ctx, j); ok || e != nil {
			t.Fatal("duplicate worker", e)
		}
		out, cleanup, e := jobs.BeginOutput(ctx, j)
		if e != nil {
			t.Fatal(e)
		}
		defer cleanup()
		if e = orders.BulkInsert(out, []*order.Order{o}); e != nil {
			t.Fatal(e)
		}
		count := func(want int) {
			var got int
			if e := other.QueryRow("select count(*) from backtest_order where job_id=$1", n).Scan(&got); e != nil || got != want {
				t.Fatalf("job %d got %d want %d err %v", n, got, want, e)
			}
		}
		count(0)
		worker.SetMaxOpenConns(1)
		if cancelled, e := jobs.PollOutput(out, j, .5); e != nil || cancelled || j.Progress != .5 {
			t.Fatal("output poll", e)
		}
		if n == 5 {
			if _, e := other.Exec("update backtest_job set status='CANCELLED' where id=$1", n); e != nil {
				t.Fatal(e)
			}
			if cancelled, e := jobs.PollOutput(out, j, .75); e != nil || !cancelled {
				t.Fatal("missed concurrent cancellation", e)
			}
			cleanup()
			count(0)
			continue
		}
		worker.SetMaxOpenConns(0)
		j.Status = vo.JobStatusCompleted
		if n == 2 {
			if _, e = other.Exec("update backtest_dispatch set generation=generation+1 where job_id=$1", n); e != nil {
				t.Fatal(e)
			}
			if e = jobs.Update(out, j); e == nil {
				t.Fatal("stale generation committed")
			}
			cleanup()
			count(0)
			continue
		}
		if n == 3 {
			// Lose the completion response. A separate worker must be able to
			// recover the outcome without replaying the trade.
			_ = jobs.Update(out, j)
		} else if e = jobs.Update(out, j); e != nil {
			t.Fatal(e)
		}
		cleanup()
		var state string
		if err := other.QueryRow("select status from backtest_job where id=$1", n).Scan(&state); err != nil || state != "COMPLETED" {
			t.Fatal("missing terminal state", state, err)
		}
		count(1)
		if ok, e := peer.ClaimRun(ctx, j); ok || e != nil {
			t.Fatal("committed output reran", e)
		}
		count(1)
	}
}

// Pause dispatch during rollback. A previously read job must never claim a
// different settlement generation or consume the preserved audit entries.
func TestMixedSettlement(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("isolated PostgreSQL")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	name := "cash_" + uuid.New().String()[:8]
	run := func(q string) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	run("create schema " + name)
	defer db.Exec("drop schema " + name + " cascade")
	run("set search_path to " + name)
	run(migrations.Schema())
	run(migrations.Schema())

	ctx := t.Context()
	jobs := NewJobRepository(db)
	run(`insert into backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status,config)
select 7,'C','{}',10000,current_date,current_date,'QUEUED',v::jsonb from (values('{}'),('{"settlement_version":"cash_v1"}'),('{"settlement_version":"future"}')) x(v);
insert into backtest_dispatch(job_id,input_digest,coverage) select id,'d','c' from backtest_job;
update backtest_dispatch set due=null`)
	if id, err := jobs.NextDelivery(ctx); err != nil || id != 0 {
		t.Fatal("paused", id, err)
	}
	claim := func(id int64, version string, want bool) {
		t.Helper()
		claimed, err := jobs.ClaimRun(ctx, &job.BacktestJob{ID: id, Config: job.Config{SettlementVersion: version}})
		if err != nil || claimed != want {
			t.Errorf("job=%d version=%q claimed=%v want=%v err=%v", id, version, claimed, want, err)
		}
	}
	claim(1, "cash_v1", false)
	claim(2, "", false)
	claim(3, "future", false)
	var unchanged int
	if err := db.QueryRow(`select count(*) from backtest_job j join backtest_dispatch d on j.id=d.job_id where j.status='QUEUED' and generation=0 and due is null`).Scan(&unchanged); err != nil || unchanged != 3 {
		t.Fatal("queue changed", unchanged, err)
	}
	run("update backtest_dispatch set due=now() where job_id=1")
	if id, err := jobs.NextDelivery(ctx); err != nil || id != 1 {
		t.Fatal(id, err)
	}
	claim(1, "", true)
	claim(1, "", false)
	run("update backtest_dispatch set due=now() where job_id=2")
	if id, err := jobs.NextDelivery(ctx); err != nil || id != 2 {
		t.Fatal(id, err)
	}
	claim(2, "cash_v1", true)
	claim(2, "cash_v1", false)
}
