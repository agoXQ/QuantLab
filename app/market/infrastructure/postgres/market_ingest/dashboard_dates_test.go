package marketingest

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"
)

// Use an empty disposable database. The package's other integration tests
// publish their own daoshare days, so they must use a different database.
func TestDashboardTradingDates(t *testing.T) {
	dsn := os.Getenv("MARKET_DATES_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_DATES_TEST_DSN to an empty ql_market_dates_test database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	var fresh bool
	if err := db.QueryRowContext(ctx, `SELECT current_database()='ql_market_dates_test'
		AND to_regnamespace('market_ingest') IS NULL`).Scan(&fresh); err != nil || !fresh {
		t.Fatalf("requires a fresh ql_market_dates_test database: %v", err)
	}
	if err := EnsureDashboardSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	d := Dashboard{DB: db}
	type quote struct {
		Code  string
		Close int
	}
	check := func(name, view, date, filter string, wantDate any, want quote) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			var raw json.RawMessage
			var err error
			switch view {
			case "sectors":
				raw, err = d.Sectors(ctx, date)
			case "sector":
				raw, err = d.Sector(ctx, date, filter)
			case "etfs":
				raw, err = d.ETFs(ctx, date, filter)
			default:
				t.Fatal("unknown dashboard", view)
			}
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Date   json.RawMessage
				Sector *quote
				Items  []quote
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			wantJSON, _ := json.Marshal(wantDate)
			if string(got.Date) != string(wantJSON) {
				t.Errorf("date = %s, want %s", got.Date, wantJSON)
			}
			if view == "sector" {
				if got.Sector != nil {
					got.Items = []quote{*got.Sector}
				}
			} else if got.Items == nil {
				t.Fatal("expected an items array")
			}
			if want.Code == "" {
				if len(got.Items) != 0 {
					t.Errorf("got %+v, want no quotes", got.Items)
				}
			} else if len(got.Items) != 1 || got.Items[0] != want {
				t.Errorf("got %+v, want only %+v", got.Items, want)
			}
		})
	}
	check("empty sectors", "sectors", "", "", nil, quote{})
	check("empty sector", "sector", "", "BK1.DC", nil, quote{})
	check("empty ETFs", "etfs", "", "", nil, quote{})

	_, err = db.ExecContext(ctx, `
		INSERT INTO market_ingest.market_overview VALUES ('daoshare','2026-12-28',1,1,0,0,0,100);
		INSERT INTO market_ingest.sector_daily(source,trade_date,ts_code,close) VALUES
			('daoshare','2026-12-23','BK1.DC',23),
			('daoshare','2026-12-24','BK1.DC',24),
			('daoshare','2026-12-29','BK2.DC',29),
			('other','2026-12-30','BK1.DC',30);
		INSERT INTO market_ingest.security_reference(source,dataset,ts_code,list_date,list_status,index_code) VALUES
			('daoshare','etf_basic','510001.SH',NULL,'L','INDEX1'),
			('daoshare','etf_basic','510002.SH','2026-12-25','L','INDEX2'),
			('daoshare','etf_basic','510003.SH','2026-12-31','L','INDEX3'),
			('other','etf_basic','510004.SH',NULL,'L','INDEX4'),
			('daoshare','stock_basic','510005.SH',NULL,'L',NULL);
		INSERT INTO market_ingest.daily_price(source,dataset,trade_date,ts_code,close) VALUES
			('daoshare','fund_daily','2026-12-22','510001.SH',22),
			('daoshare','fund_daily','2026-12-25','510002.SH',25),
			('daoshare','fund_daily','2026-12-29','510003.SH',29),
			('daoshare','fund_daily','2026-12-29','510004.SH',29),
			('daoshare','fund_daily','2026-12-29','510005.SH',29),
			('daoshare','fund_daily','2026-12-29','510006.SH',29),
			('other','fund_daily','2026-12-30','510004.SH',30),
			('daoshare','daily','2026-12-28','510001.SH',28);`)
	if err != nil {
		t.Fatal(err)
	}
	check("latest sector list", "sectors", "", "", "2026-12-29", quote{"BK2.DC", 29})
	check("latest by code", "sector", "", "BK1.DC", "2026-12-24", quote{"BK1.DC", 24})
	check("unknown code", "sector", "", "BK3.DC", nil, quote{})
	check("latest eligible ETFs", "etfs", "", "", "2026-12-25", quote{"510002.SH", 25})
	check("filter after date", "etfs", "", "INDEX1", "2026-12-25", quote{})
	check("explicit sector day", "sector", "2026-12-23", "BK1.DC", "2026-12-23", quote{"BK1.DC", 23})
	check("explicit ETF day", "etfs", "2026-12-22", "INDEX1", "2026-12-22", quote{"510001.SH", 22})
	check("empty requested sector list", "sectors", "2026-12-25", "", "2026-12-25", quote{})
	check("empty requested sector", "sector", "2026-12-29", "BK1.DC", "2026-12-29", quote{})
	check("empty requested ETFs", "etfs", "2026-12-29", "", "2026-12-29", quote{})
}
