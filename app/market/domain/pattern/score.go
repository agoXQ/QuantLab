// Package pattern compares equal-length forward-adjusted daily windows.
package pattern

import (
	"errors"
	"math"
)

type Bar struct {
	Date   string  `json:"date"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume int64   `json:"volume"`
}
type Weights map[string]float64

var Default = Weights{"shape": 40, "candle": 20, "volume": 20, "ma": 10, "amplitude": 10}
var keys = []string{"shape", "candle", "volume", "ma", "amplitude"}

func (w Weights) Valid() bool {
	positive := false
	for k, v := range w {
		if Default[k] == 0 || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
		positive = positive || v > 0
	}
	return positive
}
func (w Weights) Normalized() Weights {
	m, sum := 0., 0.
	for _, k := range keys {
		m = max(m, w[k])
	}
	out := Weights{}
	for _, k := range keys {
		out[k] = w[k] / m
		sum += out[k]
	}
	for k := range out {
		out[k] /= sum
	}
	return out
}

type Features map[string][]float64
type Score struct {
	Total  float64             `json:"total"`
	Scores map[string]*float64 `json:"scores"`
}

func clip(v float64) float64 { return max(0, min(1, v)) }
func direction(v float64) float64 {
	if v == 0 {
		return .5
	}
	if v > 0 {
		return 1
	}
	return 0
}
func Extract(history []Bar, n int, w Weights) (Features, error) {
	warm := 0
	if w["ma"] > 0 {
		warm = 19
	}
	if n < 10 || n > 60 || len(history) < n+warm {
		return nil, errors.New("history")
	}
	history = history[len(history)-n-warm:]
	bars := history[warm:]
	hi, lo, peak, dd, vol := 0., math.MaxFloat64, 0., 0., 0.
	top, bottom := 0., math.MaxFloat64
	for i, b := range history {
		if !(b.Low > 0 && b.Low <= min(b.Open, b.Close) && b.High >= max(b.Open, b.Close) && b.High < math.MaxFloat64) || b.Volume <= 0 {
			return nil, errors.New("invalid")
		}
		if i < warm {
			continue
		}
		hi = max(hi, b.Close)
		lo = min(lo, b.Close)
		peak = max(peak, b.Close)
		dd = max(dd, 1-b.Close/peak)
		top = max(top, b.High)
		bottom = min(bottom, b.Low)
		vol += float64(b.Volume)
	}
	f := Features{}
	for i, b := range bars {
		if w["shape"] > 0 && hi != lo {
			f["shape"] = append(f["shape"], (b.Close-lo)/(hi-lo))
		}
		dir := direction(b.Close - b.Open)
		if w["candle"] > 0 {
			d := b.High - b.Low
			if d == 0 {
				d = 1
			}
			f["candle"] = append(f["candle"], math.Abs(b.Close-b.Open)/d, (b.High-max(b.Close, b.Open))/d, (min(b.Close, b.Open)-b.Low)/d, dir)
		}
		if w["volume"] > 0 {
			v := clip(float64(b.Volume) * float64(n) / vol / 3)
			f["volume"] = append(f["volume"], v, .5+(dir-.5)*v)
		}
		if w["ma"] > 0 {
			ma := func(days int) float64 {
				sum := 0.
				for _, x := range history[i+20-days : i+20] {
					sum += x.Close
				}
				return sum / float64(days)
			}
			mid := ma(10)
			for _, diff := range []float64{ma(5)/mid - 1, mid/ma(20) - 1} {
				f["ma"] = append(f["ma"], direction(diff), clip(.5+diff/.2))
			}
		}
	}
	if w["amplitude"] > 0 {
		f["amplitude"] = []float64{clip(bars[n-1].Close / bars[0].Close / 2), clip(top/bottom - 1), dd}
	}
	return f, nil
}
func Compare(a, b Features, w Weights) Score {
	s := Score{Scores: map[string]*float64{}}
	weights := w.Normalized()
	for _, k := range keys {
		s.Scores[k] = nil
		if w[k] == 0 {
			continue
		}
		x, y := a[k], b[k]
		diff := 0.
		if len(x) != len(y) {
			diff = 1
		} else if len(x) > 0 {
			for i, v := range x {
				diff += math.Abs(v - y[i])
			}
			diff /= float64(len(x))
		}
		v := 100 * clip(1-diff)
		if diff < 1e-12 {
			v = 100
		}
		s.Total += v * weights[k]
		s.Scores[k] = &v
	}
	s.Total = math.Round(s.Total*10+1e-10) / 10
	return s
}
