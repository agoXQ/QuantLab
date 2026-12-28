package console

import (
	"encoding/json"
	"testing"
)

func TestDirectScopeAcrossRestart(t *testing.T) {
	l := directLab(t)
	session := l.open()
	q, i := l.accept(session, l.confirmPayload(session, update))
	// Simulate a restart after the target commits but before reporting success.
	if applied, err := l.s.applyTarget(t.Context(), q, l.s.targets["demo"], i); err != nil || !applied {
		t.Fatalf("expected target commit: %v", err)
	}
	reopen := func(tables []Rule) {
		t.Helper()
		cfg := l.s.cfg
		l.s.Close()
		cfg.Targets[0].Tables = tables
		s, err := Open(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		l.s = s
		session = l.open()
	}
	check := func(state string, code int) {
		t.Helper()
		items := l.api("history", session, object{}, 200)["items"].([]any)
		if len(items) != 1 || items[0].(object)["operationId"] != i.ID || items[0].(object)["state"] != state {
			t.Errorf("expected %s operation in history after restart, got %d entries", state, len(items))
		}
		op := l.api("status", session, object{"operationId": i.ID, "resolvePending": true}, code)
		if op["operationId"] != i.ID || op["state"] != state {
			t.Fatalf("expected original operation in state %s", state)
		}
	}
	reopen([]Rule{})
	check("EXECUTING", 202)
	exec(t, l.s.ctl, "UPDATE ql_console.intent SET next_check=clock_timestamp() WHERE state='EXECUTING'")
	if err := l.s.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	check("COMMITTED", 200)
	reopen(nil)
	check("COMMITTED", 200)

	legacy := *l.s.targets["demo"]
	legacy.DirectSQL = false
	if l.s.scope("1", &legacy) == i.Policy {
		t.Fatal("direct operation shared a visibility scope with an empty legacy policy")
	}
}

func TestDirectProtectedEntitlements(t *testing.T) {
	l := directLab(t)
	session := l.open()
	tg := l.s.targets["demo"]
	exec(t, l.db, "CREATE SCHEMA mcp; GRANT USAGE ON SCHEMA mcp TO "+tg.reader+","+tg.writer)
	protected := []string{"mcp.compute_limits", "public.backtest_evidence_access"}
	// Even granting all columns on these tables must not expose permissions.
	// A same-named business table in a different schema remains discoverable.
	for _, relation := range append(protected, "public.compute_limits") {
		exec(t, l.db, "CREATE TABLE "+relation+"(id bigint PRIMARY KEY, note text); "+
			"INSERT INTO "+relation+" VALUES(1,'test'); "+
			"GRANT SELECT ON "+relation+" TO "+tg.reader+","+tg.writer+"; "+
			"GRANT UPDATE ON "+relation+" TO "+tg.writer)
	}
	tables := l.api("catalog", session, object{"targetId": "demo"}, 200)["tables"].([]any)
	visible := map[string]bool{}
	for _, item := range tables {
		tab := item.(object)
		visible[tab["schema"].(string)+"."+tab["table"].(string)] = true
	}
	if !visible["public.compute_limits"] {
		t.Error("ordinary business table hidden by an unrelated protected name")
	}
	for _, relation := range protected {
		if visible[relation] {
			t.Errorf("protected entitlement %s visible in catalog", relation)
		}
		for path, stmt := range map[string]string{
			"query":   "SELECT id FROM " + relation,
			"preview": "UPDATE " + relation + " SET note='changed' WHERE id=1",
		} {
			body, err := json.Marshal(SQL(stmt))
			if err != nil {
				t.Fatal(err)
			}
			if w := call(l.s, "1", path, session, string(body)); w.Code != 403 {
				t.Errorf("%s of %s returned %d, expected 403", path, relation, w.Code)
			}
		}
	}
}
