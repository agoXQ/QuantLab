//go:build integration

package tests

import (
	"database/sql"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	market "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	_ "github.com/lib/pq"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"os"
	"path/filepath"
	"testing"
)

func researchDB(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("use isolated MCP database")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	if e = pg.EnsureSchema(t.Context(), db); e != nil {
		t.Fatal(e)
	}
	if e = (oauth.Store{DB: db}).Migrate(); e != nil {
		t.Fatal(e)
	}
	return db
}
func TestResearchContracts(t *testing.T) {
	db := researchDB(t)
	if market.MarketDataService_ServiceDesc.Methods == nil {
		t.Fatal("market unavailable")
	}
	for _, name := range []string{"CheckResearchCoverage", "Preflight", "CreateFromPreview", "GetCommandResult", "CancelByCommand", "ResearchJobs", "QueryEvidence", "CompareReports"} {
		found := false
		methods := bt.BacktestService_ServiceDesc.Methods
		if name == "CheckResearchCoverage" {
			methods = market.MarketDataService_ServiceDesc.Methods
		}
		for _, m := range methods {
			if m.MethodName == name {
				found = true
			}
		}
		if !found {
			t.Errorf("missing RPC %s", name)
		}
	}
	for _, table := range []string{"mcp.usage_ledger", "backtest_preflight", "backtest_command_receipt", "backtest_dispatch"} {
		var ok bool
		if e := db.QueryRow("select to_regclass($1) is not null", table).Scan(&ok); e != nil {
			t.Fatal(e)
		}
		if !ok {
			t.Errorf("missing durable table %s", table)
		}
	}
}
func TestResearchTools(t *testing.T) {
	ctx := t.Context()
	scopes := []string{"backtest:run", "backtest:read", "strategy:read"}
	access := transport.Access{Backtest: bt.NewBacktestServiceClient(nil), Owner: 8, Active: true, Granted: scopes, Entitled: scopes, Principal: oauth.Principal{Owner: 8}, Store: &oauth.Store{}, Origin: "https://ql.example", Secret: make([]byte, 32)}
	discover := func(access transport.Access) map[string]bool {
		t.Helper()
		a, b := mcp.NewInMemoryTransports()
		ss, e := transport.ResearchServer(access).Connect(ctx, a, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer ss.Close()
		cs, e := mcp.NewClient(&mcp.Implementation{Name: "research", Version: "1"}, nil).Connect(ctx, b, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer cs.Close()
		list, e := cs.ListTools(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		seen := map[string]bool{}
		for _, tool := range list.Tools {
			seen[tool.Name] = true
		}
		return seen
	}
	all := discover(access)
	access.StopCompare = true
	limited := discover(access)
	for _, name := range []string{"backtest_preview", "backtest_run", "backtest_cancel", "backtest_status", "backtest_list", "operation_get", "backtest_report", "backtest_details", "backtest_compare"} {
		if !all[name] || limited[name] != (name != "backtest_compare") {
			t.Errorf("%s available=%v after stopping comparison=%v", name, all[name], limited[name])
		}
	}
}

// Rehearse the operator SQL path without inheriting self-bootstrap tables.
func TestResearchUpgrade(t *testing.T) {
	db := researchDB(t)
	tx, e := db.BeginTx(t.Context(), nil)
	check(t, e)
	defer tx.Rollback()
	exec := func(sql string) { t.Helper(); _, e := tx.Exec(sql); check(t, e) }
	exec("CREATE SCHEMA rehearsal; SET LOCAL search_path = rehearsal")
	apply := func(pattern string) {
		paths, e := filepath.Glob("../migrations/" + pattern)
		check(t, e)
		for _, path := range paths {
			b, e := os.ReadFile(path)
			check(t, e)
			exec(string(b))
		}
	}
	apply("000[12]*.sql")
	exec(`INSERT INTO backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status) VALUES (913,'CLOSE > 1','{000001}',100000,'2024-01-01','2024-04-01','COMPLETED')`)
	for range 2 {
		apply("0003_mcp.sql")
		var ok bool
		check(t, tx.QueryRow("SELECT to_regclass('backtest_dispatch') IS NOT NULL AND to_regclass('backtest_evidence_access') IS NOT NULL").Scan(&ok))
		if !ok {
			t.Fatal("operator migration missing MCP dispatch and evidence tables")
		}
		check(t, tx.QueryRow("SELECT to_regclass('backtest_explain_log') IS NOT NULL AND to_regclass('idx_order_evidence') IS NOT NULL AND to_regclass('idx_trade_evidence') IS NOT NULL").Scan(&ok))
		if !ok {
			t.Fatal("missing explanations or cursor indexes")
		}
		var preserved bool
		check(t, tx.QueryRow("SELECT count(*)=1 AND (SELECT count(*) FROM backtest_dispatch)=0 FROM backtest_job WHERE user_id=913 AND status='COMPLETED'").Scan(&preserved))
		if !preserved {
			t.Fatal("migration changed historical job or scheduled an unsolicited run")
		}
	}
}
