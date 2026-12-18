package postgres

import (
	"database/sql"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"os"
	"reflect"
	"testing"
)

func TestFrozenLevels(t *testing.T) {
	dsn := os.Getenv("QL_LEVELS_DSN")
	if dsn == "" {
		t.Skip()
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	q := &pb.CoverageRequest{Start: "2020-01-01", End: "2025-12-31", DataVersion: "tushare-daily-raw-v1", Codes: []string{"600001", "000007"}}
	b, e := readLimits(t.Context(), tx, q, false)
	if e != nil {
		t.Fatal(e)
	}
	v, ok := frozenLimits(t.Context(), tx, q)
	if !ok || len(v) != 1 || !reflect.DeepEqual(v, b) {
		t.Fatal("limits changed")
	}
	if _, e = tx.Exec("UPDATE market_ingest.daily_revision_row SET payload='{}'"); e != nil {
		t.Fatal(e)
	}
	if _, ok = frozenLimits(t.Context(), tx, q); ok {
		t.Fatal("stale")
	}
}
