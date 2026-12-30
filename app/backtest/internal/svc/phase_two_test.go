package svc

import (
	"context"
	"database/sql"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	events "github.com/agoXQ/QuantLab/app/backtest/infrastructure/event"
	provider "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	_ "github.com/lib/pq"
)

func phaseDB(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("QL41_PG") == "" {
		t.Skip("requires empty disposable QL41_PG")
	}
	db, err := sql.Open("postgres", os.Getenv("QL41_PG"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestPhaseTwo(t *testing.T) {
	db := phaseDB(t)
	ctx := t.Context()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	sqlRun := func(s string) {
		t.Helper()
		if _, err := tx.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	phaseTables(sqlRun)
	runPhaseCases(t, ctx, tx, "prices", "408", "2025-02-09", false)
	j := phaseJob("EMA(C,3)", "prices", "408", "2025-02-09")
	reject := func(expr string) {
		t.Helper()
		j.Formula = expr
		_, why, e := prepareV7Evidence(ctx, tx, j, "none")
		if e != nil || why == "" {
			t.Errorf("accepted gap %s %s %v", expr, why, e)
		}
	}
	for _, expr := range []string{"DYNAINFO(26)", "DYNAINFO(27)", "DYNAINFO(93)", "DYNAINFO(94)", "TOTALHQINFO(5)", "DIVFACTOR(0)", "DIVFACTOR(1)", "DIVFACTOR(2)", "SUM(C,0)"} {
		x := phaseJob(expr, "prices", "408", "2025-02-09")
		if _, why, e := prepareV7Evidence(ctx, tx, x, "none"); e != nil || why != "" {
			t.Fatalf("%s %s %v", expr, why, e)
		}
		if expr == "TOTALHQINFO(5)" && x.Config.ReplayData.Market["2025-02-09"]["previous"] != 1 {
			t.Fatal("previous day missing")
		}
	}
	reject("CALCSTOCKINDEX('300750.SZ','BOLL',4)")
	sqlRun("update market_ingest.daily_revision_row set payload=payload||'{\"out_date\":\"2025-02-09\"}'::jsonb where revision_id=397")
	reject("INDUSTRY_RANK(C)")
	sqlRun("update market_ingest.daily_revision_row set payload=payload-'out_date' where revision_id=397")
	sqlRun("insert into market_ingest.daily_revision_row select revision_id,'000001.SZ',payload from market_ingest.daily_revision_row where revision_id=381")
	reject("TOTALHQINFO(5)")
	sqlRun("delete from market_ingest.daily_revision_row where object_code='000001.SZ'")
	sqlRun("update security set listing_date='2025-01-02'")
	reject("EMA(C,3)")
	sqlRun("update security set listing_date=null,exchange=''")
	reject("EMA(C,3)")
	sqlRun("update security set exchange='SZSE';update market_ingest.daily_revision set withdrawn=true where id in(394,396)")
	reject("DYNAINFO(26)")
	reject("DYNAINFO(27)")
	for _, expr := range []string{"DYNAINFO(93)", "DYNAINFO(94)"} {
		x := phaseJob(expr, "prices", "408", "2025-02-09")
		if _, why, e := prepareV7Evidence(ctx, tx, x, "none"); e != nil || why != "" || !x.Config.RequiresAmount {
			t.Fatal(expr, why, e)
		}
	}
	reject("DIVFACTOR(2)")
	sqlRun("update market_ingest.daily_revision set visible_at='2025-02-10' where id=395")
	reject("FINANCE(1)")
	sqlRun("delete from market_bar where trade_date='2025-01-01'")
	reject("EMA(C,3)")
	sqlRun(`create table market_ingest.equity_prefix(symbol text,data_version text,first_day date,join_day date,source text,stamp text,body jsonb);
 insert into market_ingest.equity_prefix values('300750.SZ','prices','2025-01-01','2025-01-02','tushare','32d56bd39c9387ce6674491fe155f078ff86196bb934f813ab51f96299fbc14b','[{"Day":"2025-01-01","Open":9,"High":11,"Low":8,"Close":10,"Volume":100,"Amount":1000},{"Day":"2025-01-02","Open":10,"High":12,"Low":9,"Close":11,"Volume":100,"Amount":1001}]')`)
	j.Config = job.Config{}
	if _, why, e := prepareV7Evidence(ctx, tx, j, "none"); e != nil || why != "" {
		t.Fatalf("verified prefix missing: %s %v", why, e)
	}
	sqlRun("update market_bar set close_price=12 where trade_date='2025-01-02'")
	reject("EMA(C,3)")
}

func phaseJob(expr, version, id, day string) *job.BacktestJob {
	j := &job.BacktestJob{Formula: expr, FormulaProfile: "tdx_daily_v1", Universe: []string{"300750"}, DataVersion: version, DailySnapshotID: id, IndicatorRevision: "0"}
	j.Range.End, _ = time.Parse(time.DateOnly, day)
	j.Range.Start = j.Range.End
	return j
}

func runPhaseCases(t *testing.T, ctx context.Context, db snapshotReader, version, id, day string, live bool) {
	raw, e := os.ReadFile("../../testdata/phase_two.txt")
	if e != nil {
		t.Fatal(e)
	}
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	rows, e := db.QueryContext(ctx, "select trade_date,open_price,high_price,low_price,close_price,volume,amount from market_bar where stock_code='300750' and trade_date<=$1 order by trade_date", day)
	if e != nil {
		t.Fatal(e)
	}
	var bars []marketdata.Bar
	for rows.Next() {
		var b marketdata.Bar
		if err := rows.Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); err != nil {
			t.Fatal(err)
		}
		bars = append(bars, b)
	}
	rows.Close()
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name, rest, _ := strings.Cut(line, " ")
		oracle, expr, _ := strings.Cut(rest, " ")
		want, e := strconv.ParseFloat(oracle, 64)
		if e != nil {
			t.Fatal(name, e)
		}
		if seen[name] || !strings.Contains(expr, name+"(") {
			t.Fatal(name)
		}
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			j := phaseJob(expr, version, id, day)
			r, why, err := prepareV7Evidence(ctx, db, j, "none")
			if err != nil {
				t.Fatal(err)
			}
			if live && name == "INDEX_CLOSE" {
				if why != "REFERENCE_NOT_PUBLISHED_GAP" && why != "REFERENCE_GAP" {
					t.Fatalf("expected late index rejection, received %s", why)
				}
				j.Config.ResearchIndex = true
				r, why, err = legacySnapshot(ctx, db, j, "none")
				if err != nil || why != "" || j.Config.ReplayData.IndexEvidence["index:000300.SH"][day] != 169739 {
					t.Fatalf("index evidence %s %v", why, err)
				}
				t.Log("legacy research=INDEX_MATCH")
			}
			if why != "" {
				t.Fatalf("%s %v", why, r.Issues)
			}
			req := executor.Request{Archived: true, Formula: expr, FormulaProfile: j.FormulaProfile, Universe: j.Universe, AsOfDate: j.Range.End, DataVersion: version, LookbackBars: j.Config.LookbackBars, DailySnapshotID: id, IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{"300750": bars}}
			var first float64
			for k := 0; k < 2; k++ {
				out, e := adapter.Execute(replaydata.With(ctx, j.Config.ReplayData), req)
				if live && name == "FILTER" && e == nil && len(out.Signals) == 0 && (len(bars)-1)%3 != 0 {
					t.Log("value=0 suppressed")
					continue
				}
				if e != nil || len(out.Signals) != 1 || math.IsNaN(out.Signals[0].Score) {
					t.Fatalf("%+v %v", out, e)
				}
				v := out.Signals[0].Score
				if k == 0 {
					first = v
					if !live {
						if math.Abs(v-want) > 1e-8 {
							t.Fatalf("value %v want %v", v, want)
						}
					}
					t.Logf("value=%g lookback=%d", v, req.LookbackBars)
				} else if first != v {
					t.Fatalf("replay %g != %g", v, first)
				}
			}
			checkPhaseJob(t, db, j, bars, adapter, live)

		})
	}
	if len(seen) != 41 {
		t.Fatal(len(seen))
	}
}

