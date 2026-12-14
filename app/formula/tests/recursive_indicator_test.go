package tests

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	de "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	di "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	dp "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

// Repository ports may overfetch for calendar padding; computation must still
// use the caller's same bounded window as the replay port.
type overfetchPort struct {
	*dp.InMemory
	bars []series.Bar
}

func (p overfetchPort) LoadBars(context.Context, de.BarsRequest) (map[string][]series.Bar, error) {
	return map[string][]series.Bar{"S": p.bars}, nil
}

func TestRecursiveIndicatorsPreserveRequestedHistory(t *testing.T) {
	ctx := context.Background()
	compiler := f.WithOHLCVCapabilities(newService())
	engine := ev.New(ind.NewLibrary(), vars.NewRegistry())
	service := f.NewEvaluatorService(compiler, engine)
	closes := make([]float64, 100)
	for i := range closes {
		closes[i] = 10 + float64((i*7)%13)
	}
	closes[0] = 1000
	closes[39] = 500
	bars := mkBars(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), closes)
	port := dp.NewInMemory()
	port.SetBars("S", bars)
	for _, expression := range []string{"EMA(C,20)", "SMA(C,20)", "SMA(C,20,2)", "MACD(C,12,26,9)", "RSI(C,14)", "MACD_DEA(C,12,26,9)", "MACD_HIST(C,12,26,9)", "ATR(H,L,C,14)", "MA(EMA(C,20),5)", "x := EMA(C,20); MA(x,5)"} {
		t.Run(expression, func(t *testing.T) {
			plan, err := compiler.Compile(ctx, expression)
			if err != nil || !plan.Valid {
				t.Fatalf("compile: %+v %v", plan, err)
			}
			for _, window := range []int{60, 99} {
				req := f.EvaluateRequest{Formula: expression, Universe: []string{"S"}, AsOfDate: bars[99].Timestamp, LookbackBars: window, DataPort: port}
				want, err := engine.Evaluate(ev.WithDataPort(ctx, port), plan.Plan, de.Request{Universe: req.Universe, AsOfDate: req.AsOfDate, LookbackBars: window})
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(expression, "EMA(") && window == 60 && (!math.IsNaN(want.Values.Values[0]) || len(want.HistoryInsufficient) != 1) {
					t.Fatalf("truncated EMA must report missing history: %+v", want)
				}
				if window == 99 && math.IsNaN(want.Values.Values[0]) {
					t.Fatal("complete window produced unknown")
				}
				got, err := service.Evaluate(ctx, req)
				if err != nil {
					t.Fatal(err)
				}
				assertRecursiveNumber(t, got.Result.Values.Values[0], want.Values.Values[0])
				req.DataPort = overfetchPort{port, bars}
				got, err = service.Evaluate(ctx, req)
				if err != nil {
					t.Fatal(err)
				}
				assertRecursiveNumber(t, got.Result.Values.Values[0], want.Values.Values[0])
			}
		})
	}
}

func assertRecursiveNumber(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) != math.IsNaN(want) || math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %.12g want %.12g", got, want)
	}
}

func TestRecursiveIndicatorWarmupAndGapRecovery(t *testing.T) {
	tests := []struct {
		name  string
		input []float64
		args  []float64
		want  []float64
	}{
		{"EMA", []float64{math.NaN(), 1, 2, 3, 4, math.NaN(), 6, 7, 8, 9}, []float64{3}, []float64{math.NaN(), math.NaN(), math.NaN(), 2, 3, math.NaN(), math.NaN(), math.NaN(), 7, 8}},
		{"SMA", []float64{1, 2, 3, 4, math.NaN(), 6, 7}, []float64{3, 1}, []float64{1, 4.0 / 3, 17.0 / 9, 70.0 / 27, math.NaN(), 6, 19.0 / 3}},
		{"RSI", []float64{math.NaN(), 1, 2, 1, 2, math.NaN(), 3, 2, 1, 2}, []float64{2}, []float64{math.NaN(), math.NaN(), math.NaN(), 50, 75, math.NaN(), math.NaN(), math.NaN(), 0, 50}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []di.Arg{di.SeriesArg(series.FromValues(tt.input))}
			for _, n := range tt.args {
				args = append(args, di.NumberArg(n))
			}
			out, err := indicatorLib(t, tt.name)(args)
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range tt.want {
				if math.IsNaN(want) {
					if !math.IsNaN(out.At(i)) {
						t.Fatalf("index %d expected warmup/missing", i)
					}
				} else {
					assertRecursiveNumber(t, out.At(i), want)
				}
			}
		})
	}
	if _, err := indicatorLib(t, "SMA")([]di.Arg{di.SeriesArg(series.FromValues([]float64{1, 2, 3})), di.NumberArg(2), di.NumberArg(3)}); err == nil {
		t.Fatal("SMA accepted weight greater than period")
	}
}

func TestMACDSignalLineStartsAfterDIFWarmup(t *testing.T) {
	args := []di.Arg{di.SeriesArg(series.FromValues([]float64{1, 2, 3, 4, 5, 6, 7, 8})), di.NumberArg(2), di.NumberArg(3), di.NumberArg(2)}
	for _, name := range []string{"MACD", "MACD_DIF", "MACD_DEA", "MACD_HIST"} {
		out, err := indicatorLib(t, name)(args)
		if err != nil {
			t.Fatal(err)
		}
		want := 0.5
		if name == "MACD_HIST" {
			want = 0
		}
		assertRecursiveNumber(t, out.Last(), want)
	}
}
