package server

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
	"google.golang.org/grpc/codes"
)

// Fail only the final source transaction boundary. All SQL, including the
// savepoints and each coverage batch, runs on real PostgreSQL connections.
type rejectPreviewCommit struct {
	driver.Connector
	attempts atomic.Int32
}
type previewSourceConn struct {
	driver.Conn
	fault *rejectPreviewCommit
}
type previewSourceTx struct {
	driver.Tx
	fault *rejectPreviewCommit
}

func (f *rejectPreviewCommit) Connect(ctx context.Context) (driver.Conn, error) {
	c, err := f.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &previewSourceConn{c, f}, nil
}
func (c *previewSourceConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
	if err != nil || !opts.ReadOnly || opts.Isolation != driver.IsolationLevel(sql.LevelRepeatableRead) {
		return tx, err
	}
	return &previewSourceTx{tx, c.fault}, nil
}
func (tx *previewSourceTx) Commit() error {
	tx.fault.attempts.Add(1)
	if err := tx.Tx.Rollback(); err != nil {
		return err
	}
	return errors.New("injected source commit failure")
}
func TestBatchedPreviewSourceCommitFailure(t *testing.T) {
	s, db, _, q := largePreviewFixture(t)
	var schema string
	if err := s.svcCtx.MarketDataDB.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	connector, err := pq.NewConnector(os.Getenv("QL_TEST_PG"))
	if err != nil {
		t.Fatal(err)
	}
	fault := &rejectPreviewCommit{Connector: connector}
	src := sql.OpenDB(fault)
	defer src.Close()
	src.SetMaxOpenConns(1)
	if _, err = src.Exec("SET search_path TO " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	s.svcCtx.MarketDataDB = src

	ctx, count := replaymetrics.Observe(t.Context())
	failures := 0
	out := &previewStream{ctx: ctx, remaining: map[uint32]time.Duration{}, now: time.Now, send: func(e *pb.PreflightEvent) error {
		if e.GetResult() != nil {
			t.Errorf("slot %d published after failed commit", e.Slot)
		}
		if codes.Code(e.GetErrorCode()) == codes.Unavailable {
			failures++
		}
		return nil
	}}
	for _, item := range q.Items {
		out.remaining[item.Slot] = slotBudget
	}
	if err = s.prepareBatch(ctx, 7, q.Items, out); err != nil {
		t.Fatal(err)
	}
	m := count.Snapshot()
	if fault.attempts.Load() != 1 || m["source_path_packed"] != 1 || m["source_sql"] != 8 || m["source_completed"] != 1 || m["stage_file_peak_bytes"] == 0 || m["stage_file_live_bytes"] != 0 || failures != len(q.Items) || src.Stats().InUse != 0 {
		t.Fatalf("commit attempts=%d unavailable=%d active=%d counters=%v", fault.attempts.Load(), failures, src.Stats().InUse, m)
	}
	var empty bool
	if err = db.QueryRow(`SELECT NOT EXISTS (SELECT FROM backtest_preflight)
      AND NOT EXISTS (SELECT FROM replay_ref) AND NOT EXISTS (SELECT FROM replay_manifest)
      AND NOT EXISTS (SELECT FROM replay_block)`).Scan(&empty); err != nil || !empty {
		t.Fatal("source failure leaked data", err)
	}
}
