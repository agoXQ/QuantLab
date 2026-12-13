package dataport

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/variable"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	_ "github.com/lib/pq"
)

func TestPublishedFormulaFieldsKeepSnapshotAndCutoff(t *testing.T) {
	dsn := os.Getenv("FORMULA_PUBLICATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set FORMULA_PUBLICATION_TEST_DSN to a disposable database")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := marketingest.Open(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS security(stock_code text PRIMARY KEY,exchange text,asset_type text);
	  INSERT INTO security VALUES ('000001','SZSE','STOCK') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	var d0 time.Time
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(min(trade_date), DATE '2025-02-17') - 60 FROM market_ingest.daily_revision`).Scan(&d0); err != nil {
		t.Fatal(err)
	}
	d1 := d0.AddDate(0, 0, 3)
	save := func(dataset string, day, at time.Time, payload map[string]any) {
		t.Helper()
		var rows []map[string]any
		if payload != nil {
			payload["ts_code"] = "000001.SZ"
			rows = append(rows, payload)
		}
		if err := store.SaveWithVisibility(ctx, dataset, day, at, rows); err != nil {
			t.Fatal(err)
		}
	}
	save("daily", d0, d0.Add(9*time.Hour), map[string]any{"close": 12, "high": 12, "vol": 10})
	save("daily", d1, d1.Add(9*time.Hour), map[string]any{"close": 13, "high": 13, "vol": 10})
	save("daily_basic", d0, d0.Add(9*time.Hour), map[string]any{"total_share": 20})
	save("stk_limit", d0, d0.Add(9*time.Hour), map[string]any{"up_limit": 12})
	save("suspend_d", d0, d0.Add(9*time.Hour), nil)
	pinned, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	save("daily_basic", d0, d1.Add(10*time.Hour), map[string]any{"total_share": 30})
	latest, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	p := &RepositoryDataPort{dailyFieldsDB: db, lookbackPadding: 10}
	before := domainEval.WithDailyCutoff(domainEval.WithDailySnapshot(ctx, strconv.FormatInt(latest, 10)), d0)
	beforeBars, err := p.LoadDailyFieldBars(before, domainEval.BarsRequest{
		StockCodes: []string{"000001"}, AsOfDate: d0, LookbackBars: 1, Timeframe: "day",
	})
	if err != nil || len(beforeBars["000001"]) != 0 {
		t.Fatalf("explicit midnight saw unpublished data: %+v (%v)", beforeBars, err)
	}
	for _, tt := range []struct {
		id     int64
		asOf   time.Time
		shares float64
	}{
		{pinned, d1, 200000},
		{latest, d0, 200000},
		{latest, d1, 300000},
	} {
		run := domainEval.WithDailySnapshot(ctx, strconv.FormatInt(tt.id, 10))
		bars, err := p.LoadDailyFieldBars(run, domainEval.BarsRequest{StockCodes: []string{"000001"}, AsOfDate: tt.asOf, LookbackBars: 5, Timeframe: "day"})
		if err != nil || len(bars["000001"]) == 0 {
			t.Fatalf("date axis missing: %+v (%v)", bars, err)
		}
		want := []string{variable.DailyTotalShares, variable.DailyHitUpperLimit, variable.DailyHasSuspension, variable.DailyIsST}
		if err := p.LoadDailyFields(run, tt.asOf, want, bars); err != nil {
			t.Fatal(err)
		}
		f := bars["000001"][0].DailyFields
		empty, covered := f[variable.DailyHasSuspension]
		_, hasST := f[variable.DailyIsST]
		if f[variable.DailyTotalShares] != tt.shares || f[variable.DailyHitUpperLimit] != 1 || !covered || empty != 0 || hasST {
			t.Errorf("snapshot %d on %v: %+v", tt.id, tt.asOf, f)
		}
	}
}
