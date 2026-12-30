package tests

import (
	"math"
	"testing"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	infraInd "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
)

const eps = 1e-9

func indicatorLib(t *testing.T, name string) domainInd.Indicator {
	t.Helper()
	lib := infraInd.NewLibrary()
	fn, ok := lib.Get(name)
	if !ok {
		t.Fatalf("indicator %s not registered", name)
	}
	return fn
}

func almostEqual(a, b float64) bool {
	if math.IsNaN(a) && math.IsNaN(b) {
		return true
	}
	return math.Abs(a-b) <= eps
}

func TestIndicators_MA(t *testing.T) {
	fn := indicatorLib(t, "MA")
	in := series.FromValues([]float64{1, 2, 3, 4, 5})
	out, err := fn([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3)})
	if err != nil {
		t.Fatalf("MA err: %v", err)
	}
	want := []float64{math.NaN(), math.NaN(), 2, 3, 4}
	for i, v := range out.Values() {
		if !almostEqual(v, want[i]) {
			t.Errorf("MA[%d] = %v, want %v", i, v, want[i])
		}
	}
}

func TestIndicators_WMA(t *testing.T) {
	fn := indicatorLib(t, "WMA")
	in := series.FromValues([]float64{1, 2, 3, 4})
	out, err := fn([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3)})
	if err != nil {
		t.Fatalf("WMA err: %v", err)
	}
	if !almostEqual(out.At(2), 14.0/6.0) {
		t.Errorf("WMA[2] = %v, want %v", out.At(2), 14.0/6.0)
	}
	if !almostEqual(out.At(3), 20.0/6.0) {
		t.Errorf("WMA[3] = %v, want %v", out.At(3), 20.0/6.0)
	}
}

func TestIndicators_EMA(t *testing.T) {
	fn := indicatorLib(t, "EMA")
	in := series.FromValues([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10})
	out, err := fn([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3)})
	if err != nil {
		t.Fatalf("EMA err: %v", err)
	}
	// First two are NaN; index 2 is the seed mean of 1+2+3 = 2.
	if !almostEqual(out.At(2), 2) {
		t.Errorf("EMA seed = %v, want 2", out.At(2))
	}
	// EMA[3] = 0.5*4 + 0.5*2 = 3
	if !almostEqual(out.At(3), 3) {
		t.Errorf("EMA[3] = %v, want 3", out.At(3))
	}
}

func TestIndicators_RSI_AllUp(t *testing.T) {
	fn := indicatorLib(t, "RSI")
	in := series.FromValues([]float64{1, 2, 3, 4, 5, 6, 7, 8})
	out, err := fn([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(5)})
	if err != nil {
		t.Fatalf("RSI err: %v", err)
	}
	// All gains -> RSI = 100 from index 5 onwards.
	if !almostEqual(out.At(5), 100) {
		t.Errorf("RSI all-up = %v, want 100", out.At(5))
	}
}

func TestIndicators_HHV_LLV(t *testing.T) {
	hhv := indicatorLib(t, "HHV")
	llv := indicatorLib(t, "LLV")
	in := series.FromValues([]float64{3, 1, 4, 1, 5, 9, 2, 6})
	high, _ := hhv([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3)})
	low, _ := llv([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3)})
	if !almostEqual(high.At(5), 9) {
		t.Errorf("HHV[5] = %v, want 9", high.At(5))
	}
	if !almostEqual(low.At(5), 1) {
		t.Errorf("LLV[5] = %v, want 1", low.At(5))
	}
}

func TestIndicators_HHVBARS_LLVBARS(t *testing.T) {
	hhvbars := indicatorLib(t, "HHVBARS")
	llvbars := indicatorLib(t, "LLVBARS")
	in := series.FromValues([]float64{1, 3, 2, 5, 4})
	high, err := hhvbars([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3)})
	if err != nil {
		t.Fatalf("HHVBARS err: %v", err)
	}
	low, err := llvbars([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3)})
	if err != nil {
		t.Fatalf("LLVBARS err: %v", err)
	}
	if !almostEqual(high.At(4), 1) {
		t.Errorf("HHVBARS[4] = %v, want 1", high.At(4))
	}
	if !almostEqual(low.At(4), 2) {
		t.Errorf("LLVBARS[4] = %v, want 2", low.At(4))
	}
}

