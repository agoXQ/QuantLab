package engine

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func apply(t *testing.T, tx *sql.Tx, tabs []Table, s string, n int) {
	t.Helper()
	p := parseTest(t, s, tabs)
	changes := expectPreview(t, tx, p, n)
	if err := p.Apply(context.Background(), tx, changes); err != nil {
		t.Fatal("expected successful application", err)
	}
}
func TestPGApply(t *testing.T) {
	tx := fixture(t)
	tabs := generatedTable(t, tx)
	apply(t, tx, tabs, "INSERT INTO demo_note(id,note) VALUES(43,'new'),(44,null)", 2)
	apply(t, tx, tabs, "UPDATE demo_note SET note='已核对' WHERE id=42", 1)
	apply(t, tx, tabs, "DELETE FROM demo_note WHERE id=43", 1)
	q := query(t, tx, "SELECT * FROM demo_note ORDER BY id")
	if len(q.Rows) != 2 || *q.Rows[0][1] != "已核对" || *q.Rows[1][0] != "44" || q.Rows[1][1] != nil {
		t.Fatal("incorrect final rows")
	}
	apply(t, tx, tabs, "INSERT INTO autogen(note) VALUES('g1'),('g2')", 2)
	var first string
	if err := tx.QueryRow("SELECT note FROM engine_test.autogen WHERE id=1").Scan(&first); err != nil || first != "g1" {
		t.Fatal("wrong generated order", err)
	}
	apply(t, tx, tabs, "UPDATE accounts SET balance=1.25 WHERE id=9007199254740993", 1)
}
func TestPGApplyChecked(t *testing.T) {
	tx := fixture(t)
	tabs := generatedTable(t, tx)
	ctx := context.Background()
	p := parseTest(t, "INSERT INTO autogen(note) VALUES('only'),('only')", tabs)
	diff := expectPreview(t, tx, p, 2)
	if _, err := tx.Exec("SAVEPOINT before_apply"); err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(ctx, tx, diff); err == nil || errors.Is(err, errUnsupported) {
		t.Fatal("expected second row constraint rejection", err)
	}
	if _, err := tx.Exec("ROLLBACK TO SAVEPOINT before_apply"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow("SELECT count(*) FROM engine_test.autogen").Scan(&n); err != nil || n != 0 {
		t.Fatal("partial insert", err)
	}
	p = parseTest(t, "UPDATE demo_note SET note='x' WHERE id=42", tabs)
	diff = expectPreview(t, tx, p, 1)
	wrong := "wrong"
	diff[0].After["note"] = &wrong
	if err := p.Apply(ctx, tx, diff); !errors.Is(err, errStale) {
		t.Fatal("RETURNING mismatch ignored", err)
	}
}
func TestPGComposite(t *testing.T) {
	tx := fixture(t)
	_, err := tx.Exec("CREATE TABLE engine_test.multi(a bigint,b bigint,note text, PRIMARY KEY (b,a));INSERT INTO engine_test.multi VALUES(1,2,'a'),(2,1,'b'),(2,2,'z')")
	if err != nil {
		t.Fatal(err)
	}
	tab := catalog()[0]
	tab.Columns = []Column{{Name: "a", Type: "int8", Insertable: true}, {Name: "b", Type: "int8", Insertable: true}, {Name: "note", Type: "text", Insertable: true, Updatable: true}}
	tab.Table = "multi"
	tab.PrimaryKey = []string{"b", "a"}
	p := parseTest(t, "UPDATE multi SET note='ok' WHERE note IN ('a','b')", []Table{tab})
	changes := expectPreview(t, tx, p, 2)
	if *changes[0].Key["b"] != "1" || *changes[1].Key["b"] != "2" {
		t.Fatal("unstable key order")
	}
	if err = p.Apply(context.Background(), tx, changes); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = tx.QueryRow("SELECT count(*) FROM engine_test.multi WHERE note='ok'").Scan(&n); err != nil || n != 2 {
		t.Fatal("unexpected touched rows", err)
	}
}