func TestPhaseTwoSample(t *testing.T) {
	if os.Getenv("QL41_SAMPLE") == "" {
		t.Skip("requires read-only market sample from 2026-12-25")
	}
	db, err := sql.Open("postgres", os.Getenv("QL41_SAMPLE"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	runPhaseCases(t, t.Context(), tx, "tushare-daily-raw-v1", "27859", "2026-12-25", true)
	j := phaseJob("EMA(C,3)", "tushare-daily-raw-v1", "27859", "2026-12-25")
	j.Universe = []string{"601226"}
	if _, why, e := prepareV7Evidence(t.Context(), tx, j, "none"); e != nil || why != "" {
		t.Fatal(why, e)
	}
	prefix := j.Config.ReplayData.Prefix["601226"]
	if len(prefix.Bars) != 15 || prefix.Bars[0].Day != "2014-12-11" || prefix.Bars[14].Day != "2014-12-31" {
		t.Fatal("prefix or overlap mismatch")
	}
	j.Config = job.Config{}
	j.Universe = []string{"000001"}
	if _, why, e := prepareV7Evidence(t.Context(), tx, j, "none"); e != nil || why != "DEPENDENCY_UNVERIFIED" {
		t.Fatal(why, e)
	}
}

func checkPhaseJob(t *testing.T, db snapshotReader, j *job.BacktestJob, bars []marketdata.Bar, adapter *strategy.FormulaExecutor, live bool) {
	t.Helper()
	ctx := t.Context()
	p := provider.NewInMemory()
	days := []time.Time{}
	prices := append([]marketdata.Bar(nil), bars...)
	last := prices[len(prices)-1]
	signalDate := "1250209"
	if live {
		j.Range.Start = prices[len(prices)-2].TradeDate
		signalDate = "1261224"
	} else {
		last.TradeDate = last.TradeDate.AddDate(0, 0, 1)
		last.High++
		last.Low++
		last.Close++
		last.Open++
		last.Amount++
		prices = append(prices, last)
	}
	for i := range prices {
		prices[i].StockCode = "300750"
		days = append(days, prices[i].TradeDate)
	}
	p.SetCalendar(days)
	p.SetBars("300750", prices)
	now := func() time.Time { return last.TradeDate }
	jobs := mem.NewJobRepository()
	svc := app.NewService(app.Dependencies{Jobs: jobs, Orders: mem.NewOrderRepository(), Trades: mem.NewTradeRepository(), Portfolios: mem.NewPortfolioRepository(), Reports: mem.NewReportRepository(), Executor: adapter, Matching: matching.NewNextOpenEngine(matching.EngineConfig{Now: now}), MarketData: p, OpenFrozen: func(context.Context, *job.BacktestJob) (marketdata.Provider, error) { return p, nil }, Publisher: events.Noop{}, Clock: now})
	j.Status = vo.JobStatusCreated
	j.InitialCapital = 100000
	j.UserID = 1
	j.Config.RebalanceFrequency = vo.RebalanceDaily
	j.Config.MaxPositionCount = 1
	j.Config.WarmupStart = days[0].Format(time.DateOnly)
	j.Range.End = last.TradeDate
	if strings.HasPrefix(j.Formula, "FILTER(") || strings.HasPrefix(j.Formula, "INBLOCK(") || strings.HasPrefix(j.Formula, "NAMEINCLUDE(") || strings.HasPrefix(j.Formula, "NAMELIKE(") {
		j.Formula = "(" + j.Formula + ") AND DATE()=" + signalDate
	} else {
		j.Formula = "ISVALID(" + j.Formula + ") AND DATE()=" + signalDate
	}
	j.Config.LookbackBars = 0
	if live && strings.Contains(j.Formula, "TOTALHQINFO") {
		// Dec 24 was verified as a server-side aggregate only. The runner
		// receives that observation as a fixture, not a simulated full market.
		if j.Config.ReplayData.Market["2026-12-25"]["amount"] != 12349.9539524795 {
			t.Fatal("Dec 25 turnover")
		}
		j.Config.ReplayData.Market["2026-12-24"] = map[string]float64{"amount": 12058.1135787003}
		j.Config.LookbackBars = 1
	} else if _, why, e := prepareV7Evidence(ctx, db, j, "none"); why != "" || e != nil {
		t.Fatal(why, e)
	}
	j.Config.SnapshotID = "fixture"
	if err := jobs.Create(ctx, j); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Run(ctx, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Trades) != 1 || math.Abs(result.Trades[0].Price-last.Open) > 1e-6 || len(result.Snapshots) != 2 || len(result.Snapshots[0].Positions) != 0 || len(result.Snapshots[1].Positions) != 1 {
		t.Fatalf("snapshots %d trades %d", len(result.Snapshots), len(result.Trades))
	}
	t.Logf("fill=%g date=%s", result.Trades[0].Price, last.TradeDate.Format(time.DateOnly))
}

func TestPhaseTwoContinuation(t *testing.T) {
	_, ev := buildFormulaStackWithDailyFields(true)
	a := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	start := time.Date(2024, 11, 1, 0, 0, 0, 0, time.UTC)
	bars := make([]marketdata.Bar, 270)
	for i := range bars {
		x := 100 + math.Sin(float64(i)*.21)*20
		bars[i] = marketdata.Bar{TradeDate: start.AddDate(0, 0, i), Open: x - 1, High: x + 2, Low: x - 3, Close: x, Volume: 100}
	}
	snap := &replaydata.Snapshot{Version: "v", HistoryStart: map[string]string{"300750": start.Format(time.DateOnly)}}
	for _, expr := range []string{"EMA(C,10)", "MACD(C,12,26,9)", "ATR(H,L,C,14)", "RSI(C,14)", "SAR(3,2,20)", "SUM(C,0)", "BARSLAST(C>115)", "VALUEWHEN(C>115,C)"} {
		t.Run(expr, func(t *testing.T) {
			req := executor.Request{Archived: true, Formula: expr, FormulaProfile: "tdx_daily_v1", Universe: []string{"300750"}, DataVersion: "v", LookbackBars: 270, Bars: map[string][]marketdata.Bar{"300750": bars}}
			ctx := replaydata.With(t.Context(), snap)
			for _, n := range []int{127, 128, 129, 256, 270, 260, 269} {
				req.AsOfDate = bars[n-1].TradeDate
				out, e := a.Execute(ctx, req)
				if e != nil || len(out.Signals) != 1 {
					t.Fatal(out, e)
				}
				fresh := req
				fresh.Bars = map[string][]marketdata.Bar{"300750": bars[:n]}
				ref, e := a.Execute(replaydata.With(t.Context(), snap), fresh)
				if e != nil || len(ref.Signals) != 1 || ref.Signals[0].Score != out.Signals[0].Score {
					t.Fatal(n, ref, out, e)
				}
			}
			if expr == "EMA(C,10)" {
				cache, _ := replaydata.Attempt(ctx)
				count := 0
				cache.Range(func(_, v any) bool { count++; return true })
				if count == 0 {
					t.Error("missing EMA checkpoint")
				}
			}
			revised := append([]marketdata.Bar(nil), bars...)
			revised[264].Close += 5
			req.Bars["300750"] = revised
			out, e := a.Execute(ctx, req)
			ref, e2 := a.Execute(replaydata.With(t.Context(), snap), req)
			if e != nil || e2 != nil || len(out.Signals) != 1 || len(ref.Signals) != 1 || out.Signals[0].Score != ref.Signals[0].Score {
				t.Fatal("revision", out, ref, e, e2)
			}
			req.Bars["300750"] = bars[1:]
			if _, e := a.Execute(replaydata.With(t.Context(), snap), req); e == nil {
				t.Error("accepted truncated seed")
			}
		})
	}
}

func phaseTables(sqlRun func(string)) {
	sqlRun(`create schema market_ingest;
 create table market_ingest.daily_revision(id bigint primary key,source text default 'daoshare',dataset text,trade_date date,visible_at timestamptz,withdrawn boolean default false,revision_scope text default 'full',row_count int default 1);
 create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 create temp table security(id bigint,stock_code text,exchange text,asset_type text,listing_date date,delisting_date date);
 insert into security values(1,'300750','SZSE','STOCK',null,null);
 create temp table trading_calendar(trade_date date,is_open bool);
 insert into trading_calendar select date '2025-01-01'+i,true from generate_series(0,40)i;
 create temp table market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric,adj_factor numeric);
 insert into market_bar select '300750',trade_date,'day','prices',9+i,11+i,8+i,10+i,100,1000+i,null from (select trade_date,trade_date-date '2025-01-01' i from trading_calendar)t;
 insert into market_ingest.daily_revision(id,dataset,trade_date,visible_at) select (trade_date-date '2025-01-01')*10+v,d,trade_date,trade_date+time '06:00' from trading_calendar cross join (values(1,'daily'),(2,'index_daily'),(3,'stock_basic'),(4,'stk_limit'),(5,'daily_basic'),(6,'adj_factor'),(7,'index_member_all'),(8,'trade_cal'))a(v,d);
 insert into market_ingest.daily_revision_row select id,case dataset when 'index_daily' then '000300.SH' when 'trade_cal' then 'SSE' else '300750.SZ' end,jsonb_build_object('list_date','2025-01-01','exchange','SZSE','ts_code','300750.SZ','is_open',true,'in_date','2025-01-01','is_new','Y','l1_code','A','l1_name','农业','l3_name','种植','l3_code','B','total_share',1,'adj_factor',2,'up_limit',49,'down_limit',2,'pre_close',9+id/10,'close',10+id/10,'vol',100,'pct_chg',1,'amount',100000) from market_ingest.daily_revision;`)
}
