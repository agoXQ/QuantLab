package backtest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"sort"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	domexplain "github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	domorder "github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
)

// Reference implementation also provides the pre-optimization benchmark.
func fullSortBuySignals(signals []domexec.Signal, limit int) []domexec.Signal {
	buys := make([]domexec.Signal, 0, len(signals))
	for _, sig := range signals {
		if sig.Action == domexec.SignalBuy {
			buys = append(buys, sig)
		}
	}
	sort.SliceStable(buys, func(i, j int) bool {
		if buys[i].Score == buys[j].Score {
			return buys[i].StockCode < buys[j].StockCode
		}
		return buys[i].Score > buys[j].Score
	})
	if limit > 0 && len(buys) > limit {
		return buys[:limit]
	}
	return buys
}

func TestRankedBuySignalsMatchesFullSort(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for _, n := range []int{0, 1, 10, 100, 5000} {
		signals := make([]domexec.Signal, n)
		for i := range signals {
			signals[i] = domexec.Signal{
				StockCode: fmt.Sprintf("%06d", rng.Intn(50)),
				Action:    []domexec.SignalAction{domexec.SignalBuy, domexec.SignalSell, domexec.SignalHold}[rng.Intn(3)],
				Score:     float64(rng.Intn(20) - 10),
			}
		}
		for _, special := range []float64{0, math.Inf(1), math.Inf(-1), math.NaN()} {
			if n > 0 {
				signals[n/2] = domexec.Signal{StockCode: "special", Action: domexec.SignalBuy, Score: special}
			}
			for _, limit := range []int{-1, 0, 1, 5, 20, 100, n + 1} {
				original := append([]domexec.Signal{}, signals...)
				got, want := rankedBuySignals(signals, limit), fullSortBuySignals(signals, limit)
				assertSignalsEqual(t, got, want)
				assertSignalsEqual(t, signals, original)
			}
		}
	}
}

