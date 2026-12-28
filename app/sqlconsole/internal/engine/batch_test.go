package engine

import (
	"errors"
	"slices"
	"testing"
)

func TestPGBatchStatements(t *testing.T) {
	tx := fixture(t)
	// Instrument this engine-only fixture to count statements, independently
	// of network latency. The console itself rejects tables with triggers.
	_, err := tx.Exec(`CREATE TABLE engine_test.calls(op text);
 CREATE FUNCTION engine_test.count_call() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
   INSERT INTO engine_test.calls VALUES(TG_OP);
   RETURN NULL;
 END $$;
 CREATE TRIGGER count_call AFTER UPDATE OR DELETE ON engine_test.many
 FOR EACH STATEMENT EXECUTE FUNCTION engine_test.count_call()`)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"UPDATE many SET note=NULL WHERE id>=1 AND id<=100",
		"DELETE FROM many WHERE id>=1 AND id<=100",
	} {
		p := parseTest(t, stmt, fullCatalog())
		changes := expectPreview(t, tx, p, 100)
		slices.Reverse(changes)
		if err := p.Apply(t.Context(), tx, changes); err != nil {
			t.Fatal(err)
		}
		var calls int
		if err := tx.QueryRow("SELECT count(*) FROM engine_test.calls WHERE op=$1", p.Op).Scan(&calls); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Errorf("%s used %d statements for 100 keys, want 1", p.Op, calls)
		}
	}
	var total, first int
	if err := tx.QueryRow("SELECT count(*),min(id) FROM engine_test.many").Scan(&total, &first); err != nil || total != 401 || first != 101 {
		t.Fatalf("unexpected remaining rows: count=%d first=%d err=%v", total, first, err)
	}
}

func TestPGBatchRejectMismatch(t *testing.T) {
	for _, name := range []string{"duplicate preview", "missing key", "missing row", "unexpected value", "wrong returned key", "extra row", "duplicate replacing missing"} {
		t.Run(name, func(t *testing.T) {
			tx := fixture(t)
			p := parseTest(t, "UPDATE many SET note='changed' WHERE id IN (1,2)", fullCatalog())
			changes := expectPreview(t, tx, p, 2)
			switch name {
			case "duplicate preview":
				changes[1] = changes[0]
			case "missing key":
				delete(changes[1].Key, "id")
			case "missing row":
				_, err := tx.Exec("DELETE FROM engine_test.many WHERE id=2")
				if err != nil {
					t.Fatal(err)
				}
			case "unexpected value":
				changes[1].After["note"] = nil
			case "wrong returned key":
				_, err := tx.Exec(`CREATE FUNCTION engine_test.change_key() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
   NEW.id := NEW.id + 1000;
   RETURN NEW;
 END $$;
 CREATE TRIGGER change_key BEFORE UPDATE ON engine_test.many
 FOR EACH ROW EXECUTE FUNCTION engine_test.change_key()`)
				if err != nil {
					t.Fatal(err)
				}
			case "extra row", "duplicate replacing missing":
				// Simulate invalid key metadata. Even equal row counts must not
				// allow a repeated returned key to substitute for a missing key.
				q := "ALTER TABLE engine_test.many DROP CONSTRAINT many_pkey; INSERT INTO engine_test.many VALUES(1,'other')"
				if name == "duplicate replacing missing" {
					q += "; DELETE FROM engine_test.many WHERE id=2"
				}
				if _, err := tx.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.Apply(t.Context(), tx, changes); !errors.Is(err, errStale) {
				t.Fatalf("expected stale batch, got %v", err)
			}
		})
	}
}

func TestPGBatchCompositePrecision(t *testing.T) {
	tx := fixture(t)
	_, err := tx.Exec(`CREATE TABLE engine_test.prices(code text, amount numeric(23,4), note text, PRIMARY KEY(amount,code));
 INSERT INTO engine_test.prices VALUES
   ('x''y',9007199254740993.1234,'old'), ('z',9007199254740993.1235,'old'),
   ('x''y',9007199254740993.1235,'keep'), ('z',9007199254740993.1234,'keep')`)
	if err != nil {
		t.Fatal(err)
	}
	tab := catalog()[0]
	tab.Table = "prices"
	tab.PrimaryKey = []string{"amount", "code"}
	tab.Columns = []Column{{Name: "code", Type: "text"}, {Name: "amount", Type: "numeric", TypeMod: 4 + (23 << 16) + 4}, {Name: "note", Type: "text", Updatable: true}}
	apply(t, tx, []Table{tab}, "UPDATE prices SET note='new' WHERE note='old'", 2)
	apply(t, tx, []Table{tab}, "DELETE FROM prices WHERE note='new'", 2)
	var kept int
	if err := tx.QueryRow("SELECT count(*) FROM engine_test.prices WHERE note='keep'").Scan(&kept); err != nil || kept != 2 {
		t.Fatalf("unrelated composite keys changed: %d (%v)", kept, err)
	}
}
