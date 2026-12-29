package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/application/market"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
)

func sidebarDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("SIDEBAR_TEST_DSN")
	if dsn == "" {
		t.Skip("set SIDEBAR_TEST_DSN for temporary table")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	return db
}

func TestSidebarLocate(t *testing.T) {
	db := sidebarDB(t)
	_, err := db.Exec(`CREATE TEMP TABLE security AS
 SELECT i::bigint id,lpad((100-i)::text,6,'0') stock_code,
 CASE WHEN i%2=0 THEN 'Ab%_' ELSE 'Abcd' END stock_name, '' market,'' exchange,'' asset_type,
 '' industry,NULL::date listing_date,NULL::date delisting_date,'' status
 FROM generate_series(1,48) i`)
	if err != nil {
		t.Fatal(err)
	}
	service := market.NewService(market.Dependencies{Securities: NewSecurityRepository(db)})
	for _, tc := range []struct {
		keyword, code                 string
		step                          int32
		status                        string
		total, page, anchor, position int32
		count                         int
		first                         string
	}{
		{" aB%_ ", " 000076 ", 1, "found", 24, 2, 12, 13, 12, "000074"},
		{" aB%_ ", "000074", -1, "found", 24, 1, 13, 12, 12, "000098"},
		{"aB%_", "000098", -1, "boundary", 24, 1, 1, 1, 12, "000098"},
		{"aB%_", "000052", 1, "boundary", 24, 2, 24, 24, 12, "000074"},
		{"000076", "000076", 1, "boundary", 1, 1, 1, 1, 1, "000076"},
		{"000076", "000076", -1, "boundary", 1, 1, 1, 1, 1, "000076"},
		{"aB%_", "000075", 1, "missing", 24, 1, 0, 0, 12, "000098"},
		{"nothing", "000075", 0, "missing", 0, 1, 0, 0, 0, ""},
	} {
		q := market.ListSecuritiesQuery{Keyword: tc.keyword, Locate: &security.Locate{AnchorCode: tc.code, Step: tc.step, Size: 12}}
		out, err := service.ListSecurities(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		want := security.Location{Status: tc.status, AnchorPosition: tc.anchor, Position: tc.position}
		if out.Total != tc.total || out.Page != tc.page || out.Location == nil || *out.Location != want || len(out.Items) != tc.count || tc.count > 0 && out.Items[0].StockCode != tc.first {
			t.Fatalf("%+v: got %+v, location %+v", tc, out, out.Location)
		}
	}
	if _, err = db.Exec("DELETE FROM pg_temp.security WHERE stock_code='000076'"); err != nil {
		t.Fatal(err)
	}
	q := market.ListSecuritiesQuery{Keyword: "aB%_", Locate: &security.Locate{AnchorCode: "000076", Step: 1, Size: 12}}
	if out, err := service.ListSecurities(t.Context(), q); err != nil || out.Total != 23 || out.Location.Status != "missing" || out.Page != 1 {
		t.Fatal(out, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.ListSecurities(ctx, q); err == nil {
		t.Fatal("ignored cancellation")
	}
}

// The writer creates a temporary table while ranking is blocked at an advisory
// lock. Its catalog entry is an extra first row in the test view. No permanent
// objects or other sessions' data are touched.
func TestSidebarLocateSnapshot(t *testing.T) {
	reader, writer := sidebarDB(t), sidebarDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var pid int
	if err := reader.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.ExecContext(ctx, "SELECT pg_advisory_lock($1)", pid); err != nil {
		t.Fatal(err)
	}
	_, err := reader.ExecContext(ctx, fmt.Sprintf(`CREATE TEMP VIEW security AS
 SELECT i::bigint id,i::text stock_code,'' stock_name,'' market,'' exchange,'' asset_type,
 '' industry,NULL::date listing_date,NULL::date delisting_date,'' status
 FROM (SELECT 1 i FROM pg_class WHERE relname='sidebar_insert_%d'
 UNION ALL SELECT 2 UNION ALL SELECT 3) AS fixture, pg_advisory_xact_lock(%d)`, pid, pid))
	if err != nil {
		t.Fatal(err)
	}
	r := NewSecurityRepository(reader)
	l := security.Locate{AnchorCode: "2", Step: 1, Size: 1}
	result := make(chan error, 1)
	go func() {
		page, err := r.Locate(ctx, security.ListQuery{}, l)
		if err == nil && (page.Total != 2 || page.Page != 2 || page.Items[0].StockCode != "3") {
			err = fmt.Errorf("changed mid-query: %+v", page)
		}
		result <- err
	}()
	for {
		var waiting bool
		if err := writer.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted)", pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := writer.ExecContext(ctx, fmt.Sprintf("CREATE TEMP TABLE sidebar_insert_%d (n int)", pid)); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", pid); err != nil {
		t.Fatal(err)
	}
	if err = <-result; err != nil {
		t.Fatal(err)
	}
	if page, err := r.Locate(ctx, security.ListQuery{}, l); err != nil || page.Total != 3 || page.Page != 3 || page.Items[0].StockCode != "3" {
		t.Fatal(page, err)
	}
}

func TestSidebarLocateDeepPages(t *testing.T) {
	db := sidebarDB(t)
	_, err := db.Exec(`CREATE TEMP TABLE security AS
 SELECT i::bigint id,lpad(i::text,6,'0') stock_code,CASE WHEN i<=20 THEN 'Ab%_' ELSE 'BCD' END stock_name,
 '' market,'' exchange,'' asset_type,'' industry,NULL::date listing_date,NULL::date delisting_date,'' status
 FROM generate_series(1,5266) i;
 CREATE UNIQUE INDEX ON security(id);
 ANALYZE security`)
	if err != nil {
		t.Fatal(err)
	}
	r := NewSecurityRepository(db)
	for _, tc := range []struct {
		k                 string
		page, rank, total int32
		n                 int
	}{
		{"", 1, 1, 5266, 9}, {"", 317, 2845, 5266, 9}, {"", 586, 5266, 5266, 1}, {"aB%_", 2, 10, 20, 9},
	} {
		q := security.ListQuery{Keyword: tc.k}
		l := security.Locate{AnchorCode: fmt.Sprintf("%06d", tc.rank), Size: 9}
		var oldTimes, newTimes []time.Duration
		for i := 0; i < 20; i++ {
			start := time.Now()
			rows, total, err := r.ListPage(t.Context(), q, tc.page, 9)
			oldTimes = append(oldTimes, time.Since(start))
			if err != nil || total != tc.total || len(rows) != tc.n {
				t.Fatal(tc, err)
			}
			start = time.Now()
			page, err := r.Locate(t.Context(), q, l)
			newTimes = append(newTimes, time.Since(start))
			if err != nil || page.Total != total || page.Page != tc.page || page.Location.Position != tc.rank || len(page.Items) != len(rows) {
				t.Fatal(tc, page, err)
			}
			for j, row := range rows {
				if row.ID != page.Items[j].ID {
					t.Fatal(tc, row.ID, page.Items[j].ID)
				}
			}
		}
		slices.Sort(oldTimes)
		slices.Sort(newTimes)
		p95 := int(math.Ceil(0.95*float64(len(newTimes)))) - 1
		t.Logf("page %d keyword=%q rows=%d n=%d median/p95 old=%s/%s locate=%s/%s", tc.page, tc.k, tc.n, len(newTimes), oldTimes[9], oldTimes[p95], newTimes[9], newTimes[p95])
	}
}

func TestSidebarLocateExchange(t *testing.T) {
	r := exchangeDirectory(t)
	for _, tc := range []struct {
		keyword, code                 string
		step                          int32
		status                        string
		total, page, anchor, position int32
		first                         string
	}{
		{"002", "002007", 1, "found", 20, 2, 9, 10, "002008"},
		{"002", "002008", -1, "found", 20, 1, 10, 9, "002493"},
		{"002", "002493", -1, "boundary", 20, 1, 1, 1, "002493"},
		{"002", "002018", 1, "boundary", 20, 3, 20, 20, "002017"},
		{"002", "000620", 0, "missing", 20, 1, 0, 0, "002493"},
		{"", "600232", 1, "missing", 21, 1, 0, 0, "002493"},
		{"", "600466", 0, "missing", 21, 1, 0, 0, "002493"},
		{"60046", "600466", 0, "missing", 0, 1, 0, 0, ""},
	} {
		page, err := r.Locate(t.Context(), security.ListQuery{Exchange: "SZSE", Keyword: tc.keyword}, security.Locate{AnchorCode: tc.code, Step: tc.step, Size: 9})
		if err != nil {
			t.Fatal(err)
		}
		want := security.Location{Status: tc.status, AnchorPosition: tc.anchor, Position: tc.position}
		count := int(min(9, tc.total-(tc.page-1)*9))
		if page.Total != tc.total || page.Page != tc.page || page.Location != want ||
			len(page.Items) != count || (count > 0 && page.Items[0].StockCode != tc.first) {
			t.Fatalf("%+v: got %+v", tc, page)
		}
	}
}