func TestIndicators_REF(t *testing.T) {
	fn := indicatorLib(t, "REF")
	in := series.FromValues([]float64{10, 20, 30, 40, 50})
	out, err := fn([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(2)})
	if err != nil {
		t.Fatalf("REF err: %v", err)
	}
	want := []float64{math.NaN(), math.NaN(), 10, 20, 30}
	for i, v := range out.Values() {
		if !almostEqual(v, want[i]) {
			t.Errorf("REF[%d] = %v, want %v", i, v, want[i])
		}
	}
}

func TestIndicators_CROSS(t *testing.T) {
	fn := indicatorLib(t, "CROSS")
	a := series.FromValues([]float64{1, 2, 3, 4, 5})
	b := series.FromValues([]float64{5, 4, 3, 2, 1})
	out, err := fn([]domainInd.Arg{domainInd.SeriesArg(a), domainInd.SeriesArg(b)})
	if err != nil {
		t.Fatalf("CROSS err: %v", err)
	}
	// First bar is NaN; prev a<=b at i=2 (3<=3), then a>b at i=3 -> 1.
	if !almostEqual(out.At(3), 1) {
		t.Errorf("CROSS[3] = %v, want 1", out.At(3))
	}
	if !almostEqual(out.At(4), 0) {
		t.Errorf("CROSS[4] = %v, want 0", out.At(4))
	}
}

func TestIndicators_CROSSDOWN_EVERY_EXIST(t *testing.T) {
	crossdown := indicatorLib(t, "CROSSDOWN")
	a := series.FromValues([]float64{5, 4, 3, 2, 1})
	b := series.FromValues([]float64{1, 2, 3, 4, 5})
	down, err := crossdown([]domainInd.Arg{domainInd.SeriesArg(a), domainInd.SeriesArg(b)})
	if err != nil {
		t.Fatalf("CROSSDOWN err: %v", err)
	}
	if !almostEqual(down.At(3), 1) {
		t.Errorf("CROSSDOWN[3] = %v, want 1", down.At(3))
	}

	cond := series.FromValues([]float64{1, 1, 0, 1, 1})
	every := indicatorLib(t, "EVERY")
	everyOut, err := every([]domainInd.Arg{domainInd.SeriesArg(cond), domainInd.NumberArg(2)})
	if err != nil {
		t.Fatalf("EVERY err: %v", err)
	}
	if !almostEqual(everyOut.At(1), 1) || !almostEqual(everyOut.At(2), 0) || !almostEqual(everyOut.At(4), 1) {
		t.Errorf("EVERY output mismatch: %v", everyOut.Values())
	}

	exist := indicatorLib(t, "EXIST")
	existIn := series.FromValues([]float64{0, 0, 1, 0, 0})
	existOut, err := exist([]domainInd.Arg{domainInd.SeriesArg(existIn), domainInd.NumberArg(3)})
	if err != nil {
		t.Fatalf("EXIST err: %v", err)
	}
	if !almostEqual(existOut.At(2), 1) || !almostEqual(existOut.At(4), 1) {
		t.Errorf("EXIST output mismatch: %v", existOut.Values())
	}
}

