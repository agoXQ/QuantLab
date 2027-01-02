package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	queue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type batchStrategySource struct{}

func (batchStrategySource) Resolve(_ context.Context, sid, vid int64) (*strategysync.StrategySnapshot, error) {
	v := &strategysync.StrategySnapshot{StrategyID: sid, VersionID: vid, AuthorID: 7, FormulaText: fmt.Sprintf("CLOSE>%d", sid), FormulaProfile: "tdx_daily_v1"}
	if sid == 18 {
		v.FormulaText = "INDEX_CLOSE('000300')>0"
	}
	if sid == 19 {
		v.FormulaText = "SECURITY('000300.SZ',CLOSE)>0"
	}
	if sid == 17 {
		v.AuthorID = 6
	}
	return v, nil
}
func (batchStrategySource) LatestDataVersion(context.Context) (string, error) {
	return "tushare-daily-raw-v1", nil
}

func newBatchFixture(t *testing.T) (*BacktestServiceServer, *sql.DB, func(string, ...any), *pb.PreflightBatchRequest) {
	t.Helper()
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("k", 32))
	dst, _ := previewDatabase(t)
	src, seed := previewDatabase(t)
	seed(`CREATE TABLE security(id bigint,stock_code text,listing_date date,delisting_date date,exchange text,backtest_excluded boolean not null default false);
 INSERT INTO security VALUES(1,'000001','2021-01-01',NULL,'SZSE');
 CREATE TABLE trading_calendar(trade_date date,is_open bool);
 INSERT INTO trading_calendar SELECT d,true FROM generate_series(date '2023-01-01',date '2024-04-12',interval '1 day') d;
 CREATE TABLE market_bar(stock_code text,trade_date date,period text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric,adj_factor numeric,data_version text);
 INSERT INTO market_bar SELECT '000001',trade_date,'day',10,12,9,11,100,1000,1,'tushare-daily-raw-v1' FROM trading_calendar`)
	// Use the same revision-backed limits as a cash-v1 preview. The isolated
	// test database must not contain an existing ingestion schema.
	seed("CREATE SCHEMA market_ingest")
	t.Cleanup(func() { seed("DROP SCHEMA market_ingest CASCADE") })
	seed(`CREATE TABLE market_ingest.daily_revision(id bigint PRIMARY KEY,source text,dataset text,trade_date date,withdrawn boolean,visible_at timestamptz default now(),revision_scope text default 'full');
 INSERT INTO market_ingest.daily_revision(id,source,dataset,trade_date,withdrawn)
 SELECT row_number() over(order by trade_date),'daoshare','stk_limit',trade_date,false FROM trading_calendar;
 CREATE VIEW market_ingest.daily_revision_row AS SELECT r.id revision_id,s.stock_code||'.SZ' object_code,
 jsonb_build_object('ts_code',s.stock_code||'.SZ','trade_date',to_char(r.trade_date,'YYYYMMDD'),'up_limit',12,'down_limit',8) payload
 FROM market_ingest.daily_revision r CROSS JOIN security s`)
	source := batchStrategySource{}
	sc := &svc.ServiceContext{DB: dst, MarketDataDB: src, Queue: queue.New(5), StrategyResolver: source, BacktestSvc: app.NewService(app.Dependencies{MarketVersions: source})}
	sc.Config.MarketData.Adjustment = "none"
	req := fivePreviews()
	for _, item := range req.Items {
		q := item.Preview
		q.VersionId = 2
		q.Start = "2024-04-01"
		q.End = "2024-04-12"
		q.Universe = []string{"000001"}
	}
	return NewBacktestServiceServer(sc), dst, seed, req
}

