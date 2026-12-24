package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestChartRevision(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a disposable market database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	s, e := Open(ctx, db, "daoshare")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	day, _ := time.Parse(time.DateOnly, "2019-06-06")
	save := func(key string, v map[string]any) {
		v["ts_code"] = "000001.SZ"
		v["trade_date"] = "20190606"
		if e := s.Save(ctx, key, day, []map[string]any{v}); e != nil {
			t.Fatal(key, e)
		}
	}
	save("daily", map[string]any{"open": 10, "close": 11, "high": 11, "low": 9, "pre_close": 10, "vol": 300, "amount": 500})
	save("cyq_perf", map[string]any{"winner_rate": 70})
	save("top_list", map[string]any{"reason": "异常", "net_amount": 50})
	save("margin_detail", map[string]any{"rzmre": 100, "rzche": 70})
	save("limit_list_d", map[string]any{"open_times": 2, "limit": "U"})
	save("moneyflow_dc", map[string]any{"net_amount": 2, "buy_elg_amount": 5, "buy_lg_amount": -3})
	save("bak_daily", map[string]any{"buying": 120, "selling": 50})
	save("daily_basic", map[string]any{"turnover_rate_f": 3, "pb": 2, "total_mv": 170})
	result, e := (Dashboard{DB: db}).ChartContext(ctx, "000001", "2019-06-01", "2019-06-06", "", "", "chips,events,margin,board,breadth,relative,flow,valuation")
	if e != nil {
		t.Fatal(e)
	}
	var r struct {
		Version string
		Rows    []struct {
			Values map[string]any
			Events []map[string]any
		}
	}
	if json.Unmarshal(result, &r) != nil || len(r.Rows) != 1 || r.Rows[0].Values["margin"] != float64(30) || r.Rows[0].Values["winner"] != float64(70) || len(r.Rows[0].Events) != 2 {
		t.Fatal(string(result))
	}
	v := r.Rows[0].Values
	if v["elg"] != float64(50000) || v["lg"] != float64(-30000) || v["buy"] != float64(12000) || v["market_cap"] != float64(1700000) || v["turnover"] != float64(3) {
		t.Fatal(v)
	}
	save("cyq_perf", map[string]any{"winner_rate": 80})
	if _, e = (Dashboard{DB: db}).ChartContext(ctx, "000001", "2019-06-01", "2019-06-06", "", r.Version, "chips"); e != ErrChartVersion {
		t.Fatal("expected changed version", e)
	}
	if err := s.Withdraw(ctx, "cyq_perf", day); err != nil {
		t.Fatal(err)
	}
	data, err := (Dashboard{DB: db}).ChartContext(ctx, "000001", "2019-06-01", "2019-06-06", "", "", "chips")
	if err != nil || strings.Contains(string(data), "winner") {
		t.Fatal("withdrawn data visible", err)
	}
}

