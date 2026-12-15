//go:build integration

package tests

import (
	"database/sql"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// One same-account burst on synthetic records, not a sustained load test.
func localEvidenceBurst(t *testing.T, db *sql.DB, cs *mcp.ClientSession, job string) {
	ctx := t.Context()
	_, e := db.ExecContext(ctx, `INSERT INTO backtest_order(job_id,stock_code,side,quantity,status,submitted_at)
 SELECT $1,'900002','BUY',100,'REJECTED','2024-04-03 01:00Z' FROM generate_series(1,100000)`, job)
	check(t, e)
	_, e = db.ExecContext(ctx, "ANALYZE backtest_order")
	check(t, e)
	type sample struct {
		duration time.Duration
		size     int
		ok       bool
	}
	const n = 20
	ready := make(chan struct{})
	results := make(chan sample, n)
	for range n {
		go func() {
			<-ready
			start := time.Now()
			out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "backtest_details", Arguments: evidenceMap{"job_id": job, "kind": "orders", "page": evidenceMap{"limit": 20}}})
			elapsed := time.Since(start)
			if err != nil || out == nil || out.IsError {
				results <- sample{duration: elapsed}
				return
			}
			body, err := json.Marshal(out)
			data, ok := out.StructuredContent.(evidenceMap)
			results <- sample{elapsed, len(body), err == nil && ok && data["count"] == float64(20) && data["has_more"] == true}
		}()
	}
	close(ready)
	var times []time.Duration
	var success, largest int
	for range n {
		x := <-results
		times = append(times, x.duration)
		largest = max(x.size, largest)
		if x.ok {
			success++
		}
	}
	slices.Sort(times)
	t.Logf("orders=100000 concurrent=%d success=%d/%d max_bytes=%d p50=%s p95=%s p99=%s", n, success, n, largest, times[9], times[18], times[19])
	if success != n || largest > 512<<10 || times[18] > 800*time.Millisecond {
		t.Error("local first page outside budget")
	}
}
