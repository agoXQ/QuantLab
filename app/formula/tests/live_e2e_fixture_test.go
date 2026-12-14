package tests

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	btpg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/calendar"
	"github.com/agoXQ/QuantLab/app/market/domain/dataversion"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	_ "github.com/lib/pq"
)

// TestPostgres_FormulaE2EFixture owns the disposable database used by
// QuantLab-FE/scripts/formula-e2e.browser.mjs. Set one phase per invocation.
func TestPostgres_FormulaE2EFixture(t *testing.T) {
	dsn := os.Getenv("FORMULA_E2E_FIXTURE_DSN")
	if dsn == "" {
		t.Skip("set FORMULA_E2E_FIXTURE_DSN to a disposable local database")
	}
	if os.Getenv("FORMULA_E2E_PHASE") == "" {
		t.Skip("set FORMULA_E2E_PHASE to seed, future, correction, prices-off or prices-on")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/e2e" {
		t.Fatal("the live fixture requires a disposable loopback /e2e database")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const code = "000001"
	const version = "formula-e2e-v1"
	days := []int{2, 3, 4, 5, 6, 9, 10, 11, 12}
	closePrices := []float64{8, 9, 9, 11, 12, 13, 14, 15, 1000}
	var sessions []calendar.TradingDay
	for _, day := range days {
		sessions = append(sessions, calendar.TradingDay{TradeDate: time.Date(2025, 6, day, 0, 0, 0, 0, time.UTC), IsOpen: true})
	}
	store, err := marketingest.Open(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	save := func(dataset string, date, visible time.Time, fields map[string]any) {
		t.Helper()
		fields["ts_code"] = code + ".SZ"
		if err := store.SaveWithVisibility(ctx, dataset, date, visible, []map[string]any{fields}); err != nil {
			t.Fatal(err)
		}
	}
	saveDay := func(i int) {
		t.Helper()
		date, last := sessions[i].TradeDate, closePrices[i]
		bar := &marketbar.MarketBar{StockCode: code, TradeDate: date, Period: valueobject.PeriodDay,
			Open: 10, High: max(10, last), Low: min(10, last), Close: last, Volume: 1000,
			Amount: 10000, AdjFactor: 1, DataVersion: version}
		if err := postgres.NewMarketBarRepository(db).BulkUpsert(ctx, []*marketbar.MarketBar{bar}); err != nil {
			t.Fatal(err)
		}
		save("daily", date, date.Add(9*time.Hour), map[string]any{"open": 10, "close": last, "high": bar.High, "low": bar.Low, "vol": 10, "amount": 10})
		save("daily_basic", date, date.Add(9*time.Hour), map[string]any{"free_share": 0.01})
	}
	saveCalendar := func(entries []calendar.TradingDay) {
		t.Helper()
		if err := postgres.NewCalendarRepository(db).BulkUpsert(ctx, entries); err != nil {
			t.Fatal(err)
		}
	}
	switch os.Getenv("FORMULA_E2E_PHASE") {
	case "seed":
		if err := postgres.EnsureSchema(ctx, db); err != nil {
			t.Fatal(err)
		}
		if err := postgres.NewDataVersionRepository(db).Create(ctx, &dataversion.DataVersion{Version: version, CreatedAt: sessions[0].TradeDate}); err != nil {
			t.Fatal(err)
		}
		if err := postgres.NewSecurityRepository(db).BulkUpsert(ctx, []*security.Security{{
			StockCode: code, StockName: "回归样本", Market: valueobject.MarketCN, Exchange: "SZSE",
			AssetType: valueobject.AssetTypeStock, ListingDate: sessions[0].TradeDate, Status: valueobject.StatusListed,
		}}); err != nil {
			t.Fatal(err)
		}
		saveCalendar(sessions[:8])
		for i := range sessions[:8] {
			saveDay(i)
		}
	case "retain-original":
		// Synthesize a pre-cutover result from the known fixture, before late
		// rows are published. Preserve all of its already persisted trades.
		id, err := strconv.ParseInt(os.Getenv("FORMULA_E2E_SOURCE"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		repo := btpg.NewJobRepository(db)
		job, err := repo.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status != "COMPLETED" || len(job.Universe) != 1 || job.Universe[0] != code {
			t.Fatal("unexpected original job")
		}
		archive := backtestjob.ReplayArchive{SourceJobID: id, UserID: job.UserID, OriginalCreatedAt: job.CreatedAt, DataVersion: job.DataVersion, Adjustment: "none", Bars: map[string][]marketdata.Bar{}}
		for i, d := range sessions[:8] {
			last := closePrices[i]
			archive.Calendar = append(archive.Calendar, d.TradeDate)
			archive.Bars[code] = append(archive.Bars[code], marketdata.Bar{StockCode: code, TradeDate: d.TradeDate, Open: 10, High: max(10, last), Low: min(10, last), Close: last, Volume: 1000, Amount: 10000})
		}
		if _, err := db.ExecContext(ctx, "UPDATE backtest_job SET formula_profile='quantlab_v1',account_snapshot_id='',indicator_revision='' WHERE id=$1", id); err != nil {
			t.Fatal(err)
		}
		if err := repo.RecordReplayArchive(ctx, job, archive); err != nil {
			t.Fatal(err)
		}
	case "future":
		saveDay(8)
		saveCalendar(sessions[8:])
	case "correction":
		day := sessions[3].TradeDate
		save("daily_basic", day, day.Add(10*time.Hour), map[string]any{"free_share": 0.001})
	case "prices-off":
		if _, err := db.ExecContext(ctx, "ALTER TABLE market_bar RENAME TO formula_e2e_hidden_market_bar"); err != nil {
			t.Fatal(err)
		}
	case "prices-on":
		if _, err := db.ExecContext(ctx, "ALTER TABLE formula_e2e_hidden_market_bar RENAME TO market_bar"); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("unknown FORMULA_E2E_PHASE")
	}
}
