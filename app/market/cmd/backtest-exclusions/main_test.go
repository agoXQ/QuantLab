package main

import (
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"

	pg "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

func directory(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("QL_TEST_PG")
	if url == "" {
		t.Skip("requires isolated QL_TEST_PG")
	}
	admin, e := sql.Open("postgres", url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "flag_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = admin.Exec("create schema " + schema); e != nil {
		t.Fatal(e)
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	if !strings.HasPrefix(url, "postgres") {
		sep = " "
	}
	db, e := sql.Open("postgres", url+sep+"search_path="+schema)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		db.Close()
		defer admin.Close()
		if _, e := admin.Exec("drop schema " + schema + " cascade"); e != nil {
			t.Error(e)
		}
	})
	if e = pg.EnsureSchema(t.Context(), db); e != nil {
		t.Fatal(e)
	}
	return db
}
func sqlRun(t *testing.T, db *sql.DB, s string, args ...any) {
	t.Helper()
	if _, e := db.Exec(s, args...); e != nil {
		t.Fatal(e)
	}
}
func count(t *testing.T, db *sql.DB, q string, want int) {
	t.Helper()
	var n int
	if e := db.QueryRow("select count(*) from " + q).Scan(&n); e != nil || n != want {
		t.Fatalf("%s: count=%d want=%d err=%v", q, n, want, e)
	}
}
func populate(t *testing.T, db *sql.DB) {
	for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n")[1:] {
		sqlRun(t, db, "insert into security(stock_code,exchange,listing_date,status) values($1,$2,'2018-01-01','DELISTED')", line[:6], map[string]string{"SZ": "SZSE", "SH": "SSE", "BJ": "BSE"}[line[7:9]])
	}
}
func TestImport(t *testing.T) {
	db := directory(t)
	count(t, db, "information_schema.columns where table_schema=current_schema() and table_name='security' and column_name='backtest_excluded' and is_nullable='NO' and column_default='false'", 1)
	ctx := t.Context()
	if _, e := run(ctx, db, "init", "", list); e == nil {
		t.Fatal("empty directory accepted")
	}
	populate(t, db)
	sqlRun(t, db, "insert into security(stock_code,backtest_excluded) values('600000',true)")
	for _, bad := range [][]byte{append([]byte("extra"), list...), []byte(strings.Replace(string(list), "000792.SZ", "000022.SZ", 1))} {
		if _, e := run(ctx, db, "init", "", bad); e == nil {
			t.Fatal("invalid file accepted")
		}
	}
	sqlRun(t, db, "update security set exchange='BSE' where stock_code='600145'")
	if _, e := run(ctx, db, "init", "", list); e == nil || !strings.Contains(e.Error(), "600145") {
		t.Fatal("identity conflict", e)
	}
	count(t, db, "security where backtest_excluded", 1)
	count(t, db, "backtest_exclusion_seed", 0)
	sqlRun(t, db, "update security set exchange='SSE' where stock_code='600145'")
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			if _, e := run(ctx, db, "init", "", list); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	count(t, db, "security where backtest_excluded", 261)
	count(t, db, "backtest_exclusion_seed", 1)
}
func TestManual(t *testing.T) {
	db := directory(t)
	populate(t, db)
	ctx := t.Context()
	if _, e := run(ctx, db, "init", "", list); e != nil {
		t.Fatal("initial population", e)
	}
	if _, e := run(ctx, db, "release", "000792.SH", list); e == nil {
		t.Fatal("wrong identity accepted")
	}
	if _, e := run(ctx, db, "release", "000792.SZ", list); e != nil {
		t.Fatal("release", e)
	}
	if _, e := run(ctx, db, "release", "000792.SZ", list); e == nil {
		t.Fatal("unexpected prior state")
	}
	if _, e := run(ctx, db, "init", "", list); e != nil {
		t.Fatal(e)
	}
	repo := pg.NewSecurityRepository(db)
	for _, code := range []string{"000792", "600145"} {
		sec, e := repo.GetByCode(ctx, code)
		if e != nil {
			t.Fatal(e)
		}
		if e = repo.Upsert(ctx, sec); e != nil {
			t.Fatal(e)
		}
	}
	count(t, db, "security where backtest_excluded", 259)
	count(t, db, "security where stock_code='000792' and exchange='SZSE' and not backtest_excluded and status='DELISTED' and listing_date='2018-01-01'", 1)
	if _, e := run(ctx, db, "mark", "000792.SZ", list); e != nil {
		t.Fatal(e)
	}
	count(t, db, "security where backtest_excluded", 260)
}
