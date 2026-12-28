package console

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// Delay only the acknowledgement, after PostgreSQL has really rolled back.
// Keep the production leasedTx around this driver transaction so its normal
// watchdog and connection validation still run.
type delayedRollbackConn struct {
	pgConn
	reply func() error
}

type delayedRollbackTx struct {
	driver.Tx
	reply func() error
}

func (c delayedRollbackConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.pgConn.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return delayedRollbackTx{tx, c.reply}, nil
}

func (tx delayedRollbackTx) Rollback() error {
	if err := tx.Tx.Rollback(); err != nil {
		return err
	}
	return tx.reply()
}

func TestRollbackReplyDeadline(t *testing.T) {
	l := setup(t)
	session := l.open()
	body := l.confirmPayload(session, update)
	exec(t, l.db, "UPDATE demo_note SET note='external' WHERE id=42")

	// One real pooled writer. Replace only the socket on which the watchdog
	// sets its deadline with the stream standing in for the delayed reply.
	writer := l.s.targets["demo"].rw
	conn, err := writer.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	result := make(chan error, 1)
	err = conn.Raw(func(raw any) error {
		c := raw.(*leasedConn)
		c.socket = client
		c.pgConn = delayedRollbackConn{c.pgConn, func() error {
			timer := time.AfterFunc(800*time.Millisecond, func() { server.Close() })
			defer timer.Stop()
			_, err := client.Read(make([]byte, 1))
			result <- err
			if errors.Is(err, io.EOF) {
				return nil // the delayed acknowledgement arrived unbounded
			}
			return err
		}}
		return nil
	})
	if closeErr := conn.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}

	var elapsed time.Duration
	l.s.onLocked = func(d time.Duration) { elapsed = d }
	out := l.api("confirm", session, body, 409)
	l.s.onLocked = nil
	if out["reason"] != "PREVIEW_STALE" {
		t.Fatal("expected changed row to abort confirmation")
	}
	select {
	case err := <-result:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("rollback reply escaped writer deadline: %v", err)
		}
	default:
		t.Fatal("real rollback did not reach the delayed acknowledgement")
	}
	if elapsed <= 0 || elapsed > 500*time.Millisecond {
		t.Errorf("lock attempt through rollback took %s, budget 500ms", elapsed)
	}
	if writer.Stats().OpenConnections != 0 {
		t.Error("writer retained after missing rollback reply")
	}
	var receipts int
	if err := l.db.QueryRow("SELECT count(*) FROM ql_console.receipt").Scan(&receipts); err != nil || receipts != 0 || l.value() != "external" {
		t.Fatal("stale confirmation changed data or left a receipt", receipts, err)
	}
	l.api("query", session, SQL("SELECT id FROM demo_note WHERE id=42"), 200)
	next := l.confirmPayload(session, update)
	if l.api("confirm", session, next, 200)["state"] != "COMMITTED" || l.value() != "已核对" {
		t.Fatal("fresh confirmation failed after interrupted rollback reply")
	}
}
