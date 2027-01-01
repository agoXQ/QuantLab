package engine

import (
	"fmt"
	"strings"
	"testing"
)

func catalog() []Table {
	return []Table{
		{Schema: "engine_test", Table: "demo_note", Columns: []Column{{Name: "id", Type: "int8", Insertable: true, NotNull: true}, {Name: "note", Type: "text", Insertable: true, Updatable: true}}, PrimaryKey: []string{"id"}, Actions: []string{"SELECT", "UPDATE", "INSERT", "DELETE"}},
		{Schema: "engine_test", Table: "tags", Columns: []Column{{Name: "id", Type: "int8"}, {Name: "note_id", Type: "int8"}}, Partial: true, Actions: []string{"SELECT"}},
	}
}
func parseTest(t *testing.T, s string, cat []Table) *Plan {
	t.Helper()
	p, err := Parse(s, cat)
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return p
}
func TestParse(t *testing.T) {
	q := parseTest(t, "SELECT x.id, COUNT(t.id) AS cnt FROM engine_test.demo_note x LEFT JOIN tags t ON x.id=t.note_id WHERE x.note='secret;1' GROUP BY x.id ORDER BY cnt DESC LIMIT 50; -- marker", catalog())
	if len(q.Tables) != 2 || q.Op != "SELECT" || !strings.Contains(q.sql, "$1") || strings.Contains(q.sql, "secret") || strings.Contains(q.sql, "cnt") || strings.Contains(q.sql, "marker") || !strings.Contains(fmt.Sprint(q.args), "secret;1") {
		t.Fatal("query must use canonical names and bound values")
	}
	for _, s := range []string{
		"select * from demo_note",
		"select note, id AS n from demo_note a where note like '%a%' or id > 10 order by id",
		"SELECT n.*,t.id FROM demo_note n INNER JOIN tags t ON n.id=t.note_id WHERE n.id IN (1,2) AND n.note IS NOT NULL",
		"SELECT MAX(id), min(note), count(*), avg(id), sum(id) FROM demo_note",
		"SELECT \"note\" AS display FROM demo_note WHERE note = 'x''y;z' /* ; */ LIMIT 0",
		"UPDATE demo_note SET note='新' WHERE id=42",
		"INSERT INTO demo_note (id,note) VALUES (43,'好'),(44,null)",
		"DELETE FROM demo_note WHERE id>=40 AND id<45",
		"UPDATE demo_note SET note=NULL WHERE id IN (1,2)",
	} {
		parseTest(t, s, catalog())
	}
}

func TestExplicitInsertDefaults(t *testing.T) {
	tabs := catalog()
	tabs[0].Columns[1].HasDefault = true
	if p, err := Parse("INSERT INTO demo_note(id) VALUES (1),(2)", tabs); err != errConstraint || p != nil {
		t.Errorf("omitted nullable default should fail before preview, got %v", err)
	}
	for _, stmt := range []string{
		"INSERT INTO demo_note(id,note) VALUES (1,'ok'),(2,DEFAULT)",
		"UPDATE demo_note SET note=DEFAULT WHERE id=1",
	} {
		if _, err := Parse(stmt, tabs); err == nil {
			t.Errorf("accepted %s", stmt)
		}
	}
	p := parseTest(t, "INSERT INTO demo_note(id,note) VALUES (1,'ok'),(2,NULL)", tabs)
	if p.values[1][1] != nil || len(p.fields) != 2 || p.fields[1].Name != "note" {
		t.Fatal("explicit NULL must remain a bound value")
	}
	parseTest(t, "UPDATE demo_note SET note=NULL WHERE id=1", tabs)
	parseTest(t, "DELETE FROM demo_note WHERE id=1", tabs)
	tabs[0].Columns[0].Generated = true
	tabs[0].Columns[0].HasDefault = true
	parseTest(t, "INSERT INTO demo_note(note) VALUES ('ok')", tabs)
	parseTest(t, "INSERT INTO demo_note(id) VALUES (1)", catalog())
}

func TestDeny(t *testing.T) {
	for _, s := range []string{
		"select id from demo_note; delete from demo_note", "SELECT * INTO another FROM demo_note", "select * from demo_note for update",
		"WITH v AS (DELETE FROM demo_note RETURNING *) SELECT * FROM demo_note", "SELECT (SELECT note FROM demo_note) FROM demo_note",
		"select id from tags union select id from demo_note", "select * from tags", "select note from demo_note where hidden=1", "SELECT note FROM demo_note ORDER BY hidden", "SELECT note FROM demo_note WHERE note=note", "SELECT pg_sleep(1) from tags", "select count(distinct id) from tags",
		"select id from demo_note n join tags t on n.id=t.note_id", "SELECT n.note FROM demo_note n JOIN tags t ON n.id=t.secret", "SELECT n.note FROM demo_note n JOIN tags t ON n.id=n.id",
		"SELECT note::text from demo_note", "SELECT note FROM demo_note WHERE id OPERATOR(pg_catalog.=) 1", "SELECT id FROM demo_note WHERE id=$1", "SELECT id from demo_note ORDER BY id USING <", "SELECT id from demo_note TABLESAMPLE SYSTEM(10)", "SELECT id FROM pg_catalog.demo_note",
		"UPDATE demo_note SET note='ok'", "UPDATE demo_note SET id=1 WHERE id=42", "DELETE FROM demo_note WHERE TRUE", "DELETE FROM demo_note WHERE 1=1", "DELETE FROM demo_note WHERE id=id", "DELETE FROM demo_note WHERE id=1 OR id=2", "DELETE FROM demo_note WHERE id IN(1,NULL)", "DELETE FROM demo_note WHERE id>=-9223372036854775808", "DELETE FROM demo_note WHERE id=1 RETURNING *",
		"INSERT INTO demo_note (id) VALUES(1) ON CONFLICT DO NOTHING", "INSERT INTO demo_note(id) SELECT id FROM tags", "INSERT INTO demo_note(id) VALUES (nextval('q'))", "DELETE FROM tags WHERE id=2",
		"select * from demo_note\x00", "select id FROM demo_note WHERE " + strings.Repeat("(", 40) + "id=1" + strings.Repeat(")", 40), strings.Repeat(" ", 16385) + "select * from demo_note",
	} {
		if _, err := Parse(s, catalog()); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}
func FuzzParse(f *testing.F) {
	for _, s := range []string{"SELECT * FROM demo_note", "SELECT count(*) FROM tags", "DELETE FROM demo_note WHERE id=1", "INSERT INTO demo_note(id) VALUES(1)", "UPDATE demo_note SET note=NULL WHERE id=1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := Parse(s, catalog())
		if err == nil && (p == nil || len(p.Tables) == 0) {
			t.Fatal("accepted without target")
		}
	})
}
