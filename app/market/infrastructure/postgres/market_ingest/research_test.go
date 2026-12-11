package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
)

func TestResearchCalendarAndAdjustedReturns(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_INGEST_TEST_DSN to a disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := postgres.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	store, err := Open(ctx, db, "daoshare")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	day := func(n int) time.Time { return time.Date(2020, 5, n, 0, 0, 0, 0, time.UTC) }
	open := []time.Time{day(11), day(12), day(13), day(14), day(15), day(18)}
	if err := store.SaveCalendar(ctx, day(11), day(18), open); err != nil {
		t.Fatal(err)
	}
	for i, date := range open {
		price := []float64{99, 110, 56, 58, 59, 60}[i]
		prev := []float64{99, 99, 55, 56, 58, 59}[i]
		row := map[string]any{"ts_code": "000001.SZ", "open": 100, "close": price, "pre_close": prev, "pct_chg": 0, "amount": 1}
		if err := store.Save(ctx, "daily", date, []map[string]any{row}); err != nil {
			t.Fatal(err)
		}
	}
	research := Dashboard{DB: db}
	owner := time.Now().UnixNano() / 100
	added := "2020-05-12T07:30:00Z"
	if count, err := research.AddWatchStocks(ctx, owner, []ResearchStock{{Code: "000001", Name: "银行", AddedAt: &added}}, true); err != nil || count != 1 {
		t.Fatalf("first add count=%d error=%v", count, err)
	}
	if count, err := research.AddWatchStocks(ctx, owner, []ResearchStock{{Code: "000001", Name: "new"}}, false); err != nil || count != 0 {
		t.Fatalf("duplicate add count=%d error=%v", count, err)
	}
	watch, err := research.Watchlist(ctx, owner, "2020-05-18", 10)
	var positions struct {
		Items []struct {
			Status    string
			BasisDate string   `json:"basis_date"`
			Return    float64  `json:"return_pct"`
			Maximum   float64  `json:"max_return_pct"`
			Minimum   float64  `json:"min_return_pct"`
			Observed  int      `json:"observed_sessions"`
			Horizon   *float64 `json:"horizon_return_pct"`
		}
	}
	if err != nil || json.Unmarshal(watch, &positions) != nil || len(positions.Items) != 1 {
		t.Fatalf("watchlist: %s %v", watch, err)
	}
	p := positions.Items[0]
	if p.Status != "ready" || p.BasisDate != "2020-05-13" || math.Abs(p.Return-(60.0/56-1)*100) > 1e-6 {
		t.Fatalf("unexpected watch basis or return: %+v", p)
	}
	if p.Observed != 3 || p.Horizon != nil || math.Abs(p.Maximum-p.Return) > 1e-6 || p.Minimum != 0 {
		t.Fatalf("unexpected incomplete horizon or return range: %+v", p)
	}
	watch, err = research.Watchlist(ctx, owner, "2020-05-18", 2)
	positions.Items = nil
	if err != nil || json.Unmarshal(watch, &positions) != nil || len(positions.Items) != 1 ||
		positions.Items[0].Horizon == nil || math.Abs(*positions.Items[0].Horizon-(59.0/56-1)*100) > 1e-6 {
		t.Fatalf("unexpected two-session observation: %s %v", watch, err)
	}
	other, err := research.Watchlist(ctx, owner+1, "", 10)
	positions.Items = nil
	if err != nil || json.Unmarshal(other, &positions) != nil || len(positions.Items) != 0 {
		t.Fatalf("other owner saw watchlist: %s %v", other, err)
	}
	batch := SignalBatch{StrategyID: 1, VersionID: 2, TradeDate: "2020-05-11", FormulaHash: "fixture", DataVersion: "fixture", UniverseSize: 1, Items: []ResearchStock{{Code: "000001", Name: "银行", Rank: 1}}}
	if _, _, err := research.SaveSignals(ctx, owner, batch); !errors.Is(err, ErrSignalDate) {
		t.Fatalf("expected missing signal-day data error, got %v", err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO public.market_bar(stock_code,trade_date,period,data_version) VALUES('000001','2020-05-11','day','fixture') ON CONFLICT DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
	id, created, err := research.SaveSignals(ctx, owner, batch)
	if err != nil || !created {
		t.Fatalf("save signal %d %v %v", id, created, err)
	}
	second, created, err := research.SaveSignals(ctx, owner, batch)
	if err != nil || created || second != id {
		t.Fatalf("duplicate signal %d %v %v", second, created, err)
	}
	result, err := research.SignalResults(ctx, owner, 1, 2, id)
	var summary struct {
		Summary []struct {
			Evaluated int
			Pending   int
			Average   float64
		}
	}
	if err != nil || json.Unmarshal(result, &summary) != nil || len(summary.Summary) != 4 {
		t.Fatalf("read signal results: %s %v", result, err)
	}
	if summary.Summary[0].Evaluated != 1 || math.Abs(summary.Summary[0].Average-10) > 1e-6 ||
		summary.Summary[1].Evaluated != 1 || math.Abs(summary.Summary[1].Average-20) > 1e-6 ||
		summary.Summary[2].Pending != 1 || summary.Summary[3].Pending != 1 {
		t.Fatalf("unexpected results: %s", result)
	}
	batches, err := research.SignalBatches(ctx, owner+1, 1, 0)
	if err != nil || string(batches) != "{\"items\": []}" {
		t.Fatalf("other owner saw batches: %s %v", batches, err)
	}
}
