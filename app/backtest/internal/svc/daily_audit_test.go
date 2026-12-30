package svc

import (
	"context"
	"database/sql"
	"encoding/json"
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
)

// TestDailyAudit emits date-truncated replay observations for the independent
// audit_daily.py oracle. Use isolated copies only and destroy the output after comparison.
func TestDailyAudit(t *testing.T) {
	dsn := os.Getenv("QL38_WIDE")
	version := "2026.06.18.135738"
	if copyDSN := os.Getenv("QL40_MARKET"); copyDSN != "" {
		dsn = copyDSN
		version = "tushare-daily-raw-v1"
	}
	if dsn == "" {
		t.Skip("isolated wide copy required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const code = "688348"

	rows, err := db.Query(`select c.trade_date,b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount from trading_calendar c join security s on s.stock_code=$1 left join market_bar b on b.stock_code=s.stock_code and b.trade_date=c.trade_date and b.data_version=$2 and b.period='day' where c.is_open and c.trade_date between s.listing_date and '2024-12-31' order by c.trade_date`, code, version)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var bars []marketdata.Bar
	for rows.Next() {
		b := marketdata.Bar{StockCode: code}
		if e := rows.Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
			t.Fatal(e)
		}
		if b.Low <= 0 || b.High < max(b.Close, b.Open) || b.Low > min(b.Close, b.Open) || len(bars) > 0 && !b.TradeDate.After(bars[len(bars)-1].TradeDate) {
			t.Fatal(b)
		}
		bars = append(bars, b)
		t.Logf("input %s %g %g %g %g %d %g", b.TradeDate.Format(time.DateOnly), b.Open, b.High, b.Low, b.Close, b.Volume, b.Amount)
	}
	if rows.Err() != nil || len(bars) != 626 || bars[0].TradeDate.Format(time.DateOnly) != "2022-06-08" {
		t.Fatal(len(bars), rows.Err())
	}
	data := &replaydata.Snapshot{Version: version, HistoryStart: map[string]string{code: "2022-06-08"}}
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	ctx := replaydata.With(t.Context(), data)
	for _, phase := range []string{"one", "two"} {
		raw, e := os.ReadFile("../../testdata/phase_" + phase + ".txt")
		if e != nil {
			t.Fatal(e)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			name, expr, _ := strings.Cut(line, " ")
			if phase == "two" {
				_, expr, _ = strings.Cut(expr, " ")
				if name == "FINANCE" {
					break
				}
			}
			if name == "ACOS" || name == "ASIN" {
				expr = strings.Replace(expr, "C/5", "C/H", 1)
			}
			// Use raw outputs for the window and arithmetic functions.
			if v, ok := auditExpressions[name]; ok {
				expr = v
			}
			t.Run(name, func(t *testing.T) {
				n := 0
				first := -1
				for i, b := range bars {
					if b.TradeDate.Year() != 2024 {
						continue
					}
					req := executor.Request{Archived: true, Formula: expr, FormulaProfile: "tdx_daily_v1", Universe: []string{code}, AsOfDate: b.TradeDate, DataVersion: version, LookbackBars: i + 1, IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{code: bars[: i+1 : i+1]}}
					result, err := adapter.Execute(ctx, req)
					if err != nil {
						t.Fatal(i, err)
					}
					var score *float64
					if len(result.Signals) > 1 {
						t.Fatal("duplicate signal")
					}
					if len(result.Signals) == 1 {
						sig := result.Signals[0]
						if name == "REFDATE" && b.TradeDate.Format(time.DateOnly) == "2024-01-02" && sig.StockCode == code && math.IsNaN(sig.Score) {
							t.Logf("audit %s 2024-01-02 null", name)
							n++
							continue
						}
						if sig.StockCode != code || math.IsNaN(sig.Score) || math.IsInf(sig.Score, 0) {
							t.Fatal(sig)
						}
						score = &sig.Score
						if first < 0 && sig.Score > 0 {
							first = i
						}
					}
					encoded, _ := json.Marshal(score)
					t.Logf("audit %s %s %s", name, b.TradeDate.Format(time.DateOnly), encoded)
					n++
				}
				if n != 242 {
					t.Fatal(n)
				}
				t.Logf("expression %s %s", name, expr)
				runDailyOrders(t, expr, bars, adapter, data, first, 242)
			})
		}
	}
}

var auditExpressions = map[string]string{
	"ABS":          "ABS(-C)",
	"ACOS":         "ACOS(C/H)",
	"ASIN":         "ASIN(C/H)",
	"ATAN":         "ATAN(C)",
	"AMO":          "AMO()",
	"BETWEEN":      "BETWEEN(C,L,H)",
	"CEILING":      "CEILING(C+0.1)",
	"CODE":         "STRCMP(CODE(),'688348')",
	"DATE":         "DATE()",
	"DTPRICE":      "DTPRICE(C,0.1)",
	"FLOOR":        "FLOOR(C+0.3)",
	"FRACPART":     "FRACPART(C+0.5)",
	"IFC":          "IFC(C>O,C,O)",
	"IFN":          "IFN(C>O,O,C)",
	"INTPART":      "INTPART(C+0.1)",
	"LN":           "LN(C)",
	"LOG":          "LOG(C)",
	"MAX":          "MAX(C,O)",
	"MAX6":         "MAX6(C,O,H,L,0,1)",
	"MIN":          "MIN(C,O)",
	"MIN6":         "MIN6(C,O,H,L,H,H)",
	"POW":          "POW(C,2)",
	"RANGE":        "RANGE(C,L,H)",
	"REVERSE":      "REVERSE(C)",
	"ROUND":        "ROUND(C+0.2)",
	"ROUND2":       "ROUND2(C+0.211,2)",
	"SQRT":         "SQRT(C*C)",
	"ZTPRICE":      "ZTPRICE(C,0.1)",
	"AVG":          "AVG(C,3)",
	"BARSSINCEN":   "BARSSINCEN(C>3,3)",
	"BOLL":         "BOLL(C,3,2)",
	"BOLL_MID":     "BOLL_MID(C,3,2)",
	"BOLL_DOWN":    "BOLL_DOWN(C,3,2)",
	"BOLL_UP":      "BOLL_UP(C,3,2)",
	"CCI":          "CCI(H,L,C,3)",
	"COUNT":        "COUNT(C>O,3)",
	"CROSS":        "CROSS(C,O)",
	"CROSSDOWN":    "CROSSDOWN(C,O)",
	"EXIST":        "EXIST(C>O,2)",
	"EVERY":        "EVERY(C>O,3)",
	"FINDHIGH":     "FINDHIGH(C,1,3,2)",
	"FINDHIGHBARS": "FINDHIGHBARS(C,1,3,2)",
	"FINDLOW":      "FINDLOW(C,1,3,1)",
	"FINDLOWBARS":  "FINDLOWBARS(C,1,3,1)",
	"HHV":          "HHV(C,3)",
	"HHVBARS":      "HHVBARS(C,3)",
	"HHVLLV":       "HHVLLV(C,0,2,1)",
	"HOD":          "HOD(C,3)",
	"LLV":          "LLV(C,3)",
	"LLVBARS":      "LLVBARS(C,3)",
	"LOD":          "LOD(C,3)",
	"LONGCROSS":    "LONGCROSS(C,O,2)",
	"MA":           "MA(C,3)",
	"MULAR":        "MULAR(C,3)",
	"REF":          "REF(C,2)",
	"REFDATE":      "REFDATE(C,1240103)",
	"REFV":         "REFV(C,2)",
	"ROC":          "ROC(C,2)",
	"STD":          "STD(C,3)",
	"SUM":          "SUM(C,3)",
	"TR":           "TR(H,L,C)",
	"UPDOWN":       "UPDOWN(C)",
	"WMA":          "WMA(C,3)",
	"WR":           "WR(H,L,C,3)",
	"UNIVERSE_AVG": "UNIVERSE_AVG(C)",
}

func runDailyOrders(t *testing.T, expr string, bars []marketdata.Bar, adapter *strategy.FormulaExecutor, data *replaydata.Snapshot, first, sessions int) {
	t.Helper()
	stock := bars[0].StockCode
	days := make([]time.Time, len(bars))
	for i, b := range bars {
		days[i] = b.TradeDate
	}
	p := provider.NewInMemory()
	p.SetCalendar(days)
	p.SetBars(stock, bars)
	j := phaseJob(expr, data.Version, "", days[len(days)-1].Format(time.DateOnly))
	j.Universe = []string{stock}
	j.Range.Start = days[len(days)-sessions]
	j.UserID = 1
	if x := data.Extended; x != nil && x.Grant > 0 {
		j.UserID = x.Owner
		j.AccountSnapshotID = strconv.FormatInt(x.Grant, 10)
	}
	j.Status = vo.JobStatusCreated
	j.InitialCapital = 1000000
	j.Config.RebalanceFrequency = vo.RebalanceDaily
	j.Config.MaxPositionCount = 1
	j.Config.SnapshotID = "isolated-daily-audit"
	j.Config.ReplayData = data
	j.Config.WarmupStart = days[0].Format(time.DateOnly)
	j.Config.LookbackBars = max(20, len(bars))
	jobs := mem.NewJobRepository()
	svc := app.NewService(app.Dependencies{Jobs: jobs, Orders: mem.NewOrderRepository(), Trades: mem.NewTradeRepository(), Portfolios: mem.NewPortfolioRepository(), Reports: mem.NewReportRepository(), Executor: adapter, Matching: matching.NewNextOpenEngine(matching.EngineConfig{Now: time.Now}), MarketData: p, OpenFrozen: func(context.Context, *job.BacktestJob) (marketdata.Provider, error) { return p, nil }, Publisher: events.Noop{}, Clock: time.Now})
	if err := jobs.Create(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Run(t.Context(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Snapshots) != sessions {
		t.Fatal("daily reports", len(result.Snapshots))
	}
	if first < 0 || first == len(bars)-1 {
		if len(result.Trades) != 0 {
			t.Fatal("unexpected fill")
		}
		t.Log("orders none")
		return
	}
	if len(result.Trades) != 1 {
		t.Fatalf("expected one fill after %s, got %d", days[first], len(result.Trades))
	}
	trade := result.Trades[0]
	if trade.StockCode != stock || trade.Price != bars[first+1].Open || trade.TradeTime.Format(time.DateOnly) != days[first+1].Format(time.DateOnly) {
		t.Fatalf("next open mismatch %v want %v %v", trade, days[first+1], bars[first+1].Open)
	}
	if sessions != 242 || j.AccountSnapshotID != "" {
		return
	}
	t.Logf("orders %s %g", trade.TradeTime.Format(time.DateOnly), trade.Price)
}

// The isolated export supplies original instrument identity in security_full.
// Use SQL windows over the versioned price table as an independent oracle.
func TestReferenceYear(t *testing.T) {
	dsn := os.Getenv("QL_REFERENCE_YEAR")
	if dsn == "" {
		t.Skip("requires isolated versioned bars and security_full")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`create temp view security as select * from public.security_full`); e != nil {
		t.Fatal(e)
	}
	const version = "2026.06.18.135738"
	const code = "300750"
	rows, e := tx.Query(`with raw as(select *,avg(close_price) over w mid,count(*) over w n from market_bar where stock_code=$1 and period='day' and data_version=$2 window w as(order by trade_date rows 19 preceding))
 select trade_date,open_price,high_price,low_price,close_price,volume,amount,mid from raw where trade_date between '2024-01-01' and '2024-12-31' and n=20 and volume>0 order by trade_date`, code, version)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	var bars []marketdata.Bar
	var mean []float64
	for rows.Next() {
		b := marketdata.Bar{StockCode: code}
		var avg float64
		if e := rows.Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount, &avg); e != nil {
			t.Fatal(e)
		}
		bars = append(bars, b)
		mean = append(mean, avg)
	}
	if rows.Err() != nil || len(bars) != 242 {
		t.Fatal(rows.Err(), len(bars))
	}
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	for _, expr := range []string{"SECURITY('300750.SZ',CLOSE)", "CALCSTOCKINDEX('300750.SZ','BOLL',1)"} {
		t.Run(expr, func(t *testing.T) {
			j := phaseJob(expr, version, "0", "2024-12-31")
			j.Range.Start = bars[0].TradeDate
			if _, why, e := PrepareSnapshot(t.Context(), tx, j, "none"); e != nil || why != "" {
				t.Fatal(why, e)
			}
			ctx := replaydata.With(t.Context(), j.Config.ReplayData)
			for i, b := range bars {
				want := b.Close
				if strings.HasPrefix(expr, "CALC") {
					want = mean[i]
				}
				req := executor.Request{Archived: true, Formula: expr, Universe: j.Universe, FormulaProfile: j.FormulaProfile, AsOfDate: b.TradeDate, DataVersion: version, LookbackBars: 20, IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{code: bars[: i+1 : i+1]}}
				result, e := adapter.Execute(ctx, req)
				if e != nil || len(result.Signals) != 1 || math.IsNaN(result.Signals[0].Score) || math.Abs(result.Signals[0].Score-want) > 1e-6 {
					t.Fatalf("decision %d: %v", i, e)
				}
			}
			runDailyOrders(t, expr, bars, adapter, j.Config.ReplayData, 0, len(bars))
		})
	}
}
