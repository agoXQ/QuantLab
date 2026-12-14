// Package decision owns the per-run target and capital allocation rules.
package decision

import (
	"maps"
	"slices"
)

type Risk struct{ Freeze, Liquidate bool }
type Intent struct {
	Current, Add, Reduce, Reweight  int64
	Exit, Removed, Trim, Rebalanced bool
}

type Budget struct {
	Limit, Cost      float64
	Shares           int64
	Stage, TrimStage int
}
type Book map[string]Budget

func (i Intent) Target(r Risk) (int64, string) {
	switch {
	case r.Liquidate:
		return 0, "liquidate"
	case i.Exit:
		return 0, "exit"
	case i.Removed:
		return 0, "rotate_out"
	case i.Trim:
		return max(0, i.Current-i.Reduce), "trim"
	case i.Rebalanced && i.Reweight < i.Current:
		return i.Reweight, "rebalance"
	case r.Freeze:
		return i.Current, "freeze"
	case i.Rebalanced:
		return i.Reweight, "rebalance"
	case i.Add > 0:
		return i.Current + i.Add, "add"
	default:
		return i.Current, "hold"
	}
}

func (b Book) Free(cash float64) float64 {
	// Sum in stable order so map iteration cannot affect lot sizing.
	for _, code := range slices.Sorted(maps.Keys(b)) {
		v := b[code]
		cash -= max(0, v.Limit-v.Cost)
	}
	return max(0, cash)
}

// Settle consumes a terminal matching result. Zero denotes rejection.
func (b Book) Settle(code string, delta int64, paid float64) {
	v := b[code]
	if v.Shares+delta <= 0 {
		delete(b, code)
		return
	}
	if delta > 0 {
		v.Cost += paid
		v.Stage++
	}
	if delta < 0 {
		v.Cost *= float64(v.Shares+delta) / float64(v.Shares)
	}
	v.Shares += delta
	b[code] = v
}

func Select(r Risk, mode string, slots int, free float64) bool {
	return !r.Liquidate && (mode == "rotate" || mode == "" && !r.Freeze && slots > 0 && free > 0)
}

func Eligible(codes []string, slots int, allowed func(string) bool) []string {
	var result []string
	for _, c := range codes {
		if len(result) >= slots {
			break
		}
		if allowed(c) {
			result = append(result, c)
		}
	}
	return result
}
