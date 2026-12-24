package main

import (
	"context"
	"database/sql"
	_ "github.com/lib/pq"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRepairScope(t *testing.T) {
	c := exec.Command("go", "run", ".", "-repair-factor", "-mode", "backfill", "-datasets", "daily", "-start", "2026-12-18", "-end", "2026-12-18")
	c.Env = append(os.Environ(), "MARKET_SYNC_DSN=", "DAOSHARE_API_KEY=")
	b, _ := c.CombinedOutput()
	if !strings.Contains(string(b), "repair requires one adj_factor date") {
		t.Fatalf("%s", strings.Split(string(b), "\n")[0])
	}
}

func TestFactorRecheck(t *testing.T) {
	d := os.Getenv("BREADTH_TEST_DSN")
	if d == "" {
		t.Skip("requires isolated breadth_test")
	}
	db, e := sql.Open("postgres", d)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var name string
	if db.QueryRow("select current_database()").Scan(&name) != nil || name != "breadth_test" {
		t.Fatal("wrong database")
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`begin;
 insert into market_ingest.session values('daoshare','2026-12-18',true);
 insert into market_ingest.batch(source,dataset,trade_date,status,row_count) values('daoshare','daily','2026-12-18','complete',2);
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close) values('daoshare','daily','2026-12-18','920097.BJ',16.49),('daoshare','daily','2026-12-18','000001.SZ',10);
 with r as (insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint) values('daoshare','adj_factor','2026-12-18',1,now(),1,'test') returning id)
 insert into market_ingest.daily_revision_row select id,1,'000001.SZ','{"adj_factor":2}' from r`)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Exec("rollback")
	day, _ := time.Parse(time.DateOnly, "2026-12-18")
	a := map[string]any{"ts_code": "000001.SZ", "trade_date": "20261218", "adj_factor": 2}
	b := map[string]any{"ts_code": "920097.BJ", "trade_date": "20261218", "adj_factor": 1}
	verify := func(want bool, rows ...map[string]any) {
		ok, err := verifyFactorRepair(context.Background(), db, day, rows)
		if ok != want || (err == nil) != want {
			t.Fatalf("want %v got %v %v", want, ok, err)
		}
	}
	verify(true, a, b)
	verify(false, a)
	verify(false, a, b, b)
	a["adj_factor"] = 3
	verify(false, a, b)
}
