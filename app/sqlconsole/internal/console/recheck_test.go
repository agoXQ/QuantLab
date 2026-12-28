package console

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestReaderRevokedBetweenPreviewAndConfirm(t *testing.T) {
	l := setup(t)
	s := l.open()
	body := l.confirmPayload(s, update)
	var role string
	if e := l.s.targets["demo"].ro.QueryRow("SELECT current_user").Scan(&role); e != nil {
		t.Fatal(e)
	}
	exec(t, l.db, "REVOKE SELECT ON demo_note FROM "+role+"; GRANT SELECT(id) ON demo_note TO "+role)
	if l.value() != "待核对" {
		t.Fatal("bad fixture")
	}
	var n int
	b, _ := json.Marshal(body)
	w := call(l.s, "1", "confirm", s, string(b))
	if w.Code != 403 && w.Code != 409 {
		t.Errorf("unexpected confirmation response %d", w.Code)
	}
	if e := l.db.QueryRow("SELECT count(*) FROM ql_console.receipt").Scan(&n); e != nil || n != 0 || l.value() != "待核对" {
		t.Errorf("write after reader privilege loss, receipts %d", n)
	}
}

func (l *lab) accept(sess string, body object) (request, intent) {
	l.t.Helper()
	q := request{Path: "confirm", Actor: "1", Session: l.s.digest(sess), Token: strings.Repeat("f", 64), RequestID: newID(), TargetID: "demo", ID: body["operationId"].(string), SQL: body["sql"].(string), Confirmation: body["confirmation"].(string)}
	i, e := l.s.authorizeIntent(context.Background(), q)
	if e != nil || i == nil {
		l.t.Fatal(e)
	}
	return q, *i
}
func TestUnverifiedPrimary(t *testing.T) {
	l := setup(t)
	s := l.open()
	q, i := l.accept(s, l.confirmPayload(s, update))
	ctx := context.Background()
	t1 := l.s.targets["demo"]
	// Model a restored database without its reviewed instance attestation.
	exec(t, l.db, "DROP TABLE IF EXISTS ql_console.instance")
	if got := l.s.probe(ctx, i); got != "UNKNOWN" {
		t.Errorf("unverified primary closed request: %s", got)
	}
	if done, _ := l.s.applyTarget(ctx, q, t1, i); done {
		t.Error("write without verified generation")
	}
	var n int
	if e := l.db.QueryRow("SELECT count(*) FROM ql_console.receipt").Scan(&n); e != nil || n != 0 {
		t.Errorf("unexpected receipts %d", n)
	}
}

func TestSerialPreview(t *testing.T) {
	l := setup(t)
	tg := l.s.targets["demo"]
	var rd, wr string
	if e := tg.ro.QueryRow("SELECT current_user").Scan(&rd); e != nil {
		t.Fatal(e)
	}
	if e := tg.rw.QueryRow("SELECT current_user").Scan(&wr); e != nil {
		t.Fatal(e)
	}
	exec(t, l.db, "CREATE TABLE public.serial_log (id bigserial PRIMARY KEY,note text NOT NULL); GRANT SELECT ON serial_log TO "+rd+","+wr+"; GRANT INSERT (note),DELETE ON serial_log TO "+wr+"; GRANT USAGE ON SEQUENCE serial_log_id_seq TO "+wr)
	cfg := l.s.cfg
	cfg.Revision++
	cfg.Targets[0].Tables = append(cfg.Targets[0].Tables, Rule{Schema: "public", Table: "serial_log", Read: []string{"id", "note"}, Insert: []string{"note"}, PrimaryKey: []string{"id"}, StructureVersion: pin(t, l.db, "serial_log")})
	svc, e := Open(t.Context(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(svc.Close)
	l.s = svc
	sess := l.open()
	body := l.confirmPayload(sess, "INSERT INTO serial_log(note) VALUES('ok')")
	var used bool
	if e := l.db.QueryRow("SELECT is_called FROM serial_log_id_seq").Scan(&used); e != nil || used {
		t.Fatal("sequence advanced at preview")
	}
	l.api("confirm", sess, body, 200)
	var n int64
	if e := l.db.QueryRow("SELECT id FROM public.serial_log WHERE note='ok'").Scan(&n); e != nil || n != 1 {
		t.Fatal("generated serial not committed")
	}
}
