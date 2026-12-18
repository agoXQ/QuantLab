//go:build integration

package tests

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/handler"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type evidenceMap = map[string]any

func expectEvidenceError(t *testing.T, cs *mcp.ClientSession, name string, in evidenceMap, code string) {
	t.Helper()
	r, e := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: in})
	check(t, e)
	if !r.IsError || r.StructuredContent.(evidenceMap)["error"].(evidenceMap)["code"] != code {
		t.Fatal(code, r)
	}
}
func verifyEvidence(t *testing.T, cs *mcp.ClientSession, db *sql.DB, client bt.BacktestServiceClient, id int64) {
	t.Helper()
	type obj = evidenceMap
	ctx := t.Context()
	run := func(query string, a ...any) { t.Helper(); _, e := db.Exec(query, a...); check(t, e) }
	call := func(name string, in obj) obj {
		t.Helper()
		r, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		check(t, e)
		if r.IsError {
			t.Fatal(name, in, r.StructuredContent)
		}
		return r.StructuredContent.(obj)
	}
	key := fmt.Sprint(id)
	full := call("backtest_report", obj{"job_id": key})
	if full["config"].(obj)["initial_capital"] != float64(100000) {
		t.Fatal("report capital mismatch")
	}
	if os.Getenv("MCP_HOLD_PROBE") == "1" {
		c := full["config"].(obj)
		if c["stamp_duty_mode"] != "historical" || c["stamp_duty_version"] != "cn-a-duty-20261216.1" || c["stamp_duty_rate"] != nil || c["commission_rate"] != 0.0002 || c["min_commission"] != 2.5 || c["slippage_rate"] != 0.0005 {
			t.Fatal("actual report fees", c)
		}
	}
	if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
		c := full["config"].(obj)
		if c["data_quality_mode"] != "research" || c["excluded_count"] != float64(1) || c["excluded_symbols"].([]any)[0] != "000003" || c["pool_size"] != float64(1) || c["requested_universe_count"] != float64(2) {
			t.Fatal("actual report exclusions", c)
		}
	}
	if full["scope"] != "full" || strings.Contains(fmt.Sprint(full), "CLOSE >") {
		t.Fatal(full)
	}
	annual := call("backtest_report", obj{"job_id": key, "range": obj{"start": "2024-01-01", "end": "2024-12-31"}})
	if annual["metrics"].(obj)["max_drawdown"].(obj)["value"] != nil || len(annual["metrics"].(obj)) != 1 {
		t.Fatal(annual)
	}
	period := call("backtest_report", obj{"job_id": key, "range": obj{"start": "2024-04-02", "end": "2024-04-08"}})
	if period["metrics"].(obj)["max_drawdown"].(obj)["availability"] != "available" {
		t.Fatal(period)
	}
	// A non-session must be absent from both the sparse calendar and the curve.
	var savedCurve string
	check(t, db.QueryRow("SELECT equity_curve::text FROM backtest_report WHERE job_id=$1", id).Scan(&savedCurve))
	run("DELETE FROM trading_calendar WHERE trade_date='2024-04-06'")
	window := func() string {
		r := call("backtest_report", obj{"job_id": key, "range": obj{"start": "2024-04-02", "end": "2024-04-08"}})
		return r["metrics"].(obj)["max_drawdown"].(obj)["availability"].(string)
	}
	if window() != "unavailable" {
		t.Fatal("missing session accepted")
	}
	run("UPDATE backtest_report SET equity_curve=(SELECT jsonb_agg(pt ORDER BY n) FROM jsonb_array_elements(equity_curve::jsonb) WITH ORDINALITY AS p(pt,n) WHERE left(pt->>'trade_date',10)<>'2024-04-06') WHERE job_id=$1", id)
	if window() != "available" {
		t.Fatal("open-only calendar rejected")
	}
	run("INSERT INTO trading_calendar(trade_date,is_open,created_at) VALUES('2024-04-06',false,now())")
	if window() != "available" {
		t.Fatal("dense calendar rejected")
	}
	run("UPDATE trading_calendar SET is_open=true WHERE trade_date='2024-04-06'")
	if window() != "unavailable" {
		t.Fatal("missing equity accepted")
	}
	run("UPDATE backtest_report SET equity_curve=$2 WHERE job_id=$1", id, savedCurve)
	if full["config"].(obj)["market_data_warnings"] == nil {
		t.Fatal("missing risk disclosure")
	}
	expectEvidenceError(t, cs, "backtest_details", obj{"job_id": key, "kind": "orders"}, "PERMISSION_REQUIRED")
	run("INSERT INTO backtest_evidence_access VALUES(913,'{orders,trades,positions,explanations}',now()+interval '1 hour')")
	run(`INSERT INTO backtest_order(job_id,stock_code,side,quantity,status,submitted_at) SELECT $1,'900001','BUY',100,'REJECTED','2024-04-03 01:00Z' FROM generate_series(1,3)`, id)
	req := obj{"job_id": key, "kind": "orders", "symbol": "900001", "range": obj{"start": "2024-04-03", "end": "2024-04-03"}, "page": obj{"limit": 1}}
	first := call("backtest_details", req)
	if first["has_more"] != true || first["items"].([]any)[0].(obj)["data"].(obj)["status"] != "REJECTED" {
		t.Fatal(first)
	}
	req["page"] = obj{"limit": 1, "cursor": first["next_cursor"]}
	second := call("backtest_details", req)
	src := first["items"].([]any)[0].(obj)["source"].(obj)
	if src["job_id"] != key || !strings.HasPrefix(src["row"].(string), "orders/2024-04-03/") {
		t.Fatal(src)
	}
	if fmt.Sprint(first["items"]) == fmt.Sprint(second["items"]) {
		t.Fatal("repeated row")
	}
	req["symbol"] = "000001"
	expectEvidenceError(t, cs, "backtest_details", req, "INVALID_CURSOR")
	for _, kind := range []string{"positions", "explanations", "trades"} {
		r := call("backtest_details", obj{"job_id": key, "kind": kind})
		if r["availability"] != "available" || r["count"] == float64(0) {
			t.Fatal(kind, r)
		}
	}
	web := httptest.NewServer(handler.ResearchFixture(client, 913))
	defer web.Close()
	read := func(suffix string) obj {
		res, e := http.Get(web.URL + "/api/v1/backtests/" + key + suffix)
		check(t, e)
		defer res.Body.Close()
		var body obj
		check(t, json.NewDecoder(res.Body).Decode(&body))
		if res.StatusCode != 200 {
			t.Fatal(suffix, body)
		}
		return body["data"].(obj)
	}
	website := read("/report")["report"].(obj)
	for field, v := range full["metrics"].(obj) {
		if fmt.Sprintf("%.6f", website[field]) != v.(obj)["value"] {
			t.Fatal(field, website[field], v)
		}
	}
	if read("")["config"].(obj)["commission_rate"] != full["config"].(obj)["commission_rate"] {
		t.Fatal("fee mismatch")
	}
	if n := len(read("/trades")["items"].([]any)); float64(n) != call("backtest_details", obj{"job_id": key, "kind": "trades"})["count"] {
		t.Fatal("trade mismatch")
	}
	if root := os.Getenv("MCP_BROWSER_ROOT"); root != "" {
		cmd := exec.CommandContext(ctx, "node", "scripts/mcp.save.mjs", web.URL, "/backtests/"+key+"?source=mcp", "report")
		cmd.Dir = root
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
	}
	// Simulate a saved private copy with one changed selection expression.
	copyJob, e := pg.NewJobRepository(db).Get(ctx, id)
	check(t, e)
	copyJob.StrategyID = 81
	copyJob.VersionID = 82
	copyJob.Formula = "CLOSE > 2"
	check(t, pg.InsertJob(ctx, db, copyJob))
	candidate := copyJob.ID
	run("INSERT INTO backtest_dispatch(job_id,input_digest,coverage,engine_version) SELECT $1,input_digest,coverage,engine_version FROM backtest_dispatch WHERE job_id=$2", candidate, id)
	rep, e := pg.NewReportRepository(db).Get(ctx, id)
	check(t, e)
	run("UPDATE backtest_report SET annual_return=0.18,max_drawdown=0.25 WHERE job_id=$1", id)
	rep.JobID = candidate
	rep.AnnualReturn = 0.15
	rep.MaxDrawdown = 0.19
	rep.TradeCount = 0
	check(t, pg.NewReportRepository(db).Save(ctx, rep))
	query := obj{"baseline_job_id": key, "candidate_job_id": fmt.Sprint(candidate), "objective": obj{"metric": "max_drawdown", "direction": "lower", "constraints": []obj{{"metric": "annual_return", "direction": "higher", "min_delta": "-2"}}}, "expected_changes": []string{"formula_text"}}
	comp := func() obj { return call("backtest_compare", query) }
	if r := comp(); r["verdict"] != "unmet" || r["checks"].([]any)[1].(obj)["value"] != "-3.000000" {
		t.Fatal(r)
	}
	query["expected_changes"] = []string{}
	if r := comp(); r["comparability"] != "incomparable" {
		t.Fatal(r)
	}
	query["expected_changes"] = []string{"formula_text"}
	run("UPDATE backtest_dispatch SET engine_version='legacy' WHERE job_id IN ($1,$2)", id, candidate)
	if r := comp(); r["comparability"] != "incomparable" {
		t.Fatal("unverified engine accepted")
	}
	run("UPDATE backtest_dispatch SET engine_version='daily-v1/plan-2' WHERE job_id IN ($1,$2)", id, candidate)
	run("UPDATE backtest_job SET config=jsonb_set(config,'{commission_rate}','0.01') WHERE id=$1", candidate)
	if r := comp(); r["comparability"] != "incomparable" || r["checks"] != nil {
		t.Fatal(r)
	}
	run("UPDATE backtest_job SET config=(SELECT config FROM backtest_job WHERE id=$2)-'coverage_digest' WHERE id=$1", candidate, id)
	if r := comp(); r["comparability"] != "incomparable" {
		t.Fatal(r)
	}
	details := obj{"job_id": fmt.Sprint(candidate), "kind": "trades"}
	if r := call("backtest_details", details); r["availability"] != "no_trades" {
		t.Fatal(r)
	}
	run("UPDATE backtest_report SET trade_count=2 WHERE job_id=$1", candidate)
	if r := call("backtest_details", details); r["availability"] != "unavailable" {
		t.Fatal(r)
	}
	run("UPDATE backtest_job SET user_id=999 WHERE id=$1", candidate)
	expectEvidenceError(t, cs, "backtest_compare", query, "NOT_FOUND")
	expectEvidenceError(t, cs, "backtest_report", obj{"job_id": fmt.Sprint(candidate)}, "NOT_FOUND")
}
