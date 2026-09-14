package evaluator

import (
	"context"
	"fmt"
	"math"
	"testing"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func TestStockContextLazyProjections(t *testing.T) {
	tests := []struct {
		aliases []string
		want    float64
	}{
		{[]string{"OPEN", "O", "open", "o"}, 10},
		{[]string{"HIGH", "H", "high", "h"}, 12},
		{[]string{"LOW", "L", "low", "l"}, 9},
		{[]string{"CLOSE", "C", "close", "c"}, 11},
		{[]string{"VOL", "VOLUME", "V", "vol", "volume", "v"}, 100},
		{[]string{"AMOUNT", "amount"}, 1100},
	}
	for field, tt := range tests {
		t.Run(tt.aliases[0], func(t *testing.T) {
			bars := []series.Bar{
				{Timestamp: testAsOf.AddDate(0, 0, -1), Open: math.NaN(), High: math.NaN(), Low: math.NaN(), Close: math.NaN(), Volume: math.NaN(), Amount: math.NaN()},
				{Timestamp: testAsOf, Open: 10, High: 12, Low: 9, Close: 11, Volume: 100, Amount: 1100},
			}
			c := newStockContext("stock", bars, nil, nil)
			assertProjectionState(t, c, -1)
			for _, alias := range tt.aliases {
				got, ok := c.resolveBuiltinSeries(alias)
				if !ok || got.Len() != 2 || !math.IsNaN(got.At(0)) || got.Last() != tt.want {
					t.Fatalf("%s: unexpected projection: %v, known=%v", alias, got.Values(), ok)
				}
				if !got.TimeAt(0).Equal(bars[0].Timestamp) || !got.TimeAt(1).Equal(testAsOf) {
					t.Fatalf("%s: timestamps changed", alias)
				}
				assertProjectionState(t, c, field)
			}
			allocs := testing.AllocsPerRun(100, func() {
				c.resolveBuiltinSeries(tt.aliases[0])
			})
			if allocs != 0 {
				t.Fatalf("cached projection allocates: %g allocations", allocs)
			}
			// Changing the source after projection must not change cached aliases.
			bars[1] = series.Bar{}
			for _, alias := range tt.aliases {
				got, _ := c.resolveBuiltinSeries(alias)
				if got.Last() != tt.want || !got.TimeAt(1).Equal(testAsOf) {
					t.Fatalf("%s did not reuse the cached projection", alias)
				}
			}
		})
	}
}

func TestStockContextLazyEmptyProjection(t *testing.T) {
	for _, bars := range [][]series.Bar{nil, {}} {
		c := newStockContext("stock", bars, nil, nil)
		for _, alias := range []string{"C", "CLOSE", "close"} {
			got, ok := c.resolveBuiltinSeries(alias)
			if !ok || !got.Empty() || !math.IsNaN(got.Last()) {
				t.Fatalf("%s: expected known empty series", alias)
			}
			assertProjectionState(t, c, 3)
		}
		// Verify the initialized flag prevents even an empty projection rerun.
		c.bars = []series.Bar{{Timestamp: testAsOf, Close: 42}}
		got, _ := c.resolveBuiltinSeries("CLOSE")
		if !got.Empty() {
			t.Fatal("empty projection was recomputed")
		}
	}
}

func TestStockContextFinancialLookupDoesNotProjectBars(t *testing.T) {
	c := newStockContext("stock", []series.Bar{{Close: 11}}, map[string]float64{"PE": 12}, nil)
	for _, name := range []string{"PE", "pe"} {
		if got, ok := c.resolveFinancial(name); !ok || got != 12 {
			t.Fatalf("%s: got %v, known=%v", name, got, ok)
		}
	}
	if _, ok := c.resolveFinancial("MISSING"); ok {
		t.Fatal("missing financial was recognized")
	}
	if _, ok := c.resolveBuiltinSeries("MISSING"); ok {
		t.Fatal("unknown series was recognized")
	}
	assertProjectionState(t, c, -1)
	if _, ok := newStockContext("stock", nil, nil, nil).resolveFinancial("PE"); ok {
		t.Fatal("nil financials unexpectedly resolved PE")
	}
}

func TestStockContextLazyTimeframeAndSharedCache(t *testing.T) {
	library := &countingLibrary{}
	e := &evaluator{indicators: library}
	port := &projectionTimeframePort{}
	req := domainEval.Request{AsOfDate: testAsOf, LookbackBars: 3, RuntimeCache: map[string]any{}}
	runtime := newRuntimeContext(context.Background(), port, req)
	tests := []struct {
		call *domainAST.FunctionCall
		want float64
	}{
		{maCloseCall(), 11},
		{&domainAST.FunctionCall{Name: "TF", Args: []domainAST.Node{&domainAST.StringLiteral{Value: "5m"}, maCloseCall()}}, 31},
		{&domainAST.FunctionCall{Name: "TF", Args: []domainAST.Node{&domainAST.StringLiteral{Value: "60m"}, maCloseCall()}}, 61},
	}
	for pass := 0; pass < 2; pass++ {
		c := newStockContext("stock", []series.Bar{{Timestamp: testAsOf, Close: 11}}, nil, runtime)
		for _, tt := range tests {
			got, err := e.evalNode(c, tt.call)
			if err != nil || got.asNumber() != tt.want {
				t.Fatalf("pass %d, %s: got %v, err=%v", pass, tt.call.String(), got, err)
			}
		}
		if pass == 0 {
			assertProjectionState(t, c, 3)
		} else {
			assertProjectionState(t, c, -1)
		}
	}
	if got := library.calls("MA"); got != 3 {
		t.Fatalf("expected one MA per scope, got %d", got)
	}
	if port.calls != 2 {
		t.Fatalf("expected one load per intraday scope, got %d", port.calls)
	}
}

type projectionTimeframePort struct {
	calls int
}

func (p *projectionTimeframePort) LoadBars(_ context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	p.calls++
	close := map[string]float64{"5m": 31, "60m": 61}[req.Timeframe]
	return map[string][]series.Bar{req.StockCodes[0]: {{Timestamp: req.AsOfDate, Close: close}}}, nil
}

func (*projectionTimeframePort) LoadFinancialsLatest(context.Context, domainEval.FinancialsRequest) (map[string]map[string]float64, error) {
	return nil, nil
}

func assertProjectionState(t *testing.T, c *stockContext, initializedField int) {
	t.Helper()
	for i, p := range []*barProjection{&c.open, &c.high, &c.low, &c.close, &c.vol, &c.amount} {
		if p.initialized != (i == initializedField) {
			t.Fatalf("field %d: initialized=%v, expected only field %d", i, p.initialized, initializedField)
		}
	}
}

// Reproduce the legacy constructor's six eager FromBars calls while keeping
// context bookkeeping identical, so the benchmark isolates projection cost.
func newEagerStockContextForBenchmark(code string, bars []series.Bar, fins map[string]float64, runtime *runtimeContext) *stockContext {
	c := newStockContext(code, bars, fins, runtime)
	c.open = barProjection{value: series.FromBars(bars, func(b series.Bar) float64 { return b.Open }), initialized: true}
	c.high = barProjection{value: series.FromBars(bars, func(b series.Bar) float64 { return b.High }), initialized: true}
	c.low = barProjection{value: series.FromBars(bars, func(b series.Bar) float64 { return b.Low }), initialized: true}
	c.close = barProjection{value: series.FromBars(bars, func(b series.Bar) float64 { return b.Close }), initialized: true}
	c.vol = barProjection{value: series.FromBars(bars, func(b series.Bar) float64 { return b.Volume }), initialized: true}
	c.amount = barProjection{value: series.FromBars(bars, func(b series.Bar) float64 { return b.Amount }), initialized: true}
	return c
}

var projectionBenchmarkSink float64

func BenchmarkStockContextProjections(b *testing.B) {
	const stockCount, barCount = 5000, 250
	codes := make([]string, stockCount)
	bars := make([][]series.Bar, stockCount)
	for i := range bars {
		codes[i] = fmt.Sprintf("stock-%d", i)
		bars[i] = make([]series.Bar, barCount)
		for j := range bars[i] {
			bars[i][j] = series.Bar{Timestamp: testAsOf.AddDate(0, 0, j-barCount+1), Open: 10, High: 12, Low: 9, Close: 11, Volume: 100, Amount: 1100}
		}
	}
	fins := map[string]float64{"PE": 12}
	for _, workload := range []struct {
		name   string
		fields []string
	}{
		{"close_only", []string{"CLOSE"}},
		{"all_fields", []string{"OPEN", "HIGH", "LOW", "CLOSE", "VOL", "AMOUNT"}},
		{"financial_only", nil},
	} {
		b.Run(workload.name, func(b *testing.B) {
			for _, impl := range []struct {
				name string
				new  func(string, []series.Bar, map[string]float64, *runtimeContext) *stockContext
			}{
				{"legacy_eager", newEagerStockContextForBenchmark},
				{"lazy", newStockContext},
			} {
				b.Run(impl.name, func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()
					var sum float64
					for n := 0; n < b.N; n++ {
						for i, stockBars := range bars {
							c := impl.new(codes[i], stockBars, fins, nil)
							if len(workload.fields) == 0 {
								v, _ := c.resolveFinancial("PE")
								sum += v
							}
							for _, field := range workload.fields {
								s, _ := c.resolveBuiltinSeries(field)
								sum += s.Last()
							}
						}
					}
					projectionBenchmarkSink = sum
				})
			}
		})
	}
}
