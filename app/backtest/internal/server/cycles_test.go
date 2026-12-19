package server

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestEvidenceCycles(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("requires isolated pg")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	_, e = tx.Exec(`create temp table backtest_trade as
 select 7 job_id,id,id order_id,'A' stock_code,side,quantity,price,5 commission,0 stamp_duty,2 slippage,
 '2025-01-01 01:00Z'::timestamptz+id*interval '1 day' trade_time
 from (values(1,'BUY',200,10),(2,'SELL',100,11),(3,'SELL',100,12),(4,'BUY',100,10)) t(id,side,quantity,price)`)
	if e != nil {
		t.Fatal(e)
	}
	for _, start := range []string{"2025-01-02", "2025-01-03"} {
		var day, last time.Time
		var key, max int
		var sym string
		var raw []byte
		if err := tx.QueryRow(evidenceQuery(projections["trades"]), 7, start, "2025-01-05", "A", "2025-01-04", 2, "2025-01-05", 9, 2).Scan(&day, &key, &sym, &raw, &last, &max); err != nil {
			t.Fatal(err)
		}
		var data map[string]any
		if json.Unmarshal(raw, &data) != nil || data["cycle_id"] != "A/1" || data["partial_cycle"] != (start == "2025-01-03") || key != 3 {
			t.Fatalf("cycle %s", raw)
		}
		if start == "2025-01-02" && data["cycle_net_pnl"] != float64(285) || start == "2025-01-03" && data["cycle_net_pnl"] != nil {
			t.Fatal(data)
		}
	}
}
