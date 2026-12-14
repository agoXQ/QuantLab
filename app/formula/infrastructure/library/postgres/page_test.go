package postgres

import (
	"context"
	"database/sql"
	lib "github.com/agoXQ/QuantLab/app/formula/domain/library"
	_ "github.com/lib/pq"
	"os"
	"sort"
	"testing"
	"time"
)

func TestResearchPaging(t *testing.T) {
	dsn := os.Getenv("QL_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err = EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("insert into saved_formula(owner_id,name,rule_type,expression,created_at,updated_at) select 42,'Sample%_'||i,'stock_select','CLOSE>1',now(),now() from generate_series(1,1000)i")
	if err != nil {
		t.Fatal(err)
	}
	var times []time.Duration
	repo := NewRepository(db)
	for i := 0; i <= 30; i++ {
		start := time.Now()
		var total int
		rows, e := repo.List(ctx, lib.ListQuery{Keyword: "sample%_", OwnerID: 42, Total: &total, Offset: 200, Limit: 5})
		if e != nil || total != 1000 || len(rows) != 5 || rows[0].Name != "Sample%_800" {
			t.Fatal(e, total, rows)
		}
		if i > 0 {
			times = append(times, time.Since(start))
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	t.Log("formula p95", times[28])
}
