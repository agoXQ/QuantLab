package evaluator

import "github.com/agoXQ/QuantLab/app/formula/domain/series"

// DailyClosePort is an optional capability of immutable replay inputs.
// DailyClose must select exactly the same visible rows as LoadBars for day
// requests, including the same warmup and adjusted or supplemental bars.
type DailyClosePort interface {
	DailyClose(req BarsRequest, code string) series.Samples
	// MeanColumn returns optional, shard-local scratch for the stock order and
	// effective window in req. Nil disables memoization without changing results.
	MeanColumn(req BarsRequest, period int) *DailyMeanColumn
}

// DailyMeanColumn is published only after every stock has been evaluated.
// A ready column may contain NaNs, including a whole day without warmup.
type DailyMeanColumn struct {
	Values []float64
	Ready  bool
}
