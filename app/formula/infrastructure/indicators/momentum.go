package indicators

import (
	"fmt"
	"math"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// ema implements EMA(series, period): exponential moving average with
// alpha = 2 / (period + 1). The first valid value is the simple mean of
// the first `period` samples; earlier samples are NaN.
func ema(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("EMA", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("EMA", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("EMA", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return emaSeries(s, n), nil
}

// sma implements SMA(series, n, m): the smoothed moving average used by
// MyTT/通达信. When m is omitted it defaults to 1.
//
//	SMA[i] = (m * X[i] + (n - m) * SMA[i-1]) / n
func sma(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgsBetween("SMA", len(args), 2, 3); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("SMA", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("SMA", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	m := 1
	if len(args) == 3 {
		m, err = asInt("SMA", 2, args[2])
		if err != nil {
			return series.Series{}, err
		}
	}
	if m > n {
		return series.Series{}, fmt.Errorf("SMA: weight must not exceed period")
	}
	return smaSeries(s, n, m), nil
}

// rsi implements RSI(series, period) using Wilder's smoothing.
func rsi(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("RSI", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("RSI", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("RSI", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rsiSeries(s, n), nil
}

// roc implements ROC(series, n): rate of change over n bars, expressed in
// percent.
func roc(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("ROC", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("ROC", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("ROC", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	out := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		if i < n {
			out[i] = math.NaN()
			continue
		}
		base := s.At(i - n)
		cur := s.At(i)
		if math.IsNaN(base) || math.IsNaN(cur) || base == 0 {
			out[i] = math.NaN()
			continue
		}
		out[i] = (cur - base) / base * 100
	}
	r, _ := s.WithValues(out)
	return r, nil
}

// macdDIF implements MACD(series, fast, slow, signal) returning the DIF line.
func macdDIF(args []domainInd.Arg) (series.Series, error) {
	dif, _, _, err := macdLines(args)
	if err != nil {
		return series.Series{}, err
	}
	return dif, nil
}

// macdDEA implements MACD_DEA(series, fast, slow, signal) returning the
// signal line.
func macdDEA(args []domainInd.Arg) (series.Series, error) {
	_, dea, _, err := macdLines(args)
	if err != nil {
		return series.Series{}, err
	}
	return dea, nil
}

// macdHist implements MACD_HIST(...) returning the histogram (DIF-DEA)*2.
func macdHist(args []domainInd.Arg) (series.Series, error) {
	_, _, hist, err := macdLines(args)
	if err != nil {
		return series.Series{}, err
	}
	return hist, nil
}

func macdLines(args []domainInd.Arg) (series.Series, series.Series, series.Series, error) {
	if err := requireArgs("MACD", len(args), 4); err != nil {
		return series.Series{}, series.Series{}, series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("MACD", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, series.Series{}, series.Series{}, err
	}
	fast, err := asInt("MACD", 1, args[1])
	if err != nil {
		return series.Series{}, series.Series{}, series.Series{}, err
	}
	slow, err := asInt("MACD", 2, args[2])
	if err != nil {
		return series.Series{}, series.Series{}, series.Series{}, err
	}
	signal, err := asInt("MACD", 3, args[3])
	if err != nil {
		return series.Series{}, series.Series{}, series.Series{}, err
	}
	emaFast := emaSeries(s, fast)
	emaSlow := emaSeries(s, slow)

	dif := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		dif[i] = emaFast.At(i) - emaSlow.At(i)
	}
	difSeries, _ := s.WithValues(dif)
	deaSeries := emaSeries(difSeries, signal)
	hist := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		hist[i] = (difSeries.At(i) - deaSeries.At(i)) * 2
	}
	histSeries, _ := s.WithValues(hist)
	return difSeries, deaSeries, histSeries, nil
}

// trueRange requires the previous close; the first bar and gaps remain unknown.
func trueRange(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("TR", len(args), 3); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	high, err := asSeries("TR", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	low, err := asSeries("TR", 1, args[1], anchor)
	if err != nil {
		return series.Series{}, err
	}
	close, err := asSeries("TR", 2, args[2], anchor)
	if err != nil {
		return series.Series{}, err
	}
	if high.Len() != low.Len() || high.Len() != close.Len() {
		return series.Series{}, fmtAlignError("TR")
	}
	out := make([]float64, high.Len())
	for i := range out {
		out[i] = math.NaN()
		if i == 0 {
			continue
		}
		h, l, p := high.At(i), low.At(i), close.At(i-1)
		if math.IsNaN(h) || math.IsNaN(l) || math.IsNaN(p) || math.IsInf(h, 0) || math.IsInf(l, 0) || math.IsInf(p, 0) || h < l {
			continue
		}
		out[i] = math.Max(h-l, math.Max(math.Abs(h-p), math.Abs(l-p)))
	}
	result, _ := high.WithValues(out)
	return result, nil
}

// atr uses Wilder smoothing, seeded by the mean of n consecutive true ranges.
func atr(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("ATR", len(args), 4); err != nil {
		return series.Series{}, err
	}
	n, err := asInt("ATR", 3, args[3])
	if err != nil {
		return series.Series{}, err
	}
	tr, err := trueRange(args[:3])
	if err != nil {
		return series.Series{}, err
	}
	return seededSmoothing(tr, n, 1/float64(n)), nil
}

// Flat H+L+C windows have no defined CCI. Roundoff in either the sum
// or its moving average can otherwise create a nonzero denominator.
// Use a cheap rejection first, then confirm equality in source decimals.
func flatTypical(high, low, close series.Series, start, end int) bool {
	h, l, c := high.At(start), low.At(start), close.At(start)
	s := h + l + c
	if math.IsNaN(s) || math.IsInf(s, 0) {
		return false
	}
	for j := start + 1; j <= end; j++ {
		a, b, d := high.At(j), low.At(j), close.At(j)
		if a == h && b == l && d == c {
			continue
		}
		u := a + b + d
		if math.IsNaN(u) || math.IsInf(u, 0) || math.Abs(u-s) > 1e-14*(math.Abs(h)+math.Abs(l)+math.Abs(c)+math.Abs(a)+math.Abs(b)+math.Abs(d)) {
			return false
		}
		x, y := decimalValue(h), decimalValue(a)
		x.Add(x, decimalValue(l)).Add(x, decimalValue(c))
		y.Add(y, decimalValue(b)).Add(y, decimalValue(d))
		if x.Cmp(y) != 0 {
			return false
		}
	}
	return true
}

// cci implements CCI(high, low, close, n): commodity channel index.
func cci(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("CCI", len(args), 4); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	high, err := asSeries("CCI", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	low, err := asSeries("CCI", 1, args[1], anchor)
	if err != nil {
		return series.Series{}, err
	}
	close, err := asSeries("CCI", 2, args[2], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("CCI", 3, args[3])
	if err != nil {
		return series.Series{}, err
	}
	if high.Len() != low.Len() || high.Len() != close.Len() {
		return series.Series{}, fmtAlignError("CCI")
	}
	tp := make([]float64, close.Len())
	for i := 0; i < close.Len(); i++ {
		h, l, c := high.At(i), low.At(i), close.At(i)
		if math.IsNaN(h) || math.IsNaN(l) || math.IsNaN(c) {
			tp[i] = math.NaN()
			continue
		}
		tp[i] = (h + l + c) / 3
	}
	tpSeries, _ := close.WithValues(tp)
	ma := rollingMean(tpSeries, n)
	out := make([]float64, close.Len())
	for i := 0; i < close.Len(); i++ {
		if i+1 < n || math.IsNaN(ma.At(i)) || math.IsNaN(tp[i]) {
			out[i] = math.NaN()
			continue
		}
		var dev float64
		valid := true
		for j := i - n + 1; j <= i; j++ {
			if math.IsNaN(tp[j]) {
				valid = false
				break
			}
			dev += math.Abs(tp[j] - ma.At(i))
		}
		if !valid {
			out[i] = math.NaN()
			continue
		}
		meanDev := dev / float64(n)
		if meanDev == 0 || flatTypical(high, low, close, i-n+1, i) {
			out[i] = math.NaN()
			continue
		}
		out[i] = (tp[i] - ma.At(i)) / (0.015 * meanDev)
	}
	r, _ := close.WithValues(out)
	return r, nil
}

// wr implements WR(high, low, close, n): Williams %R in the common positive
// 0-100 range used by Chinese trading formula systems.
func wr(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("WR", len(args), 4); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	high, err := asSeries("WR", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	low, err := asSeries("WR", 1, args[1], anchor)
	if err != nil {
		return series.Series{}, err
	}
	close, err := asSeries("WR", 2, args[2], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("WR", 3, args[3])
	if err != nil {
		return series.Series{}, err
	}
	if high.Len() != low.Len() || high.Len() != close.Len() {
		return series.Series{}, fmtAlignError("WR")
	}
	hhv := rollingExtreme(high, n, true)
	llv := rollingExtreme(low, n, false)
	out := make([]float64, close.Len())
	for i := 0; i < close.Len(); i++ {
		h, l, c := hhv.At(i), llv.At(i), close.At(i)
		if math.IsNaN(h) || math.IsNaN(l) || math.IsNaN(c) || h == l {
			out[i] = math.NaN()
			continue
		}
		out[i] = (h - c) / (h - l) * 100
	}
	r, _ := close.WithValues(out)
	return r, nil
}

// obv implements OBV(close, volume): on-balance volume, seeded at 0.
func obv(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("OBV", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	close, err := asSeries("OBV", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	vol, err := asSeries("OBV", 1, args[1], anchor)
	if err != nil {
		return series.Series{}, err
	}
	if close.Len() != vol.Len() {
		return series.Series{}, fmtAlignError("OBV")
	}
	out := make([]float64, close.Len())
	if close.Len() == 0 {
		r, _ := close.WithValues(out)
		return r, nil
	}
	out[0] = 0
	for i := 1; i < close.Len(); i++ {
		cur, prev, volume := close.At(i), close.At(i-1), vol.At(i)
		if math.IsNaN(cur) || math.IsNaN(prev) || math.IsNaN(volume) {
			out[i] = math.NaN()
			continue
		}
		base := out[i-1]
		if math.IsNaN(base) {
			base = 0
		}
		switch {
		case cur > prev:
			out[i] = base + volume
		case cur < prev:
			out[i] = base - volume
		default:
			out[i] = base
		}
	}
	r, _ := close.WithValues(out)
	return r, nil
}

// --- shared helpers ---

// EMA seeds from n consecutive finite samples. Leading warmup NaNs from
// nested indicators are skipped; a missing sample resets the segment.
func emaSeries(s series.Series, n int) series.Series {
	return seededSmoothing(s, n, 2/(float64(n)+1))
}

func seededSmoothing(s series.Series, n int, alpha float64) series.Series {
	out := make([]float64, s.Len())
	count, sum, previous := 0, 0.0, math.NaN()
	for i := range out {
		out[i] = math.NaN()
		v := s.At(i)
		if n <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			count, sum, previous = 0, 0, math.NaN()
			continue
		}
		if count < n {
			sum += v
			count++
			if count < n {
				continue
			}
			previous = sum / float64(n)
		} else {
			previous = alpha*v + (1-alpha)*previous
		}
		out[i] = previous
	}
	r, _ := s.WithValues(out)
	return r
}

func smaSeries(s series.Series, n, m int) series.Series {
	out := make([]float64, s.Len())
	if n <= 0 || m <= 0 || m > n || s.Len() == 0 {
		for i := range out {
			out[i] = math.NaN()
		}
		r, _ := s.WithValues(out)
		return r
	}
	prev := math.NaN()
	for i := 0; i < s.Len(); i++ {
		v := s.At(i)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			out[i] = math.NaN()
			prev = math.NaN()
			continue
		}
		if math.IsNaN(prev) {
			prev = v
			out[i] = v
			continue
		}
		prev = (float64(m)*v + float64(n-m)*prev) / float64(n)
		out[i] = prev
	}
	r, _ := s.WithValues(out)
	return r
}

// Wilder RSI seeds from n consecutive finite differences and restarts
// after a data gap; unavailable history remains NaN rather than false zero.
func rsiSeries(s series.Series, n int) series.Series {
	out := make([]float64, s.Len())
	previous, gains, losses, count := math.NaN(), 0.0, 0.0, 0
	for i := range out {
		out[i] = math.NaN()
		v := s.At(i)
		if n <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			previous, gains, losses, count = math.NaN(), 0, 0, 0
			continue
		}
		if math.IsNaN(previous) {
			previous = v
			continue
		}
		difference := v - previous
		previous = v
		gain, loss := math.Max(difference, 0), math.Max(-difference, 0)
		if count < n {
			gains += gain
			losses += loss
			count++
			if count < n {
				continue
			}
			gains /= float64(n)
			losses /= float64(n)
		} else {
			gains = (gains*float64(n-1) + gain) / float64(n)
			losses = (losses*float64(n-1) + loss) / float64(n)
		}
		out[i] = rsiValue(gains, losses)
	}
	r, _ := s.WithValues(out)
	return r
}

func rsiValue(gain, loss float64) float64 {
	if loss == 0 {
		if gain == 0 {
			return 50
		}
		return 100
	}
	rs := gain / loss
	return 100 - 100/(1+rs)
}
