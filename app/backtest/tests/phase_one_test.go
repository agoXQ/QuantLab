package tests

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/formula/research"
	_ "github.com/lib/pq"
)

func TestPhaseOneJobs(t *testing.T) {
	raw, err := os.ReadFile("../testdata/phase_one.txt")
	if err != nil {
		t.Fatal(err)
	}
	days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 6)
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name, expr, _ := strings.Cut(line, " ")
		t.Run(name, func(t *testing.T) {
			fx := newFixture(t)
			fx.provider.SetCalendar(days)
			bars := linearBars(days, 1, 1)
			for i := range bars {
				v := float64(i + 1)
				bars[i].Open = v - 1
				bars[i].Low = v - 1
				bars[i].High = v + 1
				bars[i].Close = v
				bars[i].Volume = 1000000
				bars[i].Amount = v * 100
			}
			bars[0].Open = 1
			bars[0].Low = 1
			fx.provider.SetBars("000001", bars)
			fx.formula.SetBars("000001", formulaBars(bars))
			// Force the first buy signal to the fifth close and match on the next open.
			expr = "(" + expr + ") AND DATE()=1240105"
			if name == "TESTSKIP" {
				expr = "TESTSKIP(C<O);C>O AND DATE()=1240105"
			}
			r := research.AnalyzeThrough(t.Context(), "tdx_daily_v1", []research.Rule{{Path: "selection", Text: expr}}, days[5])
			if !r.Ready {
				t.Fatal(r.Issues)
			}
			created, e := fx.svc.Create(t.Context(), app.CreateBacktestRequest{UserID: 1, Formula: expr, FormulaProfile: "tdx_daily_v1", Universe: []string{"000001"}, InitialCapital: 100000, Range: vo.DateRange{Start: days[0], End: days[5]}, Config: job.Config{RebalanceFrequency: vo.RebalanceDaily, MaxPositionCount: 1, LookbackBars: r.Bars}})
			if e != nil {
				t.Fatal(e)
			}
			result, e := fx.svc.Run(t.Context(), created.Job.ID)
			if e != nil {
				t.Fatal(e)
			}
			if len(result.Snapshots) != 6 || len(result.Trades) != 1 || len(result.Snapshots[4].Positions) != 0 || len(result.Snapshots[5].Positions) != 1 {
				t.Fatalf("%s: snapshots=%d trades=%v", expr, len(result.Snapshots), result.Trades)
			}
		})
	}
}

func TestRealPhaseOne(t *testing.T) {
	dsn := os.Getenv("QL38_WIDE")
	if dsn == "" {
		t.Skip("isolated daily copy required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	rows, e := db.Query(`select trade_date,open_price,high_price,low_price,close_price,volume,amount from market_bar where stock_code='000002' and trade_date between '2024-01-01' and '2024-12-31' order by trade_date`)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	var days []time.Time
	var bars []marketdata.Bar
	for rows.Next() {
		var b marketdata.Bar
		if e := rows.Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
			t.Fatal(e)
		}
		days = append(days, b.TradeDate)
		bars = append(bars, b)
	}
	if rows.Err() != nil || len(days) != 242 {
		t.Fatal(rows.Err(), len(days))
	}
	raw, e := os.ReadFile("../testdata/phase_one.txt")
	if e != nil {
		t.Fatal(e)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name, expr, _ := strings.Cut(line, " ")
		t.Run(name, func(t *testing.T) {
			if name == "ACOS" || name == "ASIN" {
				expr = strings.Replace(expr, "C/5", "C/H", 1)
			}
			r := research.AnalyzeThrough(t.Context(), "tdx_daily_v1", []research.Rule{{Path: "selection", Text: expr}}, days[len(days)-1])
			if !r.Ready {
				t.Fatal(r.Issues)
			}
			run := func() string {
				fx := newFixture(t)
				fx.provider.SetCalendar(days)
				fx.provider.SetBars("000002", bars)
				fx.formula.SetBars("000002", formulaBars(bars))
				created, e := fx.svc.Create(t.Context(), app.CreateBacktestRequest{UserID: 1, Formula: expr, FormulaProfile: "tdx_daily_v1", Universe: []string{"000002"}, InitialCapital: 100000, Range: vo.DateRange{Start: days[0], End: days[len(days)-1]}, Config: job.Config{RebalanceFrequency: vo.RebalanceDaily, MaxPositionCount: 1, LookbackBars: r.Bars}})
				if e != nil {
					t.Fatal(e)
				}
				result, e := fx.svc.Run(t.Context(), created.Job.ID)
				if e != nil {
					t.Fatal(e)
				}
				if len(result.Snapshots) != len(days) {
					t.Fatal(len(result.Snapshots))
				}
				fills := "none"
				for _, tr := range result.Trades {
					if tr.StockCode != "000002" || !tr.TradeTime.After(days[0]) || tr.Price <= 0 || tr.Quantity <= 0 {
						t.Fatal(tr)
					}
					fills = fmt.Sprintf("%s/%v/%v", tr.TradeTime.Format(time.DateOnly), tr.Price, tr.Quantity)
				}
				if len(result.Trades) > 1 {
					t.Fatal(len(result.Trades))
				}
				return fills
			}
			a, b := run(), run()
			if a != b {
				t.Fatal(a, b)
			}
			t.Logf("real=%s expr=%s", a, expr)
		})
	}
}
