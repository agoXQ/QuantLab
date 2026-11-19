package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Only use a disposable database: this test removes fixture metadata/factors.
func TestMaintenanceIntegration(t *testing.T) {
	dsn := os.Getenv("MARKET_MAINTAIN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable MARKET_MAINTAIN_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = postgres.EnsureSchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`DROP TABLE IF EXISTS market_maintenance_progress,market_adjustment_factor,market_factor_day,market_maintenance_request; DELETE FROM market_bar; DELETE FROM security;`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	day := now.AddDate(0, 0, -1).Format("2006-01-02")
	compact := now.AddDate(0, 0, -1).Format("20060102")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			API    string         `json:"api_name"`
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		var fields []string
		var items [][]any
		switch req.API {
		case "stock_basic":
			fields = []string{"ts_code", "symbol", "name", "exchange", "industry", "list_date", "delist_date", "market"}
			items = [][]any{{"600000.SH", "600000", "测试股票", "SSE", "银行", "19990101", "", "主板"}}
		case "adj_factor":
			fields = []string{"ts_code", "trade_date", "adj_factor"}
			items = [][]any{{"600000.SH", compact, 2.5}}
		case "trade_cal":
			fields = []string{"cal_date", "is_open"}
			from, _ := time.Parse("20060102", req.Params["start_date"].(string))
			end, _ := time.Parse("20060102", req.Params["end_date"].(string))
			for d := from; !d.After(end); d = d.AddDate(0, 0, 1) {
				items = append(items, []any{d.Format("20060102"), 1})
			}
		default:
			t.Errorf("unexpected API %s", req.API)
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"fields": fields, "items": items}})
	}))
	defer server.Close()
	binary := filepath.Join(t.TempDir(), "maintain")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	call := func(args ...string) {
		t.Helper()
		cmd := exec.Command(binary, append(args, "--endpoint", server.URL)...)
		cmd.Env = append(os.Environ(), "MARKET_SYNC_DSN="+dsn, "TUSHARE_TOKEN=test-only")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	call("--task", "securities", "--status", "L")
	call("--task", "securities", "--status", "L")
	var name string
	if err = db.QueryRow(`SELECT stock_name FROM security WHERE stock_code='600000'`).Scan(&name); err != nil || name != "测试股票" {
		t.Fatal(name, err)
	}
	if _, err = db.Exec(`INSERT INTO market_bar(stock_code,trade_date,period,data_version) VALUES('600000',$1,'day','fixture') ON CONFLICT DO NOTHING`, day); err != nil {
		t.Fatal(err)
	}
	call("--task", "factors", "--start", day)
	var factor float64
	if err = db.QueryRow(`SELECT adj_factor FROM market_adjustment_factor WHERE stock_code='600000' AND trade_date=$1`, day).Scan(&factor); err != nil || factor != 2.5 {
		t.Fatal(factor, err)
	}
	// Keep a completed old date outside refresh window: no provider requests needed.
	call("--task", "calendar", "--start", time.Date(now.Year()+1, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02"))
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM market_maintenance_progress`).Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}

func TestFactorIntervalFloor(t *testing.T) {
	for _, seconds := range []int{0, 65, 3600} {
		if validateInterval("factors", time.Duration(seconds)*time.Second) == nil {
			t.Fatalf("accepted short factor interval %d", seconds)
		}
	}
	for _, seconds := range []int{3601, 3700, 7200} {
		if err := validateInterval("factors", time.Duration(seconds)*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	if err := validateInterval("calendar", 65*time.Second); err != nil {
		t.Fatal(err)
	}
}