func collectBatch(t *testing.T, s *BacktestServiceServer, items []*pb.PreflightItem) (map[uint32]*pb.PreflightResult, map[string]int64) {
	t.Helper()
	ctx, count := replaymetrics.Observe(t.Context())
	found := make(map[uint32]*pb.PreflightResult)
	out := &previewStream{ctx: ctx, remaining: map[uint32]time.Duration{}, now: time.Now, send: func(event *pb.PreflightEvent) error {
		if r := event.GetResult(); r != nil {
			found[event.Slot] = r
		}
		if event.GetErrorCode() != 0 {
			t.Errorf("slot %v failed: %v", event.Slot, event.GetErrorCode())
		}
		return nil
	}}
	for _, item := range items {
		out.remaining[item.Slot] = slotBudget
	}
	if err := s.prepareBatch(ctx, 7, items, out); err != nil {
		t.Fatalf("batch not prepared: %v", err)
	}
	if len(found) != len(items) {
		t.Fatalf("got %d results", len(found))
	}
	return found, count.Snapshot()
}
func TestSharedBatchData(t *testing.T) {
	s, db, _, q := newBatchFixture(t)
	got, counts := collectBatch(t, s, q.Items)
	seen := map[string]bool{}
	for slot, r := range got {
		if r.Reason != "" || r.PreviewId == "" || seen[r.PreviewId] {
			t.Fatalf("slot %d invalid %q %s", slot, r.Reason, r.SummaryJson)
		}
		seen[r.PreviewId] = true
	}
	// Default 60-session warmup plus 12 open dates span three 31-day blocks.
	var n, keys int
	if err := db.QueryRow("SELECT count(*),count(DISTINCT snapshot_id) FROM replay_ref WHERE kind='preview'").Scan(&n, &keys); err != nil {
		t.Fatal(err)
	}
	if n != 5 || keys != 5 || counts["source_scans"] != 1 || counts["source_rows"] != 72 || counts["compressions"] != 3 {
		t.Fatalf("references=%d proofs=%d measurements=%v", n, keys, counts)
	}
}

func TestSharedBatchRevision(t *testing.T) {
	s, db, seed, q := newBatchFixture(t)
	a, _ := collectBatch(t, s, q.Items[:1])
	seed("UPDATE market_bar SET close_price=10 WHERE trade_date='2024-04-03'")
	quality := "research"
	q.Items[1].Preview.RunOptions = &pb.ResearchRunOptions{Version: 1, DataQualityMode: &quality}
	b, m := collectBatch(t, s, q.Items[:2])
	if m["source_scans"] != 2 {
		t.Fatalf("modes reused %v", m)
	}
	id := func(r *pb.PreflightResult) string {
		var summary map[string]any
		if e := json.Unmarshal([]byte(r.SummaryJson), &summary); e != nil || summary["snapshot_id"] == nil {
			t.Fatalf("%v %q", e, r.Reason)
		}
		return summary["snapshot_id"].(string)
	}
	if id(a[1]) == id(b[1]) {
		t.Fatal("price correction not visible")
	}
	var got string
	if e := db.QueryRow("SELECT snapshot_id FROM replay_ref WHERE kind='preview' AND subject_id=$1", a[1].PreviewId).Scan(&got); e != nil || got != id(a[1]) {
		t.Fatalf("original input changed %s %v", got, e)
	}
}
func TestSharedBatchFaults(t *testing.T) {
	s, db, _, q := newBatchFixture(t)
	q.Items[1].Preview.StrategyId = 17
	q.Items[2].Preview.StrategyId = 18
	q.Items[3].Preview.StrategyId = 19 // force a statement failure by omitting asset_type
	ctx, c := replaymetrics.Observe(t.Context())
	out := &previewStream{ctx: ctx, remaining: map[uint32]time.Duration{}, now: time.Now}
	bySlot := map[uint32]*pb.PreflightEvent{}
	out.send = func(e *pb.PreflightEvent) error {
		if e.GetPhase() == 0 {
			bySlot[e.Slot] = e
		}
		return nil
	}
	for _, item := range q.Items {
		out.remaining[item.Slot] = slotBudget
	}
	if e := s.prepareBatch(ctx, 7, q.Items, out); e != nil {
		t.Fatal(e)
	}
	missing := bySlot[3].GetResult()
	if missing.GetPreviewId() != "" || !strings.Contains(missing.GetSummaryJson(), "000300") || !strings.Contains(missing.GetSummaryJson(), "2024-04-01") || !strings.Contains(missing.GetSummaryJson(), "指数") {
		t.Errorf("missing index evidence must identify the index and requested date without issuing a preview: %s", missing.GetSummaryJson())
	}
	if len(bySlot) != 5 || bySlot[2].GetResult().GetReason() != "NOT_FOUND" || bySlot[3].GetResult().GetReason() != "DEPENDENCY_UNVERIFIED" || bySlot[4].GetErrorCode() == 0 || c.Snapshot()["source_scans"] != 1 {
		for k, v := range bySlot {
			t.Log(k, v.GetResult().GetReason(), v.GetErrorCode())
		}
		t.Fatalf("incorrect fault isolation: %v", c.Snapshot())
	}
	for _, i := range []uint32{1, 5} {
		if bySlot[i].GetResult().GetPreviewId() == "" {
			t.Fatalf("slot %d lost", i)
		}
	}
	client := batchClient(t, s)
	r := bySlot[1].GetResult()
	grant := q.Items[0].Preview.GrantId
	ack := &pb.PreviewAcknowledgement{PreviewId: r.PreviewId, GrantId: grant, ClientId: "c", Digest: r.Digest}
	if a, e := client.AcknowledgePreview(privatecommand.Sign(ctx, 7, ack), ack); e != nil || !a.GetAcknowledged() {
		t.Fatal(a, e)
	}
	// A forged digest must never release the actual preview.
	cmd := &pb.ResearchCommand{Action: "backtest_run", CommandId: uuid.NewString(), PreviewId: r.PreviewId, GrantId: grant, ClientId: "c", Digest: "wrong", AcceptedMs: acceptedAtDB(t, db)}
	send := func() *pb.ResearchReceipt {
		res, e := client.CreateFromPreview(privatecommand.Sign(ctx, 7, cmd), cmd)
		if e != nil {
			t.Fatal(e)
		}
		return res
	}
	if send().Reason == "" {
		t.Fatal("forged digest accepted")
	}
	cmd.CommandId = uuid.NewString()
	cmd.Digest = r.Digest
	if _, e := db.Exec("UPDATE backtest_preflight SET body='bad' WHERE id=$1", cmd.PreviewId); e != nil {
		t.Fatal(e)
	}
	if send().Reason != "SNAPSHOT_UNAVAILABLE" || send().Reason != "SNAPSHOT_UNAVAILABLE" {
		t.Fatal("rejection not idempotent")
	}
	var n int
	if e := db.QueryRow("SELECT count(*) FROM backtest_preflight WHERE body IS NOT NULL").Scan(&n); e != nil || n != 1 {
		t.Fatalf("want only slot 5: %d %v", n, e)
	}
}
func TestSlotDeadlineDuringSourceFailure(t *testing.T) {
	out := &previewStream{ctx: t.Context(), remaining: map[uint32]time.Duration{1: time.Millisecond}, now: time.Now, send: func(*pb.PreflightEvent) error { return nil }}
	err := out.run(1, pb.PreflightPhase_PREPARING, func(c context.Context) error { <-c.Done(); return unavailable })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lost slot timeout: %v", err)
	}
}

