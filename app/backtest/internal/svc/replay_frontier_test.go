package svc

import (
	"database/sql"
	"os"
	"testing"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
)

func TestPreviewDailyFrontier(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("set QL_TEST_PG to an isolated database without market_ingest")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	view, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer view.Rollback()
	// Only this transaction can see these rows. A separate pool read cannot
	// prove that the existing daily frontier belongs to the preview view.
	if _, err = view.ExecContext(ctx, `CREATE SCHEMA market_ingest;
 CREATE TABLE market_ingest.daily_revision(id bigint, source text);
 INSERT INTO market_ingest.daily_revision VALUES (7,'daoshare'),(8,'other'),(9,'daoshare')`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "0", "7", "9", "8", "10", "bad"} {
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: "CLOSE>0", DataVersion: "prices", DailySnapshotID: id, Universe: []string{"000001"}}
		report, reason, err := PrepareSnapshot(ctx, view, j, "none")
		if id == "8" || id == "10" || id == "bad" {
			if err == nil {
				t.Errorf("accepted unverified daily frontier %q for a price-only formula", id)
			}
			continue
		}
		if err != nil || reason != "" || !report.Ready || j.DailySnapshotID != id || j.Config.ReplayData != nil {
			t.Errorf("daily frontier %q changed: id=%q reason=%q err=%v", id, j.DailySnapshotID, reason, err)
		}
	}
}
