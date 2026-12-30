package server

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/google/uuid"
)

func largePreviewFixture(t *testing.T) (*BacktestServiceServer, *sql.DB, func(string, ...any), *pb.PreflightBatchRequest) {
	t.Helper()
	s, db, seed, q := newBatchFixture(t)
	seed(`ALTER TABLE market_bar
 ALTER COLUMN open_price TYPE numeric(20,6), ALTER COLUMN high_price TYPE numeric(20,6),
 ALTER COLUMN low_price TYPE numeric(20,6), ALTER COLUMN close_price TYPE numeric(20,6),
 ALTER COLUMN adj_factor TYPE numeric(20,6), ALTER COLUMN amount TYPE numeric(20,4),
 ALTER COLUMN stock_code TYPE varchar(32),ALTER COLUMN period TYPE varchar(8),
 ALTER COLUMN data_version TYPE varchar(32),ADD UNIQUE(stock_code,trade_date,period,data_version);
 INSERT INTO security SELECT i,lpad(i::text,6,'0'),'2021-01-01',NULL,'SZSE' FROM generate_series(2,1000)i;
 INSERT INTO market_bar SELECT stock_code,trade_date,'day',10,12,9,11,100,1000,1,'tushare-daily-raw-v1'
 FROM security CROSS JOIN trading_calendar WHERE id>1 AND trade_date>='2024-01-01'; ANALYZE market_bar`)
	pool := make([]string, 1000)
	for i := range pool {
		pool[i] = fmt.Sprintf("%06d", i+1)
	}
	for _, item := range q.Items {
		item.Preview.Universe = pool
	}
	return s, db, seed, q
}

func TestBatchedPreviewLifecycle(t *testing.T) {
	s, db, seed, q := largePreviewFixture(t)
	ctx := t.Context()
	t.Setenv("QL_REPLAY_RETRY_TTL", "1h")
	c := batchClient(t, s)
	got, m := collectBatch(t, s, q.Items)
	if m["source_path_packed"] != 1 || m["source_scans"] != 1 || m["source_completed"] != 1 || m["source_sql"] != 8 || m["source_rows"] != 72000 || m["compressions"] != 3 || m["stage_file_peak_bytes"] == 0 || m["stage_file_live_bytes"] != 0 {
		t.Fatalf("incomplete shared read %v", m)
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	submit := func(p *pb.ResearchPreview, r *pb.PreflightResult, ack bool) int64 {
		t.Helper()
		if r == nil || r.PreviewId == "" {
			t.Fatalf("missing preview: %v", r.GetReason())
		}
		a := &pb.PreviewAcknowledgement{PreviewId: r.PreviewId, GrantId: p.GrantId, ClientId: p.ClientId, Digest: r.Digest}
		if ack {
			if result, e := c.AcknowledgePreview(privatecommand.Sign(ctx, 7, a), a); e != nil || !result.GetAcknowledged() {
				t.Fatal(e, result)
			}
		}
		cmd := &pb.ResearchCommand{Action: "backtest_run", CommandId: uuid.NewString(), PreviewId: r.PreviewId, GrantId: p.GrantId, ClientId: p.ClientId, Digest: r.Digest, AcceptedMs: acceptedAtDB(t, db)}
		var job int64
		for range 2 {
			receipt, e := c.CreateFromPreview(privatecommand.Sign(ctx, 7, cmd), cmd)
			if e != nil || receipt.GetJobId() == 0 || job != 0 && receipt.JobId != job {
				t.Fatalf("idempotency %v %v", e, receipt)
			}
			job = receipt.JobId
		}
		return job
	}
	jobs := make([]int64, 5)
	for i, item := range q.Items {
		jobs[i] = submit(item.Preview, got[item.Slot], true)
	}
	exec("UPDATE backtest_job SET status='FAILED',finished_at=now() WHERE id=$1", jobs[0])
	exec("UPDATE backtest_job SET status='CANCELLED',finished_at=now() WHERE id=$1", jobs[1])
	exec("UPDATE backtest_job SET status='COMPLETED',finished_at=now() WHERE id IN ($1,$2)", jobs[2], jobs[3])
	collect := func(want int) {
		t.Helper()
		if err := (store.Store{DB: db}).Collect(ctx); err != nil {
			t.Fatal(err)
		}
		var n, b int
		if err := db.QueryRow("SELECT (SELECT count(*) FROM replay_ref), (SELECT count(*) FROM replay_block)").Scan(&n, &b); err != nil || n != want || (b == 0) != (want == 0) {
			t.Fatalf("refs=%d blocks=%d want=%d err=%v", n, b, want, err)
		}
	}
	collect(2)
	// A new server and a changed source must still use the original sealed input.
	seed("UPDATE market_bar SET close_price=9 WHERE trade_date='2024-04-03'")
	c = batchClient(t, NewBacktestServiceServer(s.svcCtx))
	p := q.Items[0].Preview
	p.RetryOfJobId, p.Universe = jobs[0], nil
	v, e := s.svcCtx.StrategyResolver.Resolve(ctx, p.StrategyId, p.VersionId)
	if e != nil {
		t.Fatal(e)
	}
	obs, count := replaymetrics.Observe(ctx)
	r, e := retryPreview(context.WithValue(obs, previewDeliveryKey{}, true), db, s.svcCtx.MarketDataDB, 7, p, fingerprint(v))
	if e != nil || count.Snapshot()["source_sql"] != 0 {
		t.Fatal(e, count.Snapshot())
	}
	retried := submit(p, r, true)
	var same bool
	if e = db.QueryRow("SELECT count(*)=2 AND count(distinct snapshot_id)=1 FROM replay_ref WHERE kind='job' AND subject_id IN ($1,$2)", fmt.Sprint(jobs[0]), fmt.Sprint(retried)).Scan(&same); e != nil || !same {
		t.Fatal("changed retry input", e)
	}
	exec("UPDATE backtest_job SET status='COMPLETED',finished_at=now() WHERE id IN ($1,$2)", retried, jobs[4])
	collect(1)
	exec("UPDATE backtest_job SET finished_at=now()-interval '2 hours' WHERE id=$1", jobs[0])
	r, e = retryPreview(ctx, db, s.svcCtx.MarketDataDB, 7, p, fingerprint(v))
	if e != nil || r.Reason != "INPUT_SNAPSHOT_UNAVAILABLE" {
		t.Fatal("expired retry was accepted", e, r.GetReason())
	}
	collect(0)
	collect(0)
	var clean bool
	if e = db.QueryRow(`SELECT (SELECT count(*)=6 FROM backtest_job) AND NOT EXISTS (SELECT FROM backtest_job WHERE config ?| ARRAY['verified_sessions','replay_data']) AND NOT EXISTS(SELECT FROM replay_manifest) AND NOT EXISTS(SELECT FROM backtest_preflight WHERE body IS NOT NULL)`).Scan(&clean); e != nil || !clean {
		t.Fatal("job data retained or duplicate attempt", e)
	}
}
