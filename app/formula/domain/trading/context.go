// Package trading defines the immutable view available at a replay decision.
// A view is scoped to one replay day and never loaded from a live account.
package trading

import (
	"context"
	"math"
	"strings"
)

var names = []string{"ENTRY_DATE", "ENTRY_PRICE", "AVG_COST", "HOLD_DAYS", "POSITION_QTY", "AVAILABLE_QTY", "POSITION_WEIGHT", "PCT_PROFIT", "MAX_PROFIT", "MAX_LOSS", "HIGH_SINCE_ENTRY", "LOW_SINCE_ENTRY", "DRAWDOWN_FROM_PEAK", "CASH", "PORTFOLIO_DD"}

func Names() []string { return append([]string(nil), names...) }
func Reserved(name string) bool {
	name = strings.ToUpper(name)
	for _, key := range names {
		if key == name {
			return true
		}
	}
	return false
}
func Allowed(path string) bool {
	switch strings.TrimSuffix(path, "_rule") {
	case "sell", "position", "risk":
		return true
	}
	return strings.HasPrefix(path, "trading_plan.trim_steps[")
}

type View struct {
	Members    map[string]bool
	Industries map[string]string
	Sessions   map[string]Session
	Account    map[string]float64
	Positions  map[string]map[string]float64
}

func (v *View) Value(code, name string) float64 {
	if x, ok := v.Account[name]; ok {
		return x
	}
	if x, ok := v.Positions[code][name]; ok {
		return x
	}
	switch name {
	case "POSITION_QTY", "AVAILABLE_QTY", "POSITION_WEIGHT":
		return 0
	}
	return math.NaN()
}

type key struct{}

func With(ctx context.Context, v *View) context.Context { return context.WithValue(ctx, key{}, v) }
func From(ctx context.Context) *View                    { v, _ := ctx.Value(key{}).(*View); return v }

// SectionTrace is request-local diagnostic data, separate from the account view.
type SectionTrace map[string]map[string]float64
type traceKey struct{}

func WithTrace(ctx context.Context, s SectionTrace) context.Context {
	return context.WithValue(ctx, traceKey{}, s)
}
func Trace(ctx context.Context) SectionTrace { s, _ := ctx.Value(traceKey{}).(SectionTrace); return s }

type Session struct {
	Reference, Upper, Close float64
	Suspended               bool
}
