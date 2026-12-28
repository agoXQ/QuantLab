package console

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"github.com/lib/pq"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// Drop only the driver's COMMIT answer, without teaching the application
// which side of the durable commit was reached. All writes and rollbacks
// run against the disposable PG16 databases through the real pg driver.
type faultConnector struct {
	driver.Connector
	count     atomic.Int32
	loseAt    int32
	committed bool
}
type faultConn struct {
	pgConn
	fault *faultConnector
}
type faultTx struct {
	driver.Tx
	committed bool
}

func (f *faultConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c, err := f.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return faultConn{c.(pgConn), f}, nil
}
func (c faultConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.pgConn.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	if c.fault.count.Add(1) == c.fault.loseAt {
		return faultTx{tx, c.fault.committed}, nil
	}
	return tx, nil
}
func (f faultTx) Commit() error {
	if f.committed {
		if err := f.Tx.Commit(); err != nil {
			return err
		}
	} else {
		if err := f.Tx.Rollback(); err != nil {
			return err
		}
	}
	return driver.ErrBadConn
}
func breakCommit(t *testing.T, db **sql.DB, file string, n int32, committed bool) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	c, err := pq.NewConnector(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	_ = (*db).Close()
	*db = sql.OpenDB(&faultConnector{Connector: c, loseAt: n, committed: committed})
	(*db).SetMaxOpenConns(2)
}

func TestLostCommitReply(t *testing.T) {
	for _, point := range []string{"admission", "target", "report"} {
		for _, commit := range []bool{false, true} {
			suffix := "-rollback"
			if commit {
				suffix = "-commit"
			}
			t.Run(point+suffix, func(t *testing.T) {
				l := setup(t)
				s := l.open()
				body := l.confirmPayload(s, "INSERT INTO log(note) VALUES ('x')")
				svc := l.s
				tg := svc.targets["demo"]
				switch point {
				case "admission":
					breakCommit(t, &svc.ctl, svc.cfg.ControlFile, 1, commit)
				case "target":
					breakCommit(t, &tg.rw, tg.WriteFile, 1, commit)
				case "report":
					breakCommit(t, &svc.ctl, svc.cfg.ControlFile, 2, commit)
				}
				code := 202
				if point == "admission" {
					code = 503
				}
				l.api("confirm", s, body, code)
				// User resolution and a restarted background resolver, never repeat DML.
				want, n := "NOT_COMMITTED", 0
				if point == "admission" && !commit {
					l.api("status", s, object{"operationId": body["operationId"], "resolvePending": true}, 200)
					want = "CANCELLED"
				}
				if point == "target" && commit || point == "report" {
					want, n = "COMMITTED", 1
				}
				svc.Close()
				next, e := Open(t.Context(), svc.cfg)
				if e != nil {
					t.Fatal(e)
				}
				t.Cleanup(next.Close)
				l.s = next
				exec(t, next.ctl, "UPDATE ql_console.intent SET next_check=clock_timestamp() WHERE state IN ('EXECUTING','UNKNOWN')")
				if e = next.Reconcile(t.Context()); e != nil {
					t.Fatal(e)
				}
				got := l.api("status", s, object{"operationId": body["operationId"]}, 200)
				if got["state"] != want {
					t.Fatalf("got %v want %v", got["state"], want)
				}
				repeated := 200
				if want == "CANCELLED" {
					repeated = 409
				}
				l.api("confirm", s, body, repeated)
				var affected, applied, terminals int
				if e = l.db.QueryRow("SELECT (SELECT count(*) FROM log), (SELECT count(*) FROM ql_console.receipt WHERE state='APPLIED')").Scan(&affected, &applied); e != nil || affected != n || applied != n {
					t.Fatal("unexpected row/receipt count", e, affected, applied)
				}
				if e = next.ctl.QueryRow("SELECT count(*) FROM ql_console.event WHERE id=$1 AND state=$2", body["operationId"], want).Scan(&terminals); e != nil || terminals != 1 {
					t.Fatal("wrong terminal event count", e, terminals)
				}
			})
		}
	}
}
