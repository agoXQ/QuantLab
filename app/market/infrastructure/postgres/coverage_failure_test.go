package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

func TestCoveragePartialFailure(t *testing.T) {

	for _, name := range []string{"sink", "cancel"} {
		t.Run(name, func(t *testing.T) {
			db, q := coverageBatchFixture(t, 1000)
			tx := coverageView(t, db)
			ctx, m := replaymetrics.Observe(t.Context())
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			stop := errors.New("disk failure")
			want := stop
			if name == "cancel" {
				want = context.Canceled
			}
			s := &stoppingRows{action: func() error {
				if name == "cancel" {
					cancel()
					return nil
				}
				return stop
			}}
			result, e := PreviewWithRows(ctx, db, tx, q, true, s)
			if !errors.Is(e, want) || result != nil || s.n != 385 || m.Snapshot()["source_sql"] != 2 || m.Snapshot()["source_completed"] != 0 || m.Snapshot()["source_batch_failures"] != 1 {
				t.Fatalf("continued partial scan: %v rows=%d err=%v", m.Snapshot(), s.n, e)
			}
		})
	}
}

type stoppingRows struct {
	observedRows
	n      int
	action func() error
}

func (s *stoppingRows) StoreDay(code string, day int, fields string) error {
	s.n++
	if s.n == 385 {
		return s.action()
	}
	return nil
}

// Run a real lib/pq cursor through the database/sql error and implicit-close
// paths. A second cursor failure must not restart the source or publish a fold.
type faultyConnector struct {
	driver.Connector
	when  string
	fault error
}
type coverageDriver interface {
	driver.Conn
	driver.QueryerContext
	driver.ExecerContext
	driver.ConnBeginTx
}
type faultyConnection struct {
	coverageDriver
	cfg     faultyConnector
	batches int
}
type faultyCursor struct {
	driver.Rows
	cfg  faultyConnector
	rows int
}

func (d faultyConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c, e := d.Connector.Connect(ctx)
	if e != nil {
		return nil, e
	}
	return &faultyConnection{coverageDriver: c.(coverageDriver), cfg: d}, nil
}
func (c *faultyConnection) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	r, e := c.coverageDriver.QueryContext(ctx, q, args)
	if e != nil || q != coveragePackedSQL {
		return r, e
	}
	c.batches++
	if c.batches == 2 {
		return &faultyCursor{Rows: r, cfg: c.cfg}, nil
	}
	return r, nil
}
func (r *faultyCursor) Next(v []driver.Value) error {
	if r.rows == 1 && r.cfg.when == "next" {
		return r.cfg.fault
	}
	r.rows++
	return r.Rows.Next(v)
}
func (r *faultyCursor) Close() error {
	if e := r.Rows.Close(); e != nil {
		return e
	}
	if r.cfg.when == "close" {
		return r.cfg.fault
	}
	return nil
}

func TestCoverageCursorFailure(t *testing.T) {
	dsn := os.Getenv("COVERAGE_SCAN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty isolated PostgreSQL test database")
	}
	for _, name := range []string{"next", "close"} {
		t.Run(name, func(t *testing.T) {
			conn, e := pq.NewConnector(dsn)
			if e != nil {
				t.Fatal(e)
			}
			stop := errors.New(name + " fault")
			db := sql.OpenDB(faultyConnector{conn, name, stop})
			t.Cleanup(func() { db.Close() })
			db.SetMaxOpenConns(1)
			execCoverage(t, db, `CREATE TEMP TABLE security(id bigint,stock_code varchar(32),listing_date date,delisting_date date);
            CREATE TEMP TABLE trading_calendar(trade_date date,is_open bool);
            INSERT INTO trading_calendar VALUES('2000-01-01',true);
            CREATE TEMP TABLE market_bar(stock_code varchar(32),trade_date date,period varchar(8),open_price numeric(20,6),high_price numeric(20,6),low_price numeric(20,6),close_price numeric(20,6), volume bigint,amount numeric(20,4),adj_factor numeric(20,6), data_version varchar(32), UNIQUE(stock_code,trade_date,period,data_version));`)
			tx := coverageView(t, db)
			ctx, m := replaymetrics.Observe(t.Context())
			q := &pb.CoverageRequest{Codes: coverageCodes(1000), Start: "2000-01-01", End: "2000-01-01", DataVersion: "v"}
			result, err := PreviewWithRows(ctx, db, tx, q, false, new(observedRows))
			if !errors.Is(err, stop) || result != nil || m.Snapshot()["source_sql"] != 2 || m.Snapshot()["source_completed"] != 0 || m.Snapshot()["source_batch_failures"] != 1 {
				t.Fatalf("%v %v", m.Snapshot(), err)
			}
			if _, err = tx.ExecContext(t.Context(), "SELECT 1"); err != nil {
				t.Fatalf("cursor not released: %v", err)
			}
		})
	}
}