// Dedicated empty database only. Exercise both optional joins together without
// requiring a production breadth publication.
func TestCombinedChartWindow(t *testing.T) {
	dsn := os.Getenv("CHART_WINDOW_TEST_DSN")
	if dsn == "" {
		t.Skip("requires empty chart database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	if e = EnsureDashboardSchema(ctx, db); e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`create schema breadth;
 create table breadth.current(id boolean,version text);insert into breadth.current values(true,'snapshot-daily-v4');
 create table breadth.total(version text, day date,j int,n int,above int);
 create table breadth.calendar(version text,day date,ready boolean);
 insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close) select 'daoshare','daily','000001.SZ',date '2020-01-01'+i,10 from generate_series(0,250) i;
 insert into breadth.total select 'breadth-daily-v4',trade_date,1,600,360 from market_ingest.daily_price;
 insert into breadth.calendar select 'breadth-daily-v4',trade_date,true from market_ingest.daily_price;`)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`
 insert into market_ingest.session select 'daoshare',trade_date,true from market_ingest.daily_price;
 insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close) select 'daoshare','index_daily','000300.SH',trade_date,100 from market_ingest.session;
 insert into market_ingest.sector_member values ('daoshare','2020-01-23','BK1.DC','000001.SZ','stock'),('daoshare','2020-01-23','BK2.DC','000001.SZ','stock');
 insert into market_ingest.sector_label values ('daoshare','2020-01-23','BK1.DC','one','行业板块',7,5),('daoshare','2020-01-23','BK2.DC','two','行业板块',4,2);
 insert into market_ingest.sector_member values('daoshare','2020-01-21','BK1.DC','000001.SZ','stock');
 insert into market_ingest.sector_label values('daoshare','2020-01-21','BK1.DC','test','行业板块',7,5);
 insert into market_ingest.money_flow(source,scope,trade_date,code,net_amount_rate) values ('daoshare','moneyflow_ind_dc','2020-01-21','BK1.DC',2);`)
	if e != nil {
		t.Fatal(e)
	}
	store, e := Open(ctx, db, "daoshare")
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	for _, date := range []string{"2020-01-01", "2020-01-21"} {
		day, _ := time.Parse(time.DateOnly, date)
		factor := 1
		if day.Day() == 21 {
			factor = 2
		}
		if e = store.SaveWithVisibility(ctx, "adj_factor", day, day, []map[string]any{{"ts_code": "000001.SZ", "adj_factor": factor}}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec(monthDDL); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 select 'daoshare',ds,trade_date,1,now(),1,'window' from market_ingest.session cross join unnest(array['daily','dc_index','dc_member','moneyflow_ind_dc']) ds`); e != nil {
		t.Fatal(e)
	}
	for m := 1; m <= 9; m++ {
		if _, e = RefreshChartMonth(ctx, db, time.Date(2020, time.Month(m), 1, 0, 0, 0, 0, time.UTC)); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("CHART_MONTH_READ", "1")
	var times []time.Duration
	d := Dashboard{DB: db}
	for _, size := range []int{240, 249, 250, 251} {
		end := time.Date(2020, 1, size, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		for _, g := range []string{"chips", "margin", "valuation", "flow", "board", "events", "chips,margin,valuation,flow"} {
			start := time.Now()
			b, err := d.ChartContext(ctx, "000001.SZ", "2020-01-01", end, "", "", g)
			t.Setenv("CHART_MONTH_READ", "0")
			old, oldErr := d.ChartContext(ctx, "000001.SZ", "2020-01-01", end, "", "", g)
			t.Setenv("CHART_MONTH_READ", "1")
			if oldErr != nil || string(b) != string(old) {
				t.Fatalf("monthly parity %s %d %v", g, size, oldErr)
			}
			var page struct {
				Rows []struct {
					TradeDate string `json:"trade_date"`
				}
				Next string
			}
			if err != nil || json.Unmarshal(b, &page) != nil || len(page.Rows) != min(size, 250) || page.Rows[len(page.Rows)-1].TradeDate != end || (page.Next != "") != (size > 250) || time.Since(start) >= 2*time.Second {
				t.Fatalf("%s %d %s %v", g, size, time.Since(start), err)
			}
		}
	}
	for i := 0; i < 51; i++ {
		t0 := time.Now()
		b, err := d.ChartContext(ctx, "000001.SZ", "2020-01-01", "2020-12-31", "", "", "board,breadth,relative,flow,events")
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			times = append(times, time.Since(t0))
		}
		var r struct {
			Rows []struct{ Values map[string]float64 }
			Next string
		}
		if json.Unmarshal(b, &r) != nil || len(r.Rows) != 250 || r.Next != "2020-01-02" || r.Rows[0].Values["ma5"] != 60 {
			t.Fatal("invalid page or breadth")
		}
		v := r.Rows[19].Values
		if v["relative"] != 100 || v["up"] != 7 || v["down"] != 5 || v["sector_rate"] != 2 {
			t.Fatal(v)
		}
		if _, ok := v["industry"]; ok {
			t.Fatal("industry fallback should not exist")
		}
		if _, ok := r.Rows[21].Values["up"]; ok {
			t.Fatal("ambiguous industry should be omitted")
		}
		if _, ok := r.Rows[20].Values["sector_rate"]; ok {
			t.Fatal("carried a constituent list forward")
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	t.Log("250-day p95", times[47])
	if times[47] > 500*time.Millisecond {
		t.Fatal("query budget exceeded")
	}
}
func TestChartMemberDates(t *testing.T) {
	if !strings.Contains(relativeJoin, "(payload->>'in_date')::date") || !strings.Contains(relativeJoin, "(payload->>'out_date')") && !strings.Contains(relativeJoin, "nullif(payload->>'out_date'") {
		t.Fatal("membership dates must match normalized catalogue dates")
	}
}

func TestChartProjection(t *testing.T) {
	for group, exclude := range map[string][]string{
		"chips":     {"money_flow", "stock_daily_metric", "stock_trade_direction", "margin_detail", "sector_member"},
		"valuation": {"daily_revision_row", "money_flow", "sector_member"},
		"margin":    {"cyq_perf", "stock_daily_metric", "money_flow"},
	} {
		q := chartQuery(map[string]bool{group: true}, false)
		for _, table := range exclude {
			if strings.Contains(q, table) {
				t.Errorf("%s reads %s", group, table)
			}
		}
	}
}
func TestMarketFlowBound(t *testing.T) {
	if !strings.Contains(chartQuery(map[string]bool{"flow": true}, false), "mkt.trade_date between") {
		t.Error("market flow scans outside window")
	}
}

func TestChartMarketRules(t *testing.T) {
	if chartGap("margin_detail", []string{"600000.SH", "600001.SH"}, map[string]bool{"600000.SH": true}) != "" {
		t.Error("single participating exchange")
	}
	if chartGap("cyq_perf", nil, nil) == "" {
		t.Error("unknown universe accepted")
	}
	if ChartDataset("top_list") || ChartDataset("limit_list_d") {
		t.Error("sparse events require no full universe")
	}
}

// Every day can have hundreds of industry labels. The cold path must not
// probe the full membership tree once per label and per day.
func TestChartFlowMemberWindow(t *testing.T) {
	for _, board := range []bool{false, true} {
		q := chartQuery(map[string]bool{"flow": true, "board": board}, false)
		if !strings.Contains(q, "c.con_code=$1") || !strings.Contains(q, "c.trade_date between") || strings.Contains(q, "c.ts_code=l.ts_code and c.con_code=$1") {
			t.Error("flow probes each industry instead of bounding the symbol's membership window")
		}
	}
}
