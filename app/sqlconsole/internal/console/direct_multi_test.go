package console

import (
	"database/sql"
	"fmt"
	"reflect"
	"testing"
)

func TestDirectMultiDatabase(t *testing.T) {
	a, b := setup(t), setup(t)
	// Keep a single control store, with the two target databases and their
	// independently provisioned reader/writer accounts.
	cfg := a.s.cfg
	cfg.Revision++
	cfg.Targets = []Target{a.s.cfg.Targets[0], b.s.cfg.Targets[0]}
	cfg.Targets[1].ID = "second"
	exec(t, b.db, "UPDATE ql_console.instance SET target='second' WHERE singleton")
	for i := range cfg.Targets {
		tg := &cfg.Targets[i]
		tg.DirectSQL, tg.Readers, tg.Tables, tg.Admins = true, nil, nil, []string{"1"}
	}
	s, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	a.s = s
	session := a.open()
	if w := call(s, "2", "open", "", "{}"); w.Code != 403 {
		t.Fatal("secondary actor gained access to direct targets")
	}

	// Both relations appear after the workspace opens. Give them the same
	// name, primary key and structure, but different business values.
	dbs := []*lab{a, b}
	want := []string{"left", "right"}
	for i, db := range dbs {
		tg := s.targets[cfg.Targets[i].ID]
		exec(t, db.db, `CREATE TABLE public.fresh(id bigint PRIMARY KEY, note text DEFAULT 'initial');
 INSERT INTO public.fresh VALUES (42,'`+want[i]+`');
 GRANT SELECT ON public.fresh TO `+tg.reader+","+tg.writer+`;
 GRANT INSERT,UPDATE,DELETE ON public.fresh TO `+tg.writer)
	}
	// An empty expected note denotes an absent row. Explicitly check no rows,
	// so a NULL or an empty value cannot masquerade as a successful delete.
	check := func(operationID any, committedTarget int) {
		t.Helper()
		for i, db := range dbs {
			id := cfg.Targets[i].ID
			var got string
			err := db.db.QueryRow("SELECT note FROM public.fresh WHERE id=42").Scan(&got)
			rows := "[[" + want[i] + "]]"
			if want[i] == "" {
				if err != sql.ErrNoRows {
					t.Fatalf("expected 42 absent in %s, got %q (%v)", id, got, err)
				}
				rows = "[]"
			} else if err != nil || got != want[i] {
				t.Fatalf("target %s: expected %q, got %q (%v)", id, want[i], got, err)
			}
			result := a.api("query", session, object{"targetId": id, "sql": "SELECT note FROM fresh WHERE id=42"}, 200)
			if fmt.Sprint(result["rows"]) != rows {
				t.Fatalf("wrong query result for %s: %v", id, result)
			}
			if operationID != nil {
				var found bool
				err := db.db.QueryRow("SELECT EXISTS (SELECT 1 FROM ql_console.receipt WHERE id=$1)", operationID).Scan(&found)
				if err != nil || found != (i == committedTarget) {
					t.Fatalf("unexpected receipt in %s: %v (%v)", id, found, err)
				}
			}
		}
	}
	note := func(value string) any {
		if value == "" {
			return nil
		}
		return map[string]any{"note": value}
	}
	check(nil, -1)
	for i, tg := range cfg.Targets {
		updated, inserted := want[i]+"-checked", want[i]+"-added"
		for _, step := range []struct{ action, sql, after string }{
			{"UPDATE", "UPDATE fresh SET note='" + updated + "' WHERE id=42", updated},
			{"DELETE", "DELETE FROM fresh WHERE id=42", ""},
			{"INSERT", "INSERT INTO fresh(id,note) VALUES (42,'" + inserted + "')", inserted},
		} {
			preview := func() object {
				t.Helper()
				body := object{"targetId": tg.ID, "sql": step.sql}
				p := a.api("preview", session, body, 200)
				if p["state"] != "PREVIEWED" || p["affected"] != float64(1) || p["action"] != step.action || p["target"].(map[string]any)["targetId"] != tg.ID {
					t.Fatal("wrong preview target or action", p)
				}
				change := p["changes"].([]any)[0].(map[string]any)
				if change["key"].(map[string]any)["id"] != "42" || !reflect.DeepEqual(change["before"], note(want[i])) || !reflect.DeepEqual(change["after"], note(step.after)) {
					t.Fatal("wrong preview key or values", change)
				}
				check(p["operationId"], -1)
				body["operationId"], body["confirmation"] = p["operationId"], p["confirmation"]
				return body
			}
			cancelled := preview()
			cancel := a.api("cancel", session, object{"operationId": cancelled["operationId"]}, 200)
			if cancel["state"] != "CANCELLED" || cancel["targetId"] != tg.ID {
				t.Fatal("unexpected cancellation", cancel)
			}
			a.api("confirm", session, cancelled, 409)
			check(cancelled["operationId"], -1)

			body := preview()
			body["targetId"] = cfg.Targets[1-i].ID
			a.api("confirm", session, body, 403)
			check(body["operationId"], -1)
			body["targetId"] = tg.ID
			result := a.api("confirm", session, body, 200)
			if result["state"] != "COMMITTED" || result["affected"] != float64(1) || result["targetId"] != tg.ID {
				t.Fatal(result)
			}
			want[i] = step.after
			check(body["operationId"], i)
		}
	}
}

// A second unavailable database must not hide a completed change in the first.
// The target comes from the control store, never an extra client parameter.
func TestDirectStatusIsolated(t *testing.T) {
	first, second := setup(t), setup(t)
	cfg := first.s.cfg
	cfg.Revision++
	cfg.Targets = []Target{first.s.cfg.Targets[0], second.s.cfg.Targets[0]}
	cfg.Targets[1].ID = "second"
	for i := range cfg.Targets {
		tg := &cfg.Targets[i]
		tg.DirectSQL, tg.Readers, tg.Tables = true, nil, nil
	}
	s, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	first.s = s
	session := first.open()
	b := first.confirmPayload(session, update)
	first.api("confirm", session, b, 200)
	if err := s.targets["second"].ro.Close(); err != nil {
		t.Fatal(err)
	}
	id := object{"operationId": b["operationId"]}
	status := first.api("status", session, id, 200)
	if status["state"] != "COMMITTED" || status["targetId"] != "demo" {
		t.Fatal("missing receipt from reachable database")
	}
	exec(t, first.db, "REVOKE SELECT ON public.demo_note FROM "+s.targets["demo"].reader)
	first.api("status", session, id, 403)
}
