package transport

import (
	"encoding/json"
	"math/big"
	"strconv"
	"strings"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
)

// Convert exactly before signing. Bound the exponent before passing it to big.Rat.
func scaledDecimal(raw json.RawMessage, scale int64) (int64, bool) {
	if len(raw) == 0 || len(raw) > 64 || raw[0] < '0' || raw[0] > '9' || !json.Valid(raw) {
		return 0, false
	}
	s := string(raw)
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exp, err := strconv.Atoi(s[i+1:])
		if err != nil || exp < -64 || exp > 64 {
			return 0, false
		}
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, false
	}
	v.Mul(v, big.NewRat(scale, 1))
	if !v.IsInt() || !v.Num().IsInt64() {
		return 0, false
	}
	return v.Num().Int64(), true
}

func parseFen(raw json.RawMessage) (int64, bool) {
	n, ok := scaledDecimal(raw, 100)
	if !ok {
		return 0, false
	}
	return n, n > 0 && n <= 100_000_000_000_000
}

func capitalConfirmed(data object, fen int64) bool {
	sources, _ := data["sources"].(object)
	return sources["capital"] == "options" && data["capital"] == float64(fen)/100
}

type FeeOptions struct {
	Commission json.RawMessage `json:"commission_rate"`
	Minimum    json.RawMessage `json:"min_commission"`
	Slip       json.RawMessage `json:"slippage_rate"`
	Duty       json.RawMessage `json:"stamp_duty_rate"`
	Mode       json.RawMessage `json:"stamp_duty_mode"`
}

func (f FeeOptions) apply(q *bt.ResearchPreview) bool {
	o := q.RunOptions
	if o == nil {
		o = &bt.ResearchRunOptions{Version: 1}
	}
	if f.Mode != nil {
		var mode string
		if json.Unmarshal(f.Mode, &mode) != nil || (mode != "fixed" && mode != "historical") || (mode == "fixed") != (f.Duty != nil) {
			return false
		}
		o.StampDutyMode = &mode
		q.RunOptions = o
	}
	for _, item := range []struct {
		raw             json.RawMessage
		target          **int64
		scale, min, max int64
	}{
		{f.Commission, &o.CommissionPpm, 1e6, 1, 1e6},
		{f.Minimum, &o.MinCommissionFen, 100, 0, 1e14},
		{f.Slip, &o.SlippagePpm, 1e6, 0, 999999},
		{f.Duty, &o.StampDutyPpm, 1e6, 0, 1e6},
	} {
		if item.raw == nil {
			continue
		}
		v, ok := scaledDecimal(item.raw, item.scale)
		if !ok || v < item.min || v > item.max {
			return false
		}
		*item.target = &v
		q.RunOptions = o
	}
	if o.StampDutyPpm != nil {
		fixed := "fixed"
		o.StampDutyMode = &fixed
	}
	return true
}

func feesConfirmed(data object, o *bt.ResearchRunOptions) bool {
	if o == nil {
		return true
	}
	sources, _ := data["sources"].(object)
	config, _ := data["config"].(object)
	if o.StampDutyMode != nil && (config["stamp_duty_mode"] != *o.StampDutyMode || sources["stamp_duty_mode"] != "options") {
		return false
	}
	for _, item := range []struct {
		key   string
		v     *int64
		scale float64
	}{
		{"commission_rate", o.CommissionPpm, 1e6},
		{"min_commission", o.MinCommissionFen, 100},
		{"slippage_rate", o.SlippagePpm, 1e6},
		{"stamp_duty_rate", o.StampDutyPpm, 1e6},
	} {
		if item.v != nil && (sources[item.key] != "options" || config[item.key] != float64(*item.v)/item.scale) {
			return false
		}
	}
	return true
}