func assertSignalsEqual(t *testing.T, got, want []domexec.Signal) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("signal lengths differ: got %d want %d", len(got), len(want))
	}
	for i := range got {
		if got[i].StockCode != want[i].StockCode || got[i].Action != want[i].Action || math.Float64bits(got[i].Score) != math.Float64bits(want[i].Score) {
			t.Fatalf("signal %d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestReplayPricesDoNotLeakAcrossDaysOrWindows(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	bars := map[string][]dommarket.Bar{
		"held":  {{TradeDate: day, Close: 10}},
		"other": {{TradeDate: day.AddDate(0, 0, 1), Close: 20}},
	}
	closes := make(map[string]float64)
	index := indexBars(bars)
	closesAt(index, bars, day, closes)
	if closes["held"] != 10 || !math.IsNaN(closes["other"]) {
		t.Fatalf("unexpected first day prices: %v", closes)
	}
	closesAt(index, bars, day.AddDate(0, 0, 1), closes)
	if !math.IsNaN(closes["held"]) || closes["other"] != 20 {
		t.Fatalf("stale price survived next day: %v", closes)
	}
	delete(bars, "held")
	closesAt(indexBars(bars), bars, day.AddDate(0, 0, 1), closes)
	if _, ok := closes["held"]; ok {
		t.Fatal("stock from previous window survived in close map")
	}
}

func TestReplayCalendarNormalizesWithoutBars(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	calendar := []time.Time{day.AddDate(0, 0, 1).Add(15 * time.Hour), day.Add(15 * time.Hour), day, day.AddDate(0, 0, -1)}
	got := completeCalendarFromBars(calendar, nil, valueobject.DateRange{Start: day, End: day.AddDate(0, 0, 1)})
	want := []time.Time{day, day.AddDate(0, 0, 1)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected normalized calendar: %v, want %v", got, want)
	}
}

func TestReplayHistoryRetainsPerStockBarsWithoutRetainingWindow(t *testing.T) {
	bars := map[string][]dommarket.Bar{"active": make([]dommarket.Bar, 100), "suspended": {{Close: 42}}, "missing": nil}
	for i := range bars["active"] {
		bars["active"][i].Close = float64(i)
	}
	history := retainReplayHistory(bars, 10)
	if len(history["active"]) != 11 || history["active"][0].Close != 89 || len(history["suspended"]) != 1 || len(history["missing"]) != 0 {
		t.Fatalf("unexpected retained history: %+v", history)
	}
	bars["active"][89].Close = -1
	bars["suspended"][0].Close = -1
	if history["active"][0].Close != 89 || history["suspended"][0].Close != 42 {
		t.Fatal("retained history still aliases the source window")
	}
}

func TestMatchingSnapshotIncludesOnlyRequestedOrders(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	bars := map[string][]dommarket.Bar{
		"held":   {{TradeDate: day, Open: 10, Close: 11, Volume: 100}},
		"unused": {{TradeDate: day, Open: 20, Close: 21, Volume: 200}},
		"halted": {{TradeDate: day, Open: 10}},
	}
	orders := []*domorder.Order{nil, {StockCode: "held"}, {StockCode: "held"}, {StockCode: "missing"}, {StockCode: "halted"}}
	snapshot := buildBarSnapshot(indexBars(bars), bars, day, orders)
	if len(snapshot) != 2 || snapshot["held"].Open != 10 || snapshot["held"].Volume != 100 || snapshot["halted"].Volume != 0 {
		t.Fatalf("unexpected matching snapshot: %+v", snapshot)
	}
}

func TestFlushExplainLogsReleasesPayloadsAfterSuccessfulWrite(t *testing.T) {
	repo := memory.NewExplainRepository()
	svc := &service{deps: Dependencies{Explains: repo}}
	logs := []domexplain.DailyLog{{JobID: 7, BuySignals: []domexplain.Signal{{StockCode: "stock"}}}}
	if err := svc.flushExplainLogs(context.Background(), logs); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(logs[0], domexplain.DailyLog{}) {
		t.Fatal("flushed log still retains payloads")
	}
	saved, err := repo.ListByJob(context.Background(), 7, 10)
	if err != nil || len(saved) != 1 || len(saved[0].BuySignals) != 1 || saved[0].BuySignals[0].StockCode != "stock" {
		t.Fatalf("persisted payload was damaged: %+v, %v", saved, err)
	}

	sentinel := errors.New("write failed")
	svc.deps.Explains = failingExplainRepository{Repository: repo, err: sentinel}
	logs = []domexplain.DailyLog{{JobID: 7, BuySignals: []domexplain.Signal{{StockCode: "stock"}}}}
	if err := svc.flushExplainLogs(context.Background(), logs); !errors.Is(err, sentinel) {
		t.Fatalf("expected write failure, got %v", err)
	}
	if len(logs[0].BuySignals) != 1 {
		t.Fatal("failed write discarded payload")
	}
}

type failingExplainRepository struct {
	domexplain.Repository
	err error
}

func (r failingExplainRepository) BulkInsert(context.Context, []domexplain.DailyLog) error {
	return r.err
}

var benchmarkRankedSignals []domexec.Signal

func BenchmarkRankedBuySignals(b *testing.B) {
	signals := make([]domexec.Signal, 5000)
	rng := rand.New(rand.NewSource(42))
	for i := range signals {
		signals[i] = domexec.Signal{StockCode: fmt.Sprintf("%06d", i), Action: domexec.SignalBuy, Score: rng.Float64()}
	}
	for _, impl := range []struct {
		name string
		rank func([]domexec.Signal, int) []domexec.Signal
	}{{"FullSort", fullSortBuySignals}, {"TopK", rankedBuySignals}} {
		b.Run(impl.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkRankedSignals = impl.rank(signals, 10)
			}
		})
	}
}

var benchmarkCloses map[string]float64

func BenchmarkReplayClosePrices(b *testing.B) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	bars := make(map[string][]dommarket.Bar, 5000)
	for i := 0; i < 5000; i++ {
		bars[fmt.Sprintf("%06d", i)] = []dommarket.Bar{{TradeDate: day, Close: float64(i + 1)}}
	}
	index := indexBars(bars)
	for _, reuse := range []bool{false, true} {
		b.Run(fmt.Sprintf("Reuse=%t", reuse), func(b *testing.B) {
			out := make(map[string]float64, len(bars))
			b.ReportAllocs()
			for b.Loop() {
				if !reuse {
					out = make(map[string]float64, len(bars))
				}
				closesAt(index, bars, day, out)
				benchmarkCloses = out
			}
		})
	}
}