type expiredFirstSource struct {
	*previewStream
}

func (o expiredFirstSource) run(slot uint32, phase pb.PreflightPhase, fn func(context.Context) error) error {
	if phase == pb.PreflightPhase_PREPARING && slot == 1 {
		c, cancel := context.WithDeadline(o.ctx, time.Unix(1, 0))
		defer cancel()
		fn(c)
		return c.Err()
	}
	return o.previewStream.run(slot, phase, fn)
}

func TestSharedSourceTimeout(t *testing.T) {
	s, db, _, q := newBatchFixture(t)
	q.Items[2].Preview.End = "2024-04-11"
	ctx, counts := replaymetrics.Observe(t.Context())
	events := make(map[uint32]*pb.PreflightEvent)
	stream := &previewStream{ctx: ctx, remaining: map[uint32]time.Duration{1: slotBudget, 2: slotBudget, 3: slotBudget}, now: time.Now,
		send: func(e *pb.PreflightEvent) error { events[e.Slot] = e; return nil }}
	if err := s.prepareItems(ctx, 7, q.Items[:3], expiredFirstSource{stream}); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []uint32{1, 2} {
		if events[slot].GetErrorCode() != pb.PreflightError(codes.DeadlineExceeded) {
			t.Errorf("slot %d failed to report shared timeout", slot)
		}
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM replay_ref").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if events[3].GetResult().GetPreviewId() == "" || counts.Snapshot()["source_scans"] != 1 || n != 1 {
		t.Errorf("expected only independent scope to run, got %d refs, %v", n, counts.Snapshot())
	}
}

// Acceptance is bounded by the database clock on both sides of the window.
func acceptedAtDB(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var at time.Time
	if err := db.QueryRow("SELECT clock_timestamp()").Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at.UnixMilli()
}
