package console

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestTargetCheckout(t *testing.T) {
	l := setup(t)
	tg := l.s.targets["demo"]
	pid := func(db *sql.DB, read bool) int {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: read})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		var id int
		if err = tx.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return id
	}
	reader, writer := pid(tg.ro, true), pid(tg.rw, false)
	time.Sleep(150 * time.Millisecond)
	if id := pid(tg.ro, true); id != reader {
		t.Errorf("healthy reader reconnected: %d -> %d", reader, id)
	}
	if id := pid(tg.rw, false); id != writer {
		t.Errorf("healthy writer reconnected: %d -> %d", writer, id)
	}
	// Demand for a second reader must be able to displace an idle writer.
	one, e := tg.ro.Conn(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer one.Close()
	two, e := tg.ro.Conn(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer two.Close()
	third, e := tg.rw.Conn(t.Context())
	if e == nil {
		third.Close()
		t.Fatal("third checkout admitted")
	}
	if e != capacity {
		t.Fatalf("third checkout returned %v", e)
	}
}

// The first stream carries the real PG query. Delay subsequent cancellation
// connections and propagation of the client close as on a congested route.
// No packet inspection, database credentials or proxy ports outside loopback.
func TestDelayedCancelReleasesReader(t *testing.T) {
	l := setup(t)
	tg := l.s.targets["demo"]
	raw, err := os.ReadFile(tg.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(string(raw))
	if err != nil || dsn.Hostname() != "127.0.0.1" {
		t.Fatal("loopback test database required")
	}
	upstream := dsn.Host
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		for n := 0; ; n++ {
			client, e := listener.Accept()
			if e != nil {
				return
			}
			workers.Add(1)
			go func(data bool) {
				defer workers.Done()
				defer client.Close()
				if !data {
					time.Sleep(300 * time.Millisecond)
				}
				server, e := net.DialTimeout("tcp", upstream, time.Second)
				if e != nil {
					return
				}
				defer server.Close()
				end := time.Now().Add(6 * time.Second)
				_ = client.SetDeadline(end)
				_ = server.SetDeadline(end)
				done := make(chan struct{})
				go func() { defer close(done); defer client.Close(); _, _ = io.Copy(client, server) }()
				_, _ = io.Copy(server, client)
				if data {
					time.Sleep(400 * time.Millisecond)
				}
				server.Close()
				<-done
			}(n == 0)
		}
	}()
	t.Cleanup(func() { listener.Close(); workers.Wait() })
	dsn.Host = listener.Addr().String()
	file := filepath.Join(t.TempDir(), "reader")
	if err = os.WriteFile(file, []byte(dsn.String()), 0600); err != nil {
		t.Fatal(err)
	}
	tg.ro.Close()
	tg.ro, err = connect(file, &quota{local: make(chan struct{}, 2), total: make(chan struct{}, 4)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tg.ro.Close() })
	checkCancelledReader(t, l)
}

// A previously authenticated backend must not extend a disabled role's access.
func TestPooledLoginRevoked(t *testing.T) {
	l := setup(t)
	tg := l.s.targets["demo"]
	session := l.open()
	l.api("query", session, SQL("SELECT id FROM demo_note"), 200)
	exec(t, l.db, "ALTER ROLE "+tg.reader+" NOLOGIN")
	w := call(l.s, "1", "query", session, `{"targetId":"demo","sql":"SELECT id FROM demo_note"}`)
	if w.Code < 400 {
		t.Fatal("reused reader ignored login revocation")
	}
}

func TestTargetPoolBudget(t *testing.T) {
	l := setup(t)
	cfg := l.s.cfg
	cfg.Revision++
	for _, id := range []string{"second", "third"} {
		tg := cfg.Targets[0]
		tg.ID = id
		for _, file := range []*string{&tg.ReadFile, &tg.WriteFile} {
			data, err := os.ReadFile(*file)
			if err != nil {
				t.Fatal(err)
			}
			*file = filepath.Join(t.TempDir(), "role")
			if err = os.WriteFile(*file, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		cfg.Targets = append(cfg.Targets, tg)
	}
	s, e := Open(t.Context(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	held := []*sql.Conn{}
	for _, id := range []string{"demo", "second", "third"} {
		tg := s.targets[id]
		for _, pool := range []*sql.DB{tg.ro, tg.rw} {
			c, e := pool.Conn(t.Context())
			if e != nil {
				t.Fatal("idle pools starved target", id, e)
			}
			c.Close()
		}
	}
	for _, id := range []string{"demo", "second"} {
		for _, db := range []*sql.DB{s.targets[id].ro, s.targets[id].rw} {
			c, e := db.Conn(t.Context())
			if e != nil {
				t.Fatal("global idle starvation", e)
			}
			defer c.Close()
			held = append(held, c)
		}
	}
	if fifth, e := s.targets["third"].ro.Conn(t.Context()); e != capacity {
		if fifth != nil {
			fifth.Close()
		}
		t.Fatalf("expected capacity at %d active checkouts, got %v", len(held), e)
	}
}

func TestReaderLoginRevokedBeforeConfirm(t *testing.T) {
	for _, mode := range []string{"disabled", "expired", "connect"} {
		t.Run(mode, func(t *testing.T) {
			l := setup(t)
			tg := l.s.targets["demo"]
			sess := l.open()
			body := l.confirmPayload(sess, update)
			switch mode {
			case "disabled":
				exec(t, l.db, "ALTER ROLE "+tg.reader+" NOLOGIN")
			case "expired":
				exec(t, l.db, "ALTER ROLE "+tg.reader+" VALID UNTIL '2000-01-01'")
			case "connect":
				exec(t, l.db, "GRANT CONNECT ON DATABASE "+tg.Database+" TO "+tg.writer+"; REVOKE CONNECT ON DATABASE "+tg.Database+" FROM PUBLIC")
			}
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			w := call(l.s, "1", "confirm", sess, string(data))
			var applied int
			if e := l.db.QueryRow("select count(*) from ql_console.receipt where state='APPLIED'").Scan(&applied); e != nil {
				t.Fatal(e)
			}
			if w.Code < 400 || applied != 0 || l.value() != "待核对" {
				t.Fatalf("after reader authorization loss: HTTP %d, receipts %d, changed %v", w.Code, applied, l.value() != "待核对")
			}
		})
	}
}

// Only invariant catalog text may survive a read. Keep actual rows, grants,
// bindings and generated business SQL out of the session's prepared statements.
func TestReadPlansOnlyForFixedCatalog(t *testing.T) {
	l := setup(t)
	s := l.open()
	tg := l.s.targets["demo"]
	stmt := SQL("SELECT note FROM demo_note WHERE id=42")
	for range 3 {
		l.api("query", s, stmt, 200)
	}
	rows, err := tg.ro.Query("SELECT statement,custom_plans+generic_plans FROM pg_prepared_statements WHERE name<>''")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var text string
		var count int
		if err := rows.Scan(&text, &count); err != nil {
			t.Fatal(err)
		}
		if text != tableSQL && text != columnSQL && text != pinSQL {
			t.Fatal("unexpected prepared statement")
		}
		if seen[text] || count < 6 {
			t.Fatalf("duplicate or unreused plan with %d executions", count)
		}
		seen[text] = true
	}
	if rows.Err() != nil || len(seen) != 3 {
		t.Fatalf("expected 3 reused catalog statements, found %d", len(seen))
	}
}

// Keep a known PID in a read transaction after the client has gone away.
// Observe that the cleanup probe waits for this PID, not unrelated readers.
func TestReaderDrain(t *testing.T) {
	l := setup(t)
	hold := func() (*sql.Tx, int) {
		t.Helper()
		tx, e := l.db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		var pid int
		if e = tx.QueryRow("SELECT pg_backend_pid() FROM demo_note WHERE id=42").Scan(&pid); e != nil {
			t.Fatal(e)
		}
		return tx, pid
	}
	_, _ = hold()
	reader, pid := hold()
	done := make(chan struct{})
	go func() { defer close(done); l.s.targets["demo"].waitForReader(pid, nil) }()
	select {
	case <-done:
		t.Fatal("cleanup finished before target PID released lock")
	case <-time.After(100 * time.Millisecond):
	}
	if err := reader.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("cleanup waited for unrelated reader")
	}
}

// The client-side cancellation deadline and server-side lock release are
// different events. A slow but responsive PG must still drain before return.
func TestReaderDrainAfterSlowCancel(t *testing.T) {
	l := setup(t)
	tx, err := l.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var pid int
	if err = tx.QueryRow("select pg_backend_pid() from demo_note where id=42").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	start := time.Now()
	go func() { defer close(done); l.s.targets["demo"].waitForReader(pid, nil) }()
	select {
	case <-done:
		t.Fatal("cleanup returned while the delayed reader still held the table")
	case <-time.After(1150 * time.Millisecond):
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Until(start.Add(2 * time.Second))):
		t.Fatal("cleanup exceeded cancellation budget")
	}
}

// A read may have just committed as its context is cancelled. If the pool
// reuses that backend, the probe must not wait on its own pg_locks scan.
func TestReaderDrainReusedConnection(t *testing.T) {
	l := setup(t)
	tg := l.s.targets["demo"]
	var pid int
	if err := tg.ro.QueryRow("SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err := tg.waitForReader(pid, nil); err != nil {
		t.Fatal("probe mistook its own locks for the cancelled query", err)
	}
}
