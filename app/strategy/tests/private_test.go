//go:build integration

package tests

import (
	"database/sql"
	"github.com/agoXQ/QuantLab/app/strategy/domain/version"
	pg "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"github.com/google/uuid"
	"os"
	"testing"
)

func TestPrivateCommandStorage(t *testing.T) {
	if os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("run app/mcp/test-postgres.sh against an isolated database")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = pg.EnsureSchema(t.Context(), db); e != nil {
		t.Fatal(e)
	}
	var ready bool
	if e = db.QueryRow("SELECT to_regclass('strategy_command_receipt') IS NOT NULL").Scan(&ready); e != nil {
		t.Fatal(e)
	}
	if !ready {
		t.Fatal("missing strategy command receipt")
	}
}

func TestPrivateAtomic(t *testing.T) {
	ctx := t.Context()
	if os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("run app/mcp/test-postgres.sh against an isolated database")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(pg.EnsureSchema(ctx, db))
	w := pg.PrivateWrite{Command: uuid.NewString(), Owner: 910, Title: "atomic", Mode: "new", Digest: "example", Hash: []byte("test"),
		Draft: version.StrategyVersion{FormulaText: "CLOSE > 1", FormulaProfile: "tdx_daily_v1", TradingPlan: &tradingplan.Plan{Version: 2, EntryMode: "direct", ExitMode: "external", MaxPositions: 3, PositionMode: "equal", BuySteps: []*tradingplan.Step{{Ratio: 1}}}}}
	// A collision on the final insert must undo the asset, version and source.
	_, e = db.Exec("INSERT INTO strategy_event_outbox(event_id,strategy_id,version_id,kind) VALUES($1,-1,-1,'failure')", w.Command)
	must(e)
	if _, e = pg.CommitPrivate(ctx, db, w); e == nil {
		t.Fatal("injected outbox failure ignored")
	}
	var n int
	must(db.QueryRow(`SELECT (SELECT count(*) FROM strategy WHERE author_id=910)+(SELECT count(*) FROM strategy_version WHERE created_by=910)+(SELECT count(*) FROM strategy_version_source WHERE command_id=$1)+(SELECT count(*) FROM strategy_command_receipt WHERE command_id=$1)`, w.Command).Scan(&n))
	if n != 0 {
		t.Fatal("partial commit")
	}
	_, e = db.Exec("DELETE FROM strategy_event_outbox WHERE event_id=$1", w.Command)
	must(e)
	results := make(chan pg.Receipt, 5)
	for range 5 {
		go func() {
			r, e := pg.CommitPrivate(ctx, db, w)
			if e != nil {
				t.Error(e)
			}
			results <- r
		}()
	}
	first := <-results
	for range 4 {
		if r := <-results; r != first || r.Version < 1 {
			t.Fatal(first, r)
		}
	}
	must(db.QueryRow("SELECT count(*) FROM strategy_event_outbox WHERE strategy_id=$1", first.Strategy).Scan(&n))
	if n != 1 {
		t.Fatal("duplicate events")
	}
	w.Mode = "copy"
	w.Source = first.Strategy
	w.Version = first.Version
	w.Current = first.Version
	w.BaseTitle = w.Title
	w.BaseVisibility = "PRIVATE"
	w.BaseStatus = "CONFIGURED"
	apply := func(reason string) pg.Receipt {
		t.Helper()
		w.Command = uuid.NewString()
		r, e := pg.CommitPrivate(ctx, db, w)
		must(e)
		if r.Reason != reason {
			t.Fatal(reason, r)
		}
		return r
	}
	copyReceipt := apply("")
	var current, source int64
	must(db.QueryRow("SELECT current_version_id FROM strategy WHERE id=$1", w.Source).Scan(&current))
	must(db.QueryRow("SELECT source_version_id FROM strategy_version_source WHERE version_id=$1", copyReceipt.Version).Scan(&source))
	if current != first.Version || source != first.Version || copyReceipt.Strategy == first.Strategy {
		t.Fatal("copy changed source")
	}
	w.Mode = "append"
	repo := pg.NewStrategyRepository(db)
	stale, e := repo.Get(ctx, w.Source)
	must(e)
	appended := apply("")
	if appended.Strategy != w.Source || appended.Version == current {
		t.Fatal(appended)
	}
	if e = repo.Update(ctx, stale); e == nil {
		t.Fatal("stale website update")
	}
	apply("BASE_CHANGED")
	w.Current = appended.Version
	_, e = db.Exec("UPDATE strategy SET title='website' WHERE id=$1", w.Source)
	must(e)
	apply("BASE_CHANGED")
	_, e = db.Exec("UPDATE strategy SET title=$1,visibility='PUBLIC' WHERE id=$2", w.Title, w.Source)
	must(e)
	apply("BASE_CHANGED")
	w.Owner++
	apply("NOT_FOUND")
}
