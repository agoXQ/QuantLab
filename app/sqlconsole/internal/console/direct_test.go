package console

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func directConfig(t *testing.T, l *lab) Config {
	t.Helper()
	b, err := json.Marshal(l.s.cfg)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err = json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	r := raw["targets"].([]any)[0].(map[string]any)
	delete(r, "tables")
	r["directSql"] = true
	r["readers"] = []string{}
	raw["revision"] = l.s.cfg.Revision + 1
	b, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err = decode(b, &cfg); err != nil {
		t.Fatalf("direct database configuration without table rules was rejected: %v", err)
	}
	return cfg
}

func directLab(t *testing.T) *lab {
	t.Helper()
	l := setup(t)
	cfg := directConfig(t, l)
	l.s.Close()
	s, e := Open(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	l.s = s
	return l
}

func TestDirectIDAndMode(t *testing.T) {
	l := setup(t)
	for _, bad := range []struct {
		admins, readers []string
		rules           []Rule
	}{
		{nil, nil, nil}, {[]string{"2"}, nil, nil}, {[]string{"1", "2"}, nil, nil}, {[]string{"1"}, []string{"2"}, nil}, {[]string{"1"}, nil, l.s.cfg.Targets[0].Tables},
	} {
		c := directConfig(t, l)
		r := &c.Targets[0]
		r.Admins, r.Readers, r.Tables = bad.admins, bad.readers, bad.rules
		if validate(c) == nil {
			t.Fatal("accepted ambiguous or non-admin access")
		}
	}
}

func directDenied(t *testing.T, l *lab, session, path, stmt string) {
	t.Helper()
	b, _ := json.Marshal(SQL(stmt))
	if w := call(l.s, "1", path, session, string(b)); w.Code != 403 && w.Code != 422 && w.Code != 400 {
		t.Fatalf("expected denial: %s: %d %s", stmt, w.Code, w.Body)
	}
}

func TestDirectDiscovery(t *testing.T) {
	l := directLab(t)
	s := l.open()
	tg := l.s.targets["demo"]
	if w := call(l.s, "2", "open", "", "{}"); w.Code != 403 {
		t.Fatal("other actor opened direct mode")
	}
	exec(t, l.db, "CREATE TABLE public.fresh(id bigint PRIMARY KEY,note text); INSERT INTO public.fresh VALUES (7,'sample')")
	directDenied(t, l, s, "query", "SELECT * FROM public.fresh")
	exec(t, l.db, "GRANT SELECT ON public.fresh TO "+tg.reader)
	q := l.api("query", s, SQL("SELECT * FROM public.fresh"), 200)
	if fmt.Sprint(q["rows"]) != "[[7 sample]]" {
		t.Fatal(q)
	}
	directDenied(t, l, s, "preview", "DELETE FROM public.fresh WHERE id=7")
	directDenied(t, l, s, "query", "SELECT secret FROM public.masked")
	directDenied(t, l, s, "query", "SELECT * FROM ql_console.receipt")
	directDenied(t, l, s, "query", "DELETE FROM public.fresh WHERE id=7")
	exec(t, l.db, "REVOKE SELECT ON public.fresh FROM "+tg.reader)
	directDenied(t, l, s, "query", "SELECT * FROM public.fresh")
	exec(t, l.db, "CREATE SCHEMA mcp; CREATE TABLE mcp.clients(id bigint PRIMARY KEY, note text); GRANT USAGE ON SCHEMA mcp TO "+tg.reader+"; GRANT SELECT ON mcp.clients TO "+tg.reader)
	directDenied(t, l, s, "query", "SELECT * FROM mcp.clients")
	c := fmt.Sprint(l.api("catalog", s, object{"targetId": "demo"}, 200))
	if strings.Contains(c, "fresh") || strings.Contains(c, "clients") || strings.Contains(c, "secret") || !strings.Contains(c, "demo_note") {
		t.Fatal(c)
	}
}

func TestDirectNativeWrites(t *testing.T) {
	l := directLab(t)
	tg := l.s.targets["demo"]
	s := l.open()
	exec(t, l.db, "CREATE TABLE public.fresh(id bigint PRIMARY KEY,note text DEFAULT 'd'); GRANT SELECT ON public.fresh TO "+tg.reader+","+tg.writer+"; GRANT INSERT,UPDATE,DELETE ON public.fresh TO "+tg.writer)
	value := func() string {
		var v string
		if err := l.db.QueryRow("SELECT coalesce(max(note),'absent') FROM public.fresh").Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := l.api("preview", s, SQL("INSERT INTO fresh(id) VALUES(7)"), 409); v["reason"] != "CONSTRAINT" {
		t.Fatal(v)
	}
	for _, step := range []struct{ sql, before, after string }{
		{"INSERT INTO fresh(id,note) VALUES(7,'one')", "absent", "one"},
		{"UPDATE fresh SET note='two' WHERE id=7", "one", "two"},
		{"DELETE FROM fresh WHERE id=7", "two", "absent"},
	} {
		payload := l.confirmPayload(s, step.sql)
		if value() != step.before {
			t.Fatal("preview wrote data")
		}
		l.api("cancel", s, object{"operationId": payload["operationId"]}, 200)
		if value() != step.before {
			t.Fatal("cancel wrote data")
		}
		payload = l.confirmPayload(s, step.sql)
		l.api("confirm", s, payload, 200)
		if value() != step.after {
			t.Fatal("confirmed value mismatch")
		}
	}
}

func TestDirectRecheck(t *testing.T) {
	l := directLab(t)
	s := l.open()
	tg := l.s.targets["demo"]
	// ALTER DEFAULT changes neither columns nor current values. It must still
	// invalidate a snapshot even when the UPDATE does not use that default.
	exec(t, l.db, "ALTER TABLE demo_note ALTER COLUMN note SET DEFAULT 'first'")
	b := l.confirmPayload(s, update)
	exec(t, l.db, "ALTER TABLE demo_note ALTER COLUMN note SET DEFAULT 'second'")
	l.api("confirm", s, b, 409)
	if l.value() != "待核对" {
		t.Fatal("schema change was not detected")
	}
	b = l.confirmPayload(s, update)
	exec(t, l.db, "REVOKE UPDATE ON public.demo_note FROM "+tg.writer)
	l.api("confirm", s, b, 409)
	if l.value() != "待核对" {
		t.Fatal("revocation ignored")
	}
	directDenied(t, l, s, "preview", update)
	exec(t, l.db, "CREATE TABLE public.no_key(id int, note text); GRANT SELECT ON public.no_key TO "+tg.reader+","+tg.writer+"; GRANT UPDATE,DELETE ON public.no_key TO "+tg.writer)
	directDenied(t, l, s, "preview", "DELETE FROM no_key WHERE id=2")
	exec(t, l.db, "CREATE TABLE public.child(id int PRIMARY KEY, pid bigint REFERENCES public.demo_note(id) ON DELETE CASCADE)")
	directDenied(t, l, s, "preview", "DELETE FROM demo_note WHERE id=42")
}

func TestDirectLargeCatalog(t *testing.T) {
	l := directLab(t)
	s := l.open()
	tg := l.s.targets["demo"]
	var ddl strings.Builder
	// 77 user tables in the largest observed database; include all 4 originals.
	for j := 0; j < 73; j++ {
		fmt.Fprintf(&ddl, "CREATE TABLE public.extra_%02d(id bigint PRIMARY KEY, note text DEFAULT 'd');", j)
	}
	fmt.Fprintf(&ddl, "GRANT SELECT ON ALL TABLES IN SCHEMA public TO %s,%s; GRANT INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO %s", tg.reader, tg.writer, tg.writer)
	exec(t, l.db, ddl.String())
	start := time.Now()
	data := l.api("catalog", s, object{"targetId": "demo"}, 200)
	if n := len(data["tables"].([]any)); n != 77 {
		t.Fatalf("missing tables, got %d", n)
	}
	t.Logf("77 tables in %s", time.Since(start))
	directDenied(t, l, s, "query", "SELECT secret FROM masked")
	directDenied(t, l, s, "preview", "DELETE FROM masked WHERE id=1")
}
