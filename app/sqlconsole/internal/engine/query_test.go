package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/lib/pq"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) *sql.Tx {
	t.Helper()
	dsn := os.Getenv("QL_SQL_TEST_DSN")
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/ql_test" || u.User.Username() != "ql_test" || u.RawQuery != "sslmode=disable" {
		t.Fatal("requires a disposable local ql_test via QL_SQL_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal("invalid isolated PostgreSQL connection")
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal("connect to isolated PostgreSQL failed")
	}
	t.Cleanup(func() { tx.Rollback() })
	var version int
	if err = tx.QueryRow("SHOW server_version_num").Scan(&version); err != nil || version/10000 != 16 {
		t.Fatal("requires isolated PostgreSQL 16")
	}
	_, err = tx.Exec(`
 SET LOCAL search_path=pg_catalog;
 SET LOCAL TimeZone='UTC';
 CREATE SCHEMA engine_test;
 CREATE TABLE engine_test.demo_note (id bigint PRIMARY KEY, note text);
 INSERT INTO engine_test.demo_note VALUES(42,'待核对');
 CREATE TABLE engine_test.tags (id bigint PRIMARY KEY, note_id bigint, hidden text);
 INSERT INTO engine_test.tags VALUES(1,42,'x'),(2,42,'y');
 CREATE TABLE engine_test.many(id bigint PRIMARY KEY,note text);
 INSERT INTO engine_test.many SELECT n,'row'||n FROM generate_series(1,501) n;
 CREATE TABLE engine_test.accounts(id bigint PRIMARY KEY, balance numeric(23,4),note varchar(4));
 INSERT INTO engine_test.accounts VALUES(9007199254740993,9007199254740993.1234,NULL);
 `)
	if err != nil {
		t.Fatal("fixture", err)
	}
	return tx
}
func fullCatalog() []Table {
	cats := catalog()
	many := catalog()[0]
	many.Table = "many"
	accounts := catalog()[0]
	accounts.Table = "accounts"
	accounts.Columns = append(accounts.Columns[:1], Column{Name: "balance", Type: "numeric", TypeMod: 4 + (23 << 16) + 4, Insertable: true, Updatable: true}, Column{Name: "note", Type: "varchar", TypeMod: 8, Insertable: true, Updatable: true})
	return append(cats, many, accounts)
}

func query(t *testing.T, tx *sql.Tx, s string) Query {
	t.Helper()
	q, e := parseTest(t, s, fullCatalog()).Query(context.Background(), tx)
	if e != nil {
		t.Fatalf("%s: %v", s, e)
	}
	return q
}

func TestPGQuery(t *testing.T) {
	tx := fixture(t)
	q := query(t, tx, "SELECT id,note FROM demo_note WHERE id=42")
	if len(q.Rows) != 1 || *q.Rows[0][1] != "待核对" {
		t.Fatal("fixture not returned")
	}
	q = query(t, tx, "SELECT n.id, count(t.id) AS cnt FROM demo_note n INNER JOIN tags t ON t.note_id=n.id GROUP BY n.id ORDER BY cnt DESC")
	if len(q.Rows) != 1 || *q.Rows[0][1] != "2" || q.Columns[1].Name != "cnt" {
		t.Fatal("bad group count")
	}
	q = query(t, tx, "SELECT n.id,t.id FROM demo_note n LEFT JOIN tags t ON t.note_id=n.id WHERE n.id=42 ORDER BY t.id")
	if len(q.Rows) != 2 || *q.Rows[1][0] != "42" || *q.Rows[1][1] != "2" || q.Columns[0].Name != q.Columns[1].Name {
		t.Fatal("duplicate name projection")
	}
	q = query(t, tx, "SELECT id, balance, note FROM accounts")
	if *q.Rows[0][0] != "9007199254740993" || *q.Rows[0][1] != "9007199254740993.1234" || q.Rows[0][2] != nil {
		t.Fatal("lost precision or null")
	}
	q = query(t, tx, "SELECT * FROM demo_note WHERE id=99")
	if q.Rows == nil || len(q.Rows) > 0 {
		t.Fatal("empty rows must be []")
	}
	for _, n := range []int{0, 1, 499, 500, 501, 505} {
		q = query(t, tx, fmt.Sprintf("SELECT * FROM many ORDER BY id LIMIT %d", n))
		if len(q.Rows) != min(500, n) || q.Truncated != (n > 500) {
			t.Fatalf("limit %d", n)
		}
	}
	q = query(t, tx, "SELECT * FROM many WHERE note LIKE 'row%' AND id IN(12,31,501) ORDER BY id DESC")
	if len(q.Rows) != 3 || *q.Rows[0][0] != "501" {
		t.Fatal("bad order or predicate")
	}
}
func TestPGSize(t *testing.T) {
	tx := fixture(t)
	p := parseTest(t, "SELECT * FROM many ORDER BY id", fullCatalog())
	for _, stmt := range []string{
		"UPDATE engine_test.many SET note=repeat('a',2097153) WHERE id=1",
		"UPDATE engine_test.many SET note=repeat(chr(10),1050000) WHERE id=1",
		"UPDATE engine_test.many SET note=repeat('&',1500)",
	} {
		if _, e := tx.Exec(stmt); e != nil {
			t.Fatal(e)
		}
		q, e := p.Query(context.Background(), tx)
		if !errors.Is(e, errSize) || !reflect.DeepEqual(q, Query{}) {
			t.Fatal("expected full rejection of oversized input", e, len(q.Rows))
		}
	}
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	q, e := p.Query(ctx, tx)
	if e == nil || len(q.Rows) != 0 {
		t.Fatal("cancelled query returned data")
	}
}
func TestDepthAndSize(t *testing.T) {
	_, err := Parse("SELECT id FROM many WHERE id IN ("+strings.Repeat("1,", 1000)+"2)", fullCatalog())
	if !errors.Is(err, errSize) {
		t.Fatal("AST size budget not enforced", err)
	}
}
