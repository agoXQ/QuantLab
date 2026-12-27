//go:build integration && replaybench && (darwin || linux)

package tests

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/google/uuid"
	"sync"
	"testing"
	"time"
)

// The application and MCP use the same fresh, synthetic database. Exercise
// three actual windows, unlike the small one-window smoke fixture.
func prepareWindowJobs(t *testing.T, ctx context.Context, b *serviceBench) []int64 {
	t.Helper()
	_, err := b.db.ExecContext(ctx, `INSERT INTO trading_calendar SELECT d,true,now() FROM generate_series('2024-04-13'::date,'2024-08-04'::date,'1 day') d;
 INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version)
 SELECT stock_code,trade_date,'day',10,11,9,10,1000,'price-test' FROM security CROSS JOIN trading_calendar WHERE trade_date>'2024-04-12'`)
	check(t, err)
	var queries []benchJSON
	for i := range 5 {
		queries = append(queries, benchJSON{"strategy_id": fmt.Sprint(i + 1), "version_id": "2", "start": "2024-04-01", "end": "2024-08-04", "options": benchJSON{}})
	}
	ready := make([]benchJSON, 5)
	pending := []int{0, 1, 2, 3, 4}
	for len(pending) > 0 {
		var subset []benchJSON
		for _, i := range pending {
			subset = append(subset, queries[i])
		}
		items := b.call(t, ctx, "backtest_batch_preview", benchJSON{"previews": subset})["items"].([]any)
		if len(items) != len(pending) {
			t.Fatal("missing slot", len(items))
		}
		var retry []int
		for j, v := range items {
			i := pending[j]
			row := v.(benchJSON)
			if row["reason"] == "PREFLIGHT_PENDING" {
				retry = append(retry, i)
				queries[i]["options"].(benchJSON)["preflight_id"] = row["preflight_id"]
			} else if row["can_submit"] != true {
				t.Fatal("blocked preview", i, row["reason"])
			} else {
				ready[i] = row
			}
		}
		pending = retry
		if len(retry) > 0 {
			time.Sleep(200 * time.Millisecond)
		}
	}
	_, ids := b.submit(t, ctx, ready)
	var distinct, blocks, links int
	check(t, b.db.QueryRowContext(ctx, "select count(distinct config->>'snapshot_id'),(select count(*) from replay_block),(select count(*) from replay_part) from backtest_job").Scan(&distinct, &blocks, &links))
	c := b.counters()
	if distinct != 5 || blocks != 6 || links != 5*blocks || c["source_scans"] != 1 || c["source_completed"] != 1 {
		t.Fatalf("distinct proofs=%d, blocks=%d links=%d scans=%d completed=%d", distinct, blocks, links, c["source_scans"], c["source_completed"])
	}
	return ids
}

