package postgres

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/market/domain/security"
)

func TestSidebarPage(t *testing.T) {
	dsn := os.Getenv("SIDEBAR_TEST_DSN")
	if dsn == "" {
		t.Skip("set SIDEBAR_TEST_DSN for temporary table")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TEMP TABLE security AS
 SELECT i::bigint id, lpad(i::text,6,'0') stock_code,
 CASE WHEN i<=20 THEN 'Ab%_' ELSE 'BCD' END stock_name, '' market,'' exchange,'' asset_type,
 '' industry,NULL::date listing_date,NULL::date delisting_date,'' status
 FROM generate_series(1,5266) i`)
	if err != nil {
		t.Fatal(err)
	}
	r := NewSecurityRepository(db)
	for _, c := range []struct {
		k        string
		p, total int32
		n, first int
	}{
		{"", 1, 5266, 9, 1}, {"", 317, 5266, 9, 2845}, {"", 586, 5266, 1, 5266}, {"", 2147483647, 5266, 0, 0}, {"aB%_", 2, 20, 9, 10}, {"%_", 3, 20, 2, 19}, {"no", 1, 0, 0, 0},
	} {
		start := time.Now()
		rows, total, err := r.ListPage(t.Context(), security.ListQuery{Keyword: c.k}, c.p, 9)
		t.Log(c.p, total, time.Since(start))
		if err != nil || total != c.total || len(rows) != c.n {
			t.Fatalf("%+v: %v %d %d", c, err, total, len(rows))
		}
		for i, row := range rows {
			if int(row.ID) != c.first+i {
				t.Fatal(row.ID)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := r.ListPage(ctx, security.ListQuery{}, 1, 9); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func exchangeDirectory(t *testing.T) *SecurityRepository {
	t.Helper()
	db := sidebarDB(t)
	fixture, err := os.ReadFile("../../testdata/sidebar.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), string(fixture)); err != nil {
		t.Fatal(err)
	}
	return NewSecurityRepository(db)
}

func TestSidebarPageExchange(t *testing.T) {
	r := exchangeDirectory(t)
	for _, tc := range []struct {
		exchange, keyword string
		page, total       int32
		first, last       string
		count             int
	}{
		{"", "", 1, 62, "600232", "600701", 9},
		{"", "60046", 1, 3, "600466", "600468", 3},
		{"SSE", "", 1, 19, "600232", "600708", 9},
		{"BSE", "", 1, 19, "920001", "920108", 9},
		{"SZSE", "", 1, 21, "002493", "002006", 9},
		{"SZSE", "002", 1, 20, "002493", "002007", 9},
		{"SZSE", "002", 2, 20, "002008", "002016", 9},
		{"SZSE", "002", 3, 20, "002017", "002018", 2},
		{"SZSE", "aB%_", 1, 18, "002001", "002009", 9},
		{"SZSE", "60046", 1, 0, "", "", 0},
		{"SSE", "60046", 1, 0, "", "", 0},
		{"BSE", "60046", 1, 0, "", "", 0},
	} {
		rows, n, err := r.ListPage(t.Context(), security.ListQuery{Exchange: tc.exchange, Keyword: tc.keyword}, tc.page, 9)
		if err != nil || n != tc.total || len(rows) != tc.count {
			t.Fatalf("%+v: got %d rows total=%d err=%v", tc, len(rows), n, err)
		}
		for i, row := range rows {
			if (tc.exchange != "" && row.Exchange != tc.exchange) ||
				(i == 0 && row.StockCode != tc.first) || (i == len(rows)-1 && row.StockCode != tc.last) {
				t.Fatalf("%+v: row %d = %+v", tc, i, row)
			}
		}
	}
}
