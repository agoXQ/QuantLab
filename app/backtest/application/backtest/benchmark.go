package backtest

import (
	"context"
	"time"
)

// BenchmarkPrices supplies current, validated prices for display only.
// These observations must never be inputs to historical execution.
type BenchmarkPrices interface {
	Closes(context.Context, time.Time, time.Time) ([]BenchmarkClose, error)
}

type BenchmarkClose struct {
	Date  string
	Close float64
}
