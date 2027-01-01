package console

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func SQL(stmt string) object { return object{"targetId": "demo", "sql": stmt} }

const update = "UPDATE public.demo_note SET note='已核对' WHERE id=42"

func (l *lab) confirmPayload(sess, stmt string) object {
	l.t.Helper()
	o := l.api("preview", sess, SQL(stmt), 200)
	if o["state"] != "PREVIEWED" {
		l.t.Fatalf("expected preview %+v", o)
	}
	b := SQL(stmt)
	b["operationId"] = o["operationId"]
	b["confirmation"] = o["confirmation"]
	return b
}
func (l *lab) value() string {
	var n string
	l.db.QueryRow("select note from public.demo_note where id=42").Scan(&n)
	return n
}
func TestRead(t *testing.T) {
	l := setup(t)
	sess := l.open()
	q := l.api("query", sess, SQL("select n.id,count(*) AS cnt from demo_note n join labels l on n.id=l.note_id group by n.id"), 200)
	if fmt.Sprint(q["rows"]) != "[[42 2]]" {
		t.Fatal(q)
	}
	for _, stmt := range []string{"select secret from masked", "select * from masked", "select * from demo_note where id in (select id from masked); delete from masked"} {
		b, _ := json.Marshal(SQL(stmt))
		if w := call(l.s, "1", "query", sess, string(b)); w.Code < 400 {
			t.Fatal("excess privileges")
		}
	}
	q = l.api("query", sess, SQL("select id from demo_note where id=99"), 200)
	if q["returned"] != float64(0) {
		t.Fatal(q)
	}
	exec(t, l.db, "INSERT INTO public.demo_note select i,'foo' from generate_series(100,599)i")
	for _, n := range []int{499, 500, 501} {
		q = l.api("query", sess, SQL(fmt.Sprintf("select id from demo_note ORDER BY id LIMIT %d", n)), 200)
		if q["truncated"] != (n > 500) || q["returned"] != float64(min(n, 500)) {
			t.Fatal(q["returned"], q["truncated"])
		}
	}
	exec(t, l.db, "UPDATE public.demo_note SET note=repeat('x',2200000) WHERE id=42")
	l.api("query", sess, SQL("select note from demo_note where id=42"), 413)
}
func TestPreview(t *testing.T) {
	l := setup(t)
	sess := l.open()
	for _, stmt := range []string{update, "DELETE FROM demo_note WHERE id=42", "INSERT INTO demo_note(id,note) VALUES(43,'ok')", "INSERT INTO log(note) VALUES('only')"} {
		p := l.api("preview", sess, SQL(stmt), 200)
		if len(p["changes"].([]any)) != 1 || p["confirmation"] == nil || l.value() != "待核对" {
			t.Fatal(stmt, p)
		}
	}
	var called bool
	if err := l.db.QueryRow("select is_called from public.log_id_seq").Scan(&called); err != nil || called {
		t.Fatal("sequence advanced")
	}
	exec(t, l.db, "INSERT INTO public.demo_note select i,'foo' from generate_series(100,201)i")
	for _, n := range []int{0, 1, 99, 100, 101} {
		stmt := fmt.Sprintf("delete from demo_note where id>=100 and id<%d", 100+n)
		code := 200
		if n > 100 {
			code = 422
		}
		p := l.api("preview", sess, SQL(stmt), code)
		if (p["confirmation"] != nil) != (n > 0 && n <= 100) {
			t.Fatalf("unexpected preview for %d rows", n)
		}
	}
}
func TestSingleUse(t *testing.T) {
	l := setup(t)
	s := l.open()
	b := l.confirmPayload(s, update)
	id := b["operationId"]
	l.api("cancel", s, object{"operationId": id}, 200)
	l.api("confirm", s, b, 409)
	b = l.confirmPayload(s, update)
	b["sql"] = "delete from demo_note where id=42"
	l.api("confirm", s, b, 409)
	b = l.confirmPayload(s, update)
	l.s.now = func() time.Time { return time.Now().Add(60 * time.Second) }
	l.api("confirm", s, b, 409)
	l.s.now = time.Now
	if l.value() != "待核对" {
		t.Fatal("stale confirm wrote data")
	}
}
func TestApplyAtomic(t *testing.T) {
	l := setup(t)
	s := l.open()
	b := l.confirmPayload(s, update)
	exec(t, l.db, "UPDATE demo_note SET note='external' WHERE id=42")
	l.api("confirm", s, b, 409)
	if l.value() != "external" {
		t.Fatal("external write lost")
	}
	exec(t, l.db, "INSERT INTO demo_note VALUES(43,'external')")
	b = l.confirmPayload(s, "UPDATE demo_note SET note='x' WHERE note='external'")
	exec(t, l.db, "UPDATE demo_note SET id=44 WHERE id=43")
	l.api("confirm", s, b, 409)
	if l.value() != "external" {
		t.Fatal("changed key set")
	}
	exec(t, l.db, "UPDATE demo_note SET note='unique' WHERE id=44; ALTER TABLE demo_note ADD UNIQUE(note)")
	// The deliberately added unique constraint is a reviewed schema change.
	cfg := l.s.cfg
	cfg.Revision++
	cfg.Targets[0].Tables[0].StructureVersion = pin(t, l.db, "demo_note")
	newService, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(newService.Close)
	l.s = newService
	s = l.open()
	b = l.confirmPayload(s, "UPDATE demo_note SET note='conflict' WHERE id IN (42,44)")
	l.api("confirm", s, b, 409)
	if l.value() != "external" {
		t.Fatal("partial update")
	}
	for _, stmt := range []string{update, "INSERT INTO public.demo_note(id,note) VALUES(43,'new')", "DELETE FROM demo_note WHERE id=43", "INSERT INTO public.log(note) VALUES('value')"} {
		b = l.confirmPayload(s, stmt)
		result := l.api("confirm", s, b, 200)
		if result["state"] != "COMMITTED" || result["affected"] != float64(1) {
			t.Fatal(result)
		}
	}
	if l.value() != "已核对" {
		t.Fatal("update not committed")
	}
}
func TestRace(t *testing.T) {
	l := setup(t)
	s := l.open()
	b := l.confirmPayload(s, "INSERT INTO log(note) VALUES('x')")
	data, _ := json.Marshal(b)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := call(l.s, "1", "confirm", s, string(data))
			if w.Code != 200 && w.Code != 202 && w.Code != 429 {
				t.Errorf("duplicate %d %s", w.Code, w.Body)
			}
		}()
	}
	wg.Wait()
	if r := l.api("confirm", s, b, 200); r["state"] != "COMMITTED" {
		t.Fatal(r)
	}
	var n int
	if err := l.db.QueryRow("SELECT count(*) FROM public.log").Scan(&n); err != nil || n != 1 {
		t.Fatalf("applied %d times", n)
	}
	hist := l.api("history", s, object{"limit": 1}, 200)
	out, _ := json.Marshal(hist)
	if strings.Contains(string(out), "VALUES") || strings.Contains(string(out), b["confirmation"].(string)) {
		t.Fatal("audit leaked inputs")
	}
}
