package console

import (
	"fmt"
	"testing"
	"time"
)

// Exercise the real column-grant lock function path. A deliberately slow lock
// helper must be cut off early enough for PostgreSQL and the driver to unwind.
func TestLockReserve(t *testing.T) {
	l := setup(t)
	s := l.open()
	tg := l.s.targets["demo"]
	var oid int64
	if e := l.db.QueryRow("SELECT 'public.demo_note'::regclass::oid").Scan(&oid); e != nil {
		t.Fatal(e)
	}
	exec(t, l.db, fmt.Sprintf(`REVOKE UPDATE,DELETE ON public.demo_note FROM %[1]s;
 GRANT UPDATE(note) ON public.demo_note TO %[1]s;
 CREATE FUNCTION ql_console.lock_%[2]d() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
 BEGIN
 LOCK TABLE ONLY public.demo_note IN SHARE ROW EXCLUSIVE MODE NOWAIT;
 PERFORM pg_sleep(0.38);
 END $$;
 REVOKE ALL ON FUNCTION ql_console.lock_%[2]d() FROM PUBLIC;
 GRANT EXECUTE ON FUNCTION ql_console.lock_%[2]d() TO %[1]s;`, tg.writer, oid))
	var held time.Duration
	l.s.onLocked = func(d time.Duration) { held = d }
	b := l.confirmPayload(s, update)
	got := l.api("confirm", s, b, 504)
	if got["reason"] != "TIMEOUT" || held <= 0 || held > 500*time.Millisecond {
		t.Fatalf("no time left to unwind %v, %v", held, got)
	}
	var receipts int
	if e := l.db.QueryRow("SELECT count(*) FROM ql_console.receipt").Scan(&receipts); e != nil || receipts != 0 || l.value() != "待核对" {
		t.Error("timed out write was not rolled back")
	}
	if got := l.api("status", s, object{"operationId": b["operationId"]}, 200); got["state"] != "NOT_COMMITTED" {
		t.Error("wrong state", got)
	}
}
func TestConfirmHundred(t *testing.T) {
	l := setup(t)
	s := l.open()
	exec(t, l.db, "INSERT INTO demo_note SELECT n,'old' FROM generate_series(100,199)n")
	b := l.confirmPayload(s, "UPDATE demo_note SET note='new' WHERE id>=100 AND id<200")
	if got := l.api("confirm", s, b, 200); got["affected"] != float64(100) {
		t.Fatal(got)
	}
	var n int
	if err := l.db.QueryRow("SELECT count(*) FROM demo_note WHERE note='new'").Scan(&n); err != nil || n != 100 {
		t.Fatal("write limit boundary")
	}
}
