package console

import (
	"context"
	"testing"
)

func TestHistoryOrdering(t *testing.T) {
	l := setup(t)
	s := l.open()
	ctx := context.Background()
	// Simulate commits arriving out of ID order at one microsecond timestamp.
	for _, end := range []string{"2", "1"} {
		id := "00000000-0000-0000-0000-00000000000" + end
		if _, e := l.s.ctl.ExecContext(ctx, `INSERT INTO ql_console.event(id,actor,target,policy,schema_name,table_name,action,state,request_id,created_at,grants)
 VALUES($1,'1','demo',$2,'','','UNKNOWN','DENIED',$1,'2020-01-01','{}')`, id, l.s.scope("1", l.s.targets["demo"])); e != nil {
			t.Fatal(e)
		}
	}
	first := l.api("history", s, object{"limit": 1}, 200)
	if first["items"].([]any)[0].(object)["operationId"] != "00000000-0000-0000-0000-000000000002" {
		t.Error("newest ID must sort first on timestamp tie")
	}
	second := l.api("history", s, object{"limit": 1, "cursor": first["nextCursor"]}, 200)
	if second["items"].([]any)[0].(object)["operationId"] != "00000000-0000-0000-0000-000000000001" || second["nextCursor"] != nil {
		t.Error("cursor skipped ID")
	}
	l.api("history", s, object{"cursor": "tampered"}, 403)
}
func TestUntrustedReceiptTable(t *testing.T) {
	l := setup(t)
	s := l.open()
	q, i := l.accept(s, l.confirmPayload(s, update))
	tg := l.s.targets["demo"]
	exec(t, l.db, "GRANT UPDATE(generation) ON ql_console.instance TO "+tg.writer)
	if done, _ := l.s.applyTarget(t.Context(), q, tg, i); done || l.value() != "待核对" {
		t.Error("executed with mutable witness")
	}
}
func TestRevokedWorkspace(t *testing.T) {
	l := setup(t)
	s := l.open()
	b := l.confirmPayload(s, update)
	// The gateway has authenticated the same identity. SQL permission was removed.
	l.s.targets["demo"].Admins = nil
	l.api("revoke", s, object{}, 200)
	l.api("revoke", s, object{}, 200)
	var state, proof string
	if e := l.s.ctl.QueryRow("SELECT state,confirmation_hash FROM ql_console.intent WHERE id=$1", b["operationId"]).Scan(&state, &proof); e != nil || state != "CANCELLED" || proof != "" {
		t.Fatal("confirmation survived logout")
	}
}
func TestConflictAndRetryLimit(t *testing.T) {
	l := setup(t)
	s := l.open()
	ctx := t.Context()
	_, i := l.accept(s, l.confirmPayload(s, update))
	t1 := l.s.targets["demo"]
	tx, e := writeTx(ctx, t1)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	mismatch := i
	mismatch.Actor = "99"
	if ok, e := mismatch.insertReceipt(ctx, tx, "APPLIED"); e != nil || !ok {
		t.Fatal("fixture")
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	for range 7 {
		exec(t, l.s.ctl, "UPDATE ql_console.intent SET next_check=clock_timestamp() WHERE state IN ('EXECUTING','UNKNOWN')")
		if e := l.s.Reconcile(ctx); e != nil {
			t.Fatal(e)
		}
	}
	var attempts int
	if e := l.s.ctl.QueryRow("SELECT attempts FROM ql_console.intent WHERE id=$1", i.ID).Scan(&attempts); e != nil || attempts != 6 {
		t.Errorf("automatic attempts %d", attempts)
	}
	if got := l.api("status", s, object{"operationId": i.ID}, 202); got["state"] != "UNKNOWN" {
		t.Fatal("conflicting receipt declared final")
	}
	b := l.confirmPayload(s, update)
	if got := l.api("confirm", s, b, 409); got["reason"] != "BUSY" {
		t.Fatal("same table not blocked")
	}
	if l.value() != "待核对" {
		t.Fatal("unexpected DML")
	}
}
