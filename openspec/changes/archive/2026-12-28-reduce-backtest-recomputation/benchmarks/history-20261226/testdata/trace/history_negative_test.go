//go:build integration && replaybench && (darwin || linux)

package backtest

import (
	"math"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
)

func TestHistoryNegativeControl(t *testing.T) {
	run := func(name string) HistoryTrace {
		id := int64(10)
		if name == "different-id" {
			id = 25
		}
		j := &job.BacktestJob{ID: id}
		day := time.Date(2023, 4, 6, 0, 0, 0, 0, time.UTC)
		r := beginHistory(j)
		defer drainHistory(id)
		sig := []ex.Signal{{StockCode: "A", Action: ex.SignalBuy, Score: 2.0}, {StockCode: "B", Action: ex.SignalSell, Score: 3.0}}
		if name == "reorder" {
			sig[0], sig[1] = sig[1], sig[0]
		}
		if name == "score" {
			sig[0].Score = math.Nextafter(sig[0].Score, 10)
		}
		observedHistorySignals(id, day, "VALUE", sig)
		close := portfolio.Snapshot{JobID: id, TradeDate: day, TotalAsset: 100}
		if name == "close" {
			close.TotalAsset = math.Nextafter(close.TotalAsset, 200)
		}
		r.day(explain.DailyLog{JobID: id, TradeDate: day}, close, sig, nil, nil)
		orders := []*order.Order{{JobID: id, ID: id + 1, StockCode: "A"}, {JobID: id, ID: id + 2, StockCode: "B"}}
		trades := []*trade.Trade{{JobID: id, OrderID: id + 1, ID: id + 100, Price: 12}}
		if name == "parent" {
			trades[0].OrderID = id + 2
		}
		if name == "orphan" {
			trades[0].OrderID = id + 3
		}
		rep := &report.PerformanceReport{JobID: id, GeneratedAt: time.Now(), EquityCurve: []report.EquityPoint{{TradeDate: day, TotalAsset: 123}}}
		if name == "equity" {
			rep.EquityCurve[0].TotalAsset = math.Nextafter(rep.EquityCurve[0].TotalAsset, 500)
		}
		r.finish(id, orders, trades, 1, rep)
		v, err := TakeHistoryTrace(id)
		if name == "orphan" {
			if err == nil {
				t.Fatal("orphan accepted")
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if orders[0].ID != id+1 || rep.JobID != id || trades[0].ID != id+100 || rep.GeneratedAt.IsZero() {
			t.Fatal("changed observed objects")
		}
		v.ObservedNS = 0
		return v
	}
	ref := run("ref")
	for _, name := range []string{"reorder", "score", "close", "parent", "equity", "orphan", "different-id"} {
		got := run(name)
		if name == "different-id" && ref != got {
			t.Error("generated identifiers or timestamps leaked")
		}
		if (name == "reorder" || name == "score") && got.Signal == ref.Signal {
			t.Error("signal failure", name)
		}
		if (name == "close" || name == "equity" || name == "parent") && got.Trace == ref.Trace {
			t.Error("trace failure", name)
		}
	}
}
