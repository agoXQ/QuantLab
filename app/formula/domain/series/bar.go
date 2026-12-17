package series

import "time"

// Bar represents a single OHLCV row consumed by the evaluator.
//
// It is intentionally decoupled from the Market Data domain so that the
// Formula Engine never imports another bounded context. Adapters from the
// market data port populate this struct.
type Bar struct {
	// Historical observations supplied with the same frozen security-day.
	Industry   string  `json:"industry,omitempty"`
	PreClose   float64 `json:"pre_close,omitempty"`
	UpperLimit float64 `json:"upper_limit,omitempty"`
	LimitKnown bool    `json:"limit_known,omitempty"`
	Timestamp  time.Time
	Open       float64
	High       float64
	Low        float64
	Close      float64
	Volume     float64
	Amount     float64
	// DailyFields contains only observed values for this stock and date.
	DailyFields map[string]float64
}
