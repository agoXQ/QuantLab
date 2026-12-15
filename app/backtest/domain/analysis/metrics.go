// Package analysis computes evidence from completed, owner-scoped backtests.
package analysis

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"math"
	"math/big"
	"strconv"
	"time"
)

type Drawdown struct {
	State    string `json:"state"`
	Loss     string `json:"loss,omitempty"`
	Peak     string `json:"peak,omitempty"`
	Trough   string `json:"trough,omitempty"`
	Recovery string `json:"recovery,omitempty"`
}

func Decimal(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }

// Window requires an exact calendar match. The first maximum keeps its peak
// and trough even if the same loss occurs again later.
func Window(curve []report.EquityPoint, days []string, start, end string) Drawdown {
	missing := Drawdown{State: "unavailable"}
	var peak, loss, threshold float64
	var high string
	out := Drawdown{State: "no_drawdown"}
	i := 0
	for _, point := range curve {
		day := point.TradeDate.Format(time.DateOnly)
		if day < start || day > end {
			continue
		}
		v := point.TotalAsset
		if i >= len(days) || days[i] != day || i > 0 && day <= days[i-1] || v < 0 || i == 0 && v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return missing
		}
		i++
		if v > peak {
			peak = v
			high = day
		}
		if drop := 1 - v/peak; drop > loss {
			loss = drop
			threshold = peak
			out = Drawdown{State: "unrecovered", Peak: high, Trough: day}
		} else if out.State == "unrecovered" && v >= threshold {
			out.State = "recovered"
			out.Recovery = day
		}
	}
	if i == 0 || i != len(days) {
		return missing
	}
	out.Loss = Decimal(loss)
	return out
}

type Constraint struct {
	Metric    string `json:"metric"`
	Direction string `json:"direction"`
	MinDelta  string `json:"min_delta,omitempty"`
	MaxDelta  string `json:"max_delta,omitempty"`
}
type Objective struct {
	Constraint
	Constraints []Constraint `json:"constraints,omitempty"`
}
type Delta struct {
	Metric  string `json:"metric"`
	Value   string `json:"value"`
	Unit    string `json:"unit"`
	Verdict string `json:"verdict"`
}

var Directions = map[string]string{"annual_return": "higher", "total_return": "higher", "max_drawdown": "lower", "volatility": "lower", "win_rate": "higher", "sharpe_ratio": "higher"}

func Unit(key string) string {
	if key == "sharpe_ratio" {
		return "ratio"
	}
	return "fraction"
}
func Evaluate(c Constraint, base, candidate float64) (Delta, bool) {
	d := Delta{Metric: c.Metric, Unit: "percentage_point", Verdict: "unmet"}
	if math.IsNaN(base) || math.IsNaN(candidate) || math.IsInf(base, 0) || math.IsInf(candidate, 0) || Directions[c.Metric] == "" || c.Direction != "higher" && c.Direction != "lower" || c.MinDelta != "" && c.MaxDelta != "" {
		return d, false
	}
	number := func(v float64) *big.Rat {
		n, _ := new(big.Rat).SetString(strconv.FormatFloat(v, 'f', -1, 64))
		return n
	}
	diff := new(big.Rat).Sub(number(candidate), number(base))
	if Unit(c.Metric) == "fraction" {
		diff.Mul(diff, big.NewRat(100, 1))
	} else {
		d.Unit = "ratio"
	}
	d.Value = diff.FloatString(6)
	pass := c.Direction == "higher" && diff.Sign() > 0 || c.Direction == "lower" && diff.Sign() < 0
	if c.MinDelta != "" || c.MaxDelta != "" {
		raw := c.MinDelta + c.MaxDelta
		if len(raw) > 32 {
			return d, false
		}
		for _, ch := range raw {
			if (ch < '0' || ch > '9') && ch != '-' && ch != '.' {
				return d, false
			}
		}
		threshold, ok := new(big.Rat).SetString(raw)
		if !ok {
			return d, false
		}
		if c.MinDelta != "" {
			if c.Direction != "higher" {
				return d, false
			}
			pass = diff.Cmp(threshold) >= 0
		} else {
			if c.Direction != "lower" {
				return d, false
			}
			pass = diff.Cmp(threshold) <= 0
		}
	}
	if pass {
		d.Verdict = "met"
	}
	return d, true
}