// The caller owns the transaction. Return its previous JIT setting on
// success and on sink failure, and never leak settings to pooled sessions.
func TestCoveragePackedSettings(t *testing.T) {
	for _, initial := range []string{"on", "off"} {
		t.Run(initial, func(t *testing.T) {
			db, q := coverageBatchFixture(t, 1000)
			var session string
			if err := db.QueryRow("SHOW jit").Scan(&session); err != nil {
				t.Fatal(err)
			}
			tx := coverageView(t, db)
			if _, err := tx.Exec("SET LOCAL jit = " + initial); err != nil {
				t.Fatal(err)
			}
			expected := int64(0)
			if initial == "on" {
				expected = 1
			}
			check := func() {
				t.Helper()
				var now string
				if err := tx.QueryRow("SHOW jit").Scan(&now); err != nil || now != initial {
					t.Fatalf("setting lost %s => %s err=%v", initial, now, err)
				}
			}
			scoped, cancelScope := context.WithCancel(t.Context())
			reset, err := (coveragePlan{path: "packed"}).scopedPacking(scoped, tx)
			cancelScope()
			if err != nil {
				t.Fatal(err)
			}
			var during string
			if err = tx.QueryRow("SHOW jit").Scan(&during); err != nil || during != "off" {
				t.Fatal("repeated JIT", err, during)
			}
			if reset != nil {
				if err = reset(); err != nil {
					t.Fatal(err)
				}
			}
			check()
			for _, mode := range []string{"ok", "sink", "cancel"} {
				ctx, obs := replaymetrics.Observe(t.Context())
				ctx, cancel := context.WithCancel(ctx)
				stop := errors.New("sink error")
				sink := &stoppingRows{action: func() error {
					if mode == "sink" {
						return stop
					}
					if mode == "cancel" {
						cancel()
					}
					return nil
				}}
				result, err := PreviewWithRows(ctx, db, tx, q, true, sink)
				cancel()
				m := obs.Snapshot()
				if m["source_path_packed"] != 1 || m["source_jit_suspended"] != expected {
					t.Fatalf("unexpected JIT scope: mode=%s suspended=%d", mode, m["source_jit_suspended"])
				}
				if mode == "cancel" {
					if !errors.Is(err, context.Canceled) || result != nil {
						t.Fatal("wrong cancel result", err)
					}
					// lib/pq may discard the active connection on cancellation. When
					// that happens the remaining assertion is on the next pool user.
					var now string
					if e := tx.QueryRow("SHOW jit").Scan(&now); e == nil {
						if now != initial || m["source_jit_restored"] != expected {
							t.Fatal("changed setting after cancel", now)
						}
					} else if !errors.Is(e, driver.ErrBadConn) && !errors.Is(e, sql.ErrTxDone) {
						t.Fatal(e)
					}
					break
				}
				if mode == "sink" && (!errors.Is(err, stop) || result != nil) || mode == "ok" && (err != nil || result == nil) {
					t.Fatal("wrong result", err)
				}
				if m["source_jit_restored"] != expected {
					t.Fatal("missing restore", m)
				}
				check()
			}
			_ = tx.Rollback()
			var after string
			if e := db.QueryRow("SHOW jit").Scan(&after); e != nil || after != session {
				t.Fatal("changed pooled session", session, after, e)
			}
		})
	}
}
