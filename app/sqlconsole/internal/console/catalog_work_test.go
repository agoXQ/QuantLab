package console

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/sqlconsole/migrations"
	"github.com/lib/pq"
)

// Count only relation metadata probes in these sequential HTTP requests.
// PostgreSQL still performs every authorization, lock and data operation.
type catalogProbe struct {
	driver.Connector
	calls map[string]int
}

type catalogProbeConn struct {
	pgConn
	probe *catalogProbe
}

func (p *catalogProbe) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := p.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return catalogProbeConn{conn.(pgConn), p}, nil
}

func (c catalogProbeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if query == tableSQL {
		c.probe.calls[fmt.Sprint(args[0].Value, ".", args[1].Value)]++
	}
	return c.pgConn.QueryContext(ctx, query, args)
}

func observeCatalog(t *testing.T, db **sql.DB, file string) map[string]int {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pq.NewConnector(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal("cannot open fixture connector")
	}
	calls := map[string]int{}
	_ = (*db).Close()
	*db = sql.OpenDB(&catalogProbe{conn, calls})
	(*db).SetMaxOpenConns(2)
	return calls
}

func TestCatalogWorkQueries(t *testing.T) {
	l := setup(t)
	sess := l.open()
	tg := l.s.targets["demo"]
	calls := observeCatalog(t, &tg.ro, tg.ReadFile)
	for _, tc := range []struct {
		name, stmt, rows string
		expected         map[string]int
	}{
		{"single", "SELECT id,note FROM public.demo_note ORDER BY id LIMIT 500", "[[42 待核对]]", map[string]int{"public.demo_note": 2}},
		{"self", "SELECT a.id FROM demo_note a JOIN public.demo_note b ON a.id=b.id", "[[42]]", map[string]int{"public.demo_note": 2}},
		{"join", "SELECT a.id,count(*) FROM demo_note a JOIN labels b ON a.id=b.note_id GROUP BY a.id", "[[42 2]]", map[string]int{"public.demo_note": 2, "public.labels": 2}},
	} {
		// Resolve each distinct relation once, then recheck it under lock.
		clear(calls)
		q := l.api("query", sess, SQL(tc.stmt), 200)
		if fmt.Sprint(q["rows"]) != tc.rows || !maps.Equal(calls, tc.expected) {
			t.Errorf("%s metadata %v, want %v with correct rows", tc.name, calls, tc.expected)
		}
	}
}

func TestCatalogWorkWrite(t *testing.T) {
	l := setup(t)
	sess := l.open()
	tg := l.s.targets["demo"]
	reads := observeCatalog(t, &tg.ro, tg.ReadFile)
	writes := observeCatalog(t, &tg.rw, tg.WriteFile)
	body := l.confirmPayload(sess, update)
	if !maps.Equal(reads, map[string]int{"public.demo_note": 2}) || len(writes) != 0 {
		t.Errorf("preview inspected reads %v writes %v, want only demo_note on reader", reads, writes)
	}
	clear(reads)
	clear(writes)
	result := l.api("confirm", sess, body, 200)
	if result["state"] != "COMMITTED" || result["operationId"] != body["operationId"] || result["affected"] != float64(1) || l.value() != "已核对" {
		t.Fatal("commit or readback mismatch")
	}
	one := map[string]int{"public.demo_note": 1}
	if !maps.Equal(writes, one) || (len(reads) > 0 && !maps.Equal(reads, one)) {
		t.Errorf("confirmation inspected writes %v reads %v, want a locked demo_note check and at most one matching read", writes, reads)
	}
}

func TestCatalogWorkAmbiguity(t *testing.T) {
	l := setup(t)
	tg := l.s.targets["demo"]
	exec(t, l.db, "CREATE SCHEMA secondary; CREATE TABLE secondary.demo_note(id bigint PRIMARY KEY,note text NOT NULL); INSERT INTO secondary.demo_note VALUES(84,'second'); GRANT USAGE ON SCHEMA secondary TO "+tg.reader+"; GRANT SELECT ON secondary.demo_note TO "+tg.reader)
	rule := Rule{Schema: "secondary", Table: "demo_note", Read: []string{"id", "note"}, PrimaryKey: []string{"id"}}
	if err := l.db.QueryRow("SELECT structure_version FROM (" + migrations.Pins + ") pins WHERE schema_name='secondary' AND table_name='demo_note'").Scan(&rule.StructureVersion); err != nil {
		t.Fatal(err)
	}
	cfg := l.s.cfg
	cfg.Revision++
	cfg.Targets[0].Tables = append(cfg.Targets[0].Tables, rule)
	svc, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	l.s = svc
	s := l.open()
	for _, tc := range []struct{ name, want string }{{"public", "[[42]]"}, {"secondary", "[[84]]"}} {
		q := l.api("query", s, SQL("SELECT id FROM "+tc.name+".demo_note"), 200)
		if fmt.Sprint(q["rows"]) != tc.want {
			t.Fatal("schema ignored")
		}
	}
	l.api("query", s, SQL("SELECT id FROM demo_note"), 403)
	l.api("preview", s, SQL("DELETE FROM demo_note WHERE id=42"), 403)
}

func TestCatalogWorkRecheck(t *testing.T) {
	l := setup(t)
	s := l.open()
	tg := l.s.targets["demo"]
	stmt := SQL("SELECT note FROM demo_note WHERE id=42")
	l.api("query", s, stmt, 200)
	exec(t, l.db, "REVOKE SELECT ON public.demo_note FROM "+tg.reader+"; GRANT SELECT(id) ON public.demo_note TO "+tg.reader)
	l.api("query", s, stmt, 403)
	l.api("preview", s, SQL(update), 403)
	l.api("query", s, SQL("SELECT id FROM demo_note WHERE id=42"), 200)
	exec(t, l.db, "GRANT SELECT ON public.demo_note TO "+tg.reader)
	l.api("query", s, stmt, 200)
	if l.value() != "待核对" {
		t.Fatal("unexpected write after access change")
	}
}
