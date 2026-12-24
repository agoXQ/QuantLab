package main

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/breadth"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadyArguments(t *testing.T) {
	for _, args := range [][]string{{"-when-ready"}, {"-daily", "-when-ready", "-to", "2026-12-24"}} {
		c := exec.Command("go", append([]string{"run", "."}, args...)...)
		c.Env = append(os.Environ(), "MARKET_BREADTH_DSN=")
		b, _ := c.CombinedOutput()
		if !strings.Contains(string(b), "requires -daily without -to") {
			t.Fatalf("%s", strings.Split(string(b), "\n")[0])
		}
	}
}

func TestPendingUntilCutoff(t *testing.T) {
	dsn := os.Getenv("BREADTH_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated PG16 required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var name string
	if db.QueryRow("select current_database()").Scan(&name) != nil || name != "breadth_test" {
		t.Fatal("wrong database")
	}
	s, e := os.ReadFile("../../app/market/infrastructure/postgres/market_ingest/schema.sql")
	if e != nil {
		t.Fatal(e)
	}
	ddl, e := os.ReadFile("../../app/market/infrastructure/postgres/breadth/daily.sql")
	if e != nil {
		t.Fatal(e)
	}
	_, err = db.Exec("begin; select pg_advisory_xact_lock(734819211);" + string(s) + string(ddl) + `
 insert into market_ingest.session values('daoshare','2031-12-24',true);
 insert into market_ingest.batch(source,dataset,trade_date,status,row_count) select 'daoshare',k,'2031-12-24','complete',1 from unnest(array['daily','stock_basic','index_daily','dc_member','suspend_d']) k;`)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec("rollback")
	ctx := context.Background()
	now := time.Date(2031, 12, 24, 16, 15, 0, 0, time.UTC)
	day := closeDate(now)
	run := func(at time.Time) error { return scheduled(ctx, db, name, day, at) }
	if err = run(now); err != nil {
		t.Fatal(err)
	}
	if err = run(now.Add(18*time.Hour + 30*time.Minute)); err == nil || !strings.Contains(err.Error(), "adj_factor") {
		t.Fatalf("cutoff failure: %v", err)
	}
	_, err = db.Exec("insert into market_ingest.batch(source,dataset,trade_date,status,row_count) values('daoshare','adj_factor','2031-12-24','complete',1)")
	if err != nil {
		t.Fatal(err)
	}
	done, missing, key, err := breadth.Readiness(ctx, db, day)
	if err != nil || done || missing != "" || key == "" {
		t.Fatalf("late arrival: %v %s %s %v", done, missing, key, err)
	}
	dir := t.TempDir()
	t.Setenv("CACHE_DIRECTORY", dir)
	path := filepath.Join(dir, "pending")
	if err = os.WriteFile(path, []byte(day+" "+key), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(path, now, now); err != nil {
		t.Fatal(err)
	}
	if err = run(now); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("update market_ingest.batch set last_attempt_at=clock_timestamp()+interval '1 day' where trade_date='2031-12-24'")
	if err != nil {
		t.Fatal(err)
	}
	_, _, newKey, err := breadth.Readiness(ctx, db, day)
	if err != nil || key == newKey {
		t.Fatal("pending cache not invalidated")
	}
	_, err = db.Exec("insert into breadth.current values(true,$1,'2031-12-24') on conflict(id) do update set as_of=excluded.as_of,version=excluded.version", newKey+"-master7-saved-daily-v4")
	if err != nil {
		t.Fatal(err)
	}
	if err = run(now); err != nil {
		t.Fatal(err)
	}
}
