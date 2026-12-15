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
	for _, name := range []string{"backtest_preview", "backtest_run", "backtest_cancel", "backtest_status", "backtest_list", "operation_get", "backtest_report", "backtest_details", "backtest_compare"} {
		found := false
		for _, tool := range list.Tools {
			if tool.Name == name {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s", name)
		}
	}
}
