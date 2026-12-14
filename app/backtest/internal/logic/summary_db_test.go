package logic

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	_ "github.com/lib/pq"
	"os"
	"sort"
	"testing"
	"time"
)

func TestResearchSummaries(t *testing.T) {
	dsn := os.Getenv("QL_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err = postgres.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`insert into backtest_job(user_id,strategy_id,version_id,formula,universe,initial_capital,start_date,end_date,status,finished_at)
 select case when i=500 then 99 else 42 end,1+i%100,1+i%100,'X','{}',1000,current_date-1,current_date,'COMPLETED',now() from generate_series(1,500)i;
 insert into backtest_report(job_id,start_date,end_date,initial_capital,final_asset,total_return,annual_return,volatility,sharpe_ratio,max_drawdown,win_rate,equity_curve) select id,start_date,end_date,1000,1000,0,0,0,0,0,0,'[{"total_asset":1000}]' from backtest_job;`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for i := 1; i <= 100; i++ {
		ids = append(ids, int64(i))
	}
	l := NewListBacktestsLogic(ctx, &svc.ServiceContext{DB: db})
	var times []time.Duration
	for i := 0; i <= 30; i++ {
		start := time.Now()
		rows, e := l.summaries(42, ids, true)
		if e != nil || len(rows) != 100 {
			t.Fatal(e, len(rows))
		}
		for _, r := range rows {
			if r.JobId == 500 || len(r.Spark) != 1 || !r.HasReport || r.JobId < 400 {
				t.Fatal(r)
			}
		}
		if i > 0 {
			times = append(times, time.Since(start))
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	t.Log("batch p95", times[28])
}
