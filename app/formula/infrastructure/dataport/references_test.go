package dataport

import (
	"context"
	"database/sql"
	ev "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"os"
	"testing"
	"time"
)

func TestScreenReferencePublication(t *testing.T) {
	dsn := os.Getenv("FORMULA_PUBLICATION_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable postgres")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	store, err := ingest.Open(ctx, db, ingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	day := time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC)
	save := func(dataset, code string, offset, delay int, close float64) {
		d := day.AddDate(0, 0, offset)
		row := map[string]any{"ts_code": code, "close": close, "vol": 10, "suspend_type": "S"}
		if err := store.SaveWithVisibility(ctx, dataset, d, d.Add(time.Duration(delay)*time.Hour), []map[string]any{row}); err != nil {
			t.Fatal(err)
		}
	}
	save("daily", "000001.SZ", 0, 7, 12)
	save("index_daily", "000001.SH", 0, 7, 3000)
	save("suspend_d", "000001.SZ", 1, 7, 0)
	save("index_daily", "000001.SH", 1, 7, 3100)
	save("index_daily", "000001.SH", 2, 30, 3200)
	p := &RepositoryDataPort{dailyFieldsDB: db}
	id, err := p.LatestDailySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ctx = ev.WithDailySnapshot(ctx, id)
	loader, ok := any(p).(interface {
		LoadScreenReferences(context.Context, time.Time, []string, []string) (map[string]map[string]float64, error)
	})
	if !ok {
		t.Fatal("missing published reference reader")
	}
	const eq = "equity:000001.SZ"
	const ix = "index:000001.SH"
	dates := []string{"2025-01-06", "2025-01-07", "2025-01-08"}
	load := func(days []string) (map[string]map[string]float64, error) {
		return loader.LoadScreenReferences(ctx, day.AddDate(0, 0, 2), []string{eq, ix}, days)
	}
	data, err := load(dates[:2])
	if err != nil {
		t.Fatal(err)
	}
	halt, ok := data[eq][dates[1]]
	if data[eq][dates[0]] != 12 || data[ix][dates[0]] != 3000 || !ok || halt != 0 || data[ix][dates[1]] != 3100 {
		t.Fatal(data)
	}
	if _, err := load(dates); err == nil {
		t.Fatal("missing data accepted")
	}
	if _, err := loader.LoadScreenReferences(ctx, day.AddDate(0, 0, 2), []string{ix}, dates); err == nil {
		t.Fatal("late index accepted")
	}
}
