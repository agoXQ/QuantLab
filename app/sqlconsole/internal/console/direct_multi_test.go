package console

import (
	"fmt"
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
 GRANT UPDATE ON public.fresh TO `+tg.writer)
	}
	check := func() {
		t.Helper()
		for i, db := range dbs {
			id := cfg.Targets[i].ID
			var got string
			if e := db.db.QueryRow("SELECT note FROM public.fresh WHERE id=42").Scan(&got); e != nil || got != want[i] {
				t.Fatalf("target %s: expected %q, got %q (%v)", id, want[i], got, e)
			}
			result := a.api("query", session, object{"targetId": id, "sql": "SELECT note FROM fresh WHERE id=42"}, 200)
			if fmt.Sprint(result["rows"]) != "[["+want[i]+"]]" {
				t.Fatalf("wrong query result for %s: %v", id, result)
			}
		}
	}
	check()
	for i, tg := range cfg.Targets {
		after := want[i] + "-checked"
		body := object{"targetId": tg.ID, "sql": "UPDATE fresh SET note='" + after + "' WHERE id=42"}
		p := a.api("preview", session, body, 200)
		if p["state"] != "PREVIEWED" || p["affected"] != float64(1) || p["target"].(map[string]any)["targetId"] != tg.ID {
			t.Fatal("wrong preview target", p)
		}
		change := p["changes"].([]any)[0].(map[string]any)
		if change["before"].(map[string]any)["note"] != want[i] || change["after"].(map[string]any)["note"] != after {
			t.Fatal("wrong preview values", change)
		}
		check()
		body["operationId"], body["confirmation"] = p["operationId"], p["confirmation"]
		body["targetId"] = cfg.Targets[1-i].ID
		a.api("confirm", session, body, 403)
		check()
		body["targetId"] = tg.ID
		result := a.api("confirm", session, body, 200)
		if result["state"] != "COMMITTED" || result["affected"] != float64(1) {
			t.Fatal(result)
		}
		want[i] = after
		check()
		for j, db := range dbs {
			var found bool
			err := db.db.QueryRow("SELECT EXISTS (SELECT 1 FROM ql_console.receipt WHERE id=$1)", p["operationId"]).Scan(&found)
			if err != nil || found != (i == j) {
				t.Fatalf("unexpected receipt for %s in %s: %v (%v)", tg.ID, cfg.Targets[j].ID, found, err)
			}
		}
	}
}