func checkWindowTerminal(t *testing.T, ctx context.Context, b *serviceBench, ids []int64, cancelled int64) {
	t.Helper()
	for _, id := range ids {
		check(t, b.engine.RunQueued(ctx, id)) // duplicate delivery never creates another output
		_, err := b.db.ExecContext(ctx, "update mcp.usage_ledger set next_check=case when job_id=$1 then now() else now()+interval '1 minute' end where not acknowledged", id)
		check(t, err)
		check(t, transport.ReconcileTerminal(ctx, b.store, b.client))
		status := b.call(t, ctx, "backtest_status", benchJSON{"job_id": fmt.Sprint(id)})
		want := "consumed"
		if id == cancelled {
			want = "released"
		}
		if status["quota_status"] != want || status["report_ready"] != (id != cancelled) {
			t.Fatalf("job %d quota=%v ready=%v", id, status["quota_status"], status["report_ready"])
		}
	}
	var reports, charges, held int
	check(t, b.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM backtest_report),count(*) filter(where state='consumed'),count(*) filter(where state='held') FROM mcp.usage_ledger`).Scan(&reports, &charges, &held))
	if reports != 4 || charges != 4 || held != 0 {
		t.Fatalf("reports=%d charges=%d held=%d", reports, charges, held)
	}
	check(t, (frozen.Store{DB: b.db}).Collect(ctx))
	var refs int
	check(t, b.db.QueryRowContext(ctx, "SELECT count(*) FROM replay_ref").Scan(&refs))
	if refs != 0 {
		t.Fatalf("terminal references %d", refs)
	}
}

func TestWindowBatchIsolation(t *testing.T) {
	t.Setenv("REPLAY_VERSION", "candidate")
	t.Setenv("REPLAY_WORKLOAD", "batch")
	b := newServiceBench(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	ids := prepareWindowJobs(t, ctx, b)
	b.call(t, ctx, "backtest_cancel", benchJSON{"job_id": fmt.Sprint(ids[0]), "operation_id": uuid.NewString()})
	check(t, transport.DispatchCompute(ctx, b.store, b.client))
	// Change the public price after admission. Queued attempts must all keep
	// their original input even when one peer has released its reference.
	_, err := b.db.ExecContext(ctx, "UPDATE market_bar SET close_price=9 WHERE trade_date='2024-06-01'")
	check(t, err)
	check(t, (frozen.Store{DB: b.db}).Collect(ctx))
	repo := pg.NewJobRepository(b.db)
	seen := map[int64]bool{ids[0]: true}
	for range 4 {
		id, e := repo.NextDelivery(ctx)
		check(t, e)
		if seen[id] {
			t.Fatalf("duplicate job %d", id)
		}
		seen[id] = true
		run, obs := replaymetrics.Observe(ctx)
		check(t, b.engine.RunQueued(run, id))
		c := obs.Snapshot()
		if c["windows"] != 3 || c["window_detached"] != 2 || c["window_shares"] != 3*int64(benchCodes-1) || c["cache_live_bytes"] != 0 || c["source_scans"] != 0 {
			t.Fatalf("job %d windows=%d detached=%d shared=%d live=%d scans=%d", id, c["windows"], c["window_detached"], c["window_shares"], c["cache_live_bytes"], c["source_scans"])
		}
	}
	checkWindowTerminal(t, ctx, b, ids, ids[0])
}

// Pause two independent attempts while both own a loaded window. A third
// preview must finish and cancelling one attempt must not affect the other.
func TestWindowConcurrentCancellation(t *testing.T) {
	t.Setenv("REPLAY_VERSION", "candidate")
	t.Setenv("REPLAY_WORKLOAD", "batch")
	b := newServiceBench(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	ids := prepareWindowJobs(t, ctx, b)
	ready := make(chan int, 2)
	resume := make(chan struct{})
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	var observations [2]*replaymetrics.Counter
	var failures [2]error
	for i, id := range ids[:2] {
		work, c := replaymetrics.Observe(ctx)
		observations[i] = c
		var once sync.Once
		work = replaymetrics.WithWindowSink(work, func(phase string, s replaymetrics.WindowStats) {
			if phase == "loaded" {
				once.Do(func() {
					ready <- i
					select {
					case <-ctx.Done():
					case <-resume:
					}
				})
			}
		})
		wg.Add(1)
		go func() { defer wg.Done(); failures[i] = b.engine.RunQueued(work, id) }()
	}
	var atBarrier int64
	for range 2 {
		select {
		case <-ctx.Done():
			t.Fatal("attempts did not reach barrier")
		case i := <-ready:
			used := observations[i].Snapshot()["cache_live_bytes"]
			if used <= 0 {
				t.Fatal("window had no reserved space", i)
			}
			atBarrier += used
		}
	}
	if atBarrier > 12<<20 {
		t.Fatalf("simultaneous charge %d", atBarrier)
	}
	_ = b.previews(t, ctx, 1)
	_, err := b.engine.Cancel(ctx, ids[0], "cancel one reader during preview overlap")
	check(t, err)
	close(resume)
	wg.Wait()
	for i, c := range observations {
		check(t, failures[i])
		stats := c.Snapshot()
		if stats["cache_live_bytes"] != 0 || stats["cache_process_peak_bytes"] > 12<<20 || stats["cache_peak_bytes"] > 8<<20 || stats["cache_spare_peak_bytes"] > 2<<20 {
			t.Fatalf("attempt=%d live=%d process_peak=%d", i, stats["cache_live_bytes"], stats["cache_process_peak_bytes"])
		}
		var status string
		var reports int
		check(t, b.db.QueryRowContext(ctx, "SELECT status,(SELECT count(*) FROM backtest_report WHERE job_id=$1) FROM backtest_job WHERE id=$1", ids[i]).Scan(&status, &reports))
		if i == 0 && (status != "CANCELLED" || reports != 0) || i == 1 && (status != "COMPLETED" || reports != 1 || stats["window_detached"] != 2) {
			t.Fatalf("attempt=%d status=%s reports=%d windows=%d", i, status, reports, stats["windows"])
		}
	}
}