func TestIndicators_ROC_CCI_WR_OBV(t *testing.T) {
	roc := indicatorLib(t, "ROC")
	price := series.FromValues([]float64{10, 12, 15})
	rocOut, err := roc([]domainInd.Arg{domainInd.SeriesArg(price), domainInd.NumberArg(2)})
	if err != nil {
		t.Fatalf("ROC err: %v", err)
	}
	if !almostEqual(rocOut.At(2), 50) {
		t.Errorf("ROC[2] = %v, want 50", rocOut.At(2))
	}

	cci := indicatorLib(t, "CCI")
	cciOut, err := cci([]domainInd.Arg{
		domainInd.SeriesArg(series.FromValues([]float64{1, 2, 3})),
		domainInd.SeriesArg(series.FromValues([]float64{1, 2, 3})),
		domainInd.SeriesArg(series.FromValues([]float64{1, 2, 3})),
		domainInd.NumberArg(3),
	})
	if err != nil {
		t.Fatalf("CCI err: %v", err)
	}
	if !almostEqual(cciOut.At(2), 100) {
		t.Errorf("CCI[2] = %v, want 100", cciOut.At(2))
	}

	wr := indicatorLib(t, "WR")
	wrOut, err := wr([]domainInd.Arg{
		domainInd.SeriesArg(series.FromValues([]float64{10, 12, 14})),
		domainInd.SeriesArg(series.FromValues([]float64{5, 6, 7})),
		domainInd.SeriesArg(series.FromValues([]float64{7, 8, 10})),
		domainInd.NumberArg(3),
	})
	if err != nil {
		t.Fatalf("WR err: %v", err)
	}
	if !almostEqual(wrOut.At(2), 4.0/9.0*100) {
		t.Errorf("WR[2] = %v, want %v", wrOut.At(2), 4.0/9.0*100)
	}

	obv := indicatorLib(t, "OBV")
	obvOut, err := obv([]domainInd.Arg{
		domainInd.SeriesArg(series.FromValues([]float64{10, 11, 10, 10, 12})),
		domainInd.SeriesArg(series.FromValues([]float64{100, 200, 300, 400, 500})),
	})
	if err != nil {
		t.Fatalf("OBV err: %v", err)
	}
	wantOBV := []float64{0, 200, -100, -100, 400}
	for i, want := range wantOBV {
		if !almostEqual(obvOut.At(i), want) {
			t.Errorf("OBV[%d] = %v, want %v", i, obvOut.At(i), want)
		}
	}
}

func TestIndicators_BollMid(t *testing.T) {
	fn := indicatorLib(t, "BOLL_MID")
	in := series.FromValues([]float64{1, 2, 3, 4, 5})
	out, err := fn([]domainInd.Arg{domainInd.SeriesArg(in), domainInd.NumberArg(3), domainInd.NumberArg(2)})
	if err != nil {
		t.Fatalf("BOLL_MID err: %v", err)
	}
	if !almostEqual(out.At(4), 4) {
		t.Errorf("BOLL_MID[4] = %v, want 4", out.At(4))
	}
}

func TestIndicators_ArgCountError(t *testing.T) {
	fn := indicatorLib(t, "MA")
	_, err := fn([]domainInd.Arg{domainInd.SeriesArg(series.FromValues([]float64{1, 2}))})
	if err == nil {
		t.Fatal("expected error for missing period arg")
	}
}

func TestIndicators_PeriodMustBePositive(t *testing.T) {
	fn := indicatorLib(t, "MA")
	_, err := fn([]domainInd.Arg{domainInd.SeriesArg(series.FromValues([]float64{1, 2})), domainInd.NumberArg(-1)})
	if err == nil {
		t.Fatal("expected error for negative period")
	}
}

func TestCCIFlatTypicalPrice(t *testing.T) {
	cci := indicatorLib(t, "CCI")
	for _, base := range []float64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9} {
		h, l, c := base+0.4, base+0.1, base+0.2
		out, e := cci([]domainInd.Arg{
			domainInd.SeriesArg(series.FromValues([]float64{h, h, h})),
			domainInd.SeriesArg(series.FromValues([]float64{l, l, base})),
			domainInd.SeriesArg(series.FromValues([]float64{c, c, base + 0.3})),
			domainInd.NumberArg(3),
		})
		if e != nil || !math.IsNaN(out.At(2)) {
			t.Fatalf("flat typical price %v: %v %v", c, out.Values(), e)
		}
	}
}

func TestSumBarsDecimalBoundary(t *testing.T) {
	for _, name := range []string{"SUMBARS", "SUMBARSX"} {
		for _, tc := range []struct{ a, b, threshold, want float64 }{
			{.7, .1, .8, 2}, {.1, .2, math.Nextafter(.3, 1), 3}, {.1, .2, .3, 2},
		} {
			v := domainInd.SeriesArg(series.FromValues([]float64{1, tc.a, tc.b}))
			out, err := indicatorLib(t, name)([]domainInd.Arg{v, domainInd.NumberArg(tc.threshold)})
			if err != nil || out.At(2) != tc.want {
				t.Errorf("%s %+v got %v %v", name, tc, out.Values(), err)
			}
		}
	}
}
