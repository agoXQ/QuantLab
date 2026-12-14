package breadth

import (
	"context"
	"database/sql"
	_ "github.com/lib/pq"
	"os"
	"testing"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T) *sql.DB {
	t.Helper()
	d := os.Getenv("BREADTH_TEST_DSN")
	if d == "" {
		t.Skip("disposable breadth_test required")
	}
	db, e := sql.Open("postgres", d)
	check(t, e)
	t.Cleanup(func() { db.Close() })
	var name string
	check(t, db.QueryRow("select current_database()").Scan(&name))
	if name != "breadth_test" {
		t.Fatal(name)
	}
	schema, e := os.ReadFile("../market_ingest/schema.sql")
	check(t, e)
	_, e = db.Exec(string(schema))
	check(t, e)
	_, e = db.Exec(`insert into market_ingest.session values('daoshare','2024-01-02',true) on conflict do nothing;
 insert into market_ingest.batch(source,dataset,trade_date,status,row_count) values('daoshare','daily','2024-01-02','complete',4) on conflict do nothing;
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close) values('daoshare','daily','2024-01-02','000001.SZ',10) on conflict do nothing;
 insert into market_ingest.stock_suspension values('daoshare','2024-01-02','000002.SZ','S','') on conflict do nothing`)
	check(t, e)
	return db
}
func TestCoverage(t *testing.T) {
	db := fixture(t)
	rows, e := Coverage(context.Background(), db, "2024-01-02", "2024-01-02")
	check(t, e)
	if len(rows) != 1 || rows[0].Expected != 4 || rows[0].Prices != 1 || rows[0].Suspended != 1 || rows[0].Ready {
		t.Fatalf("incomplete batch: %+v", rows)
	}
}
