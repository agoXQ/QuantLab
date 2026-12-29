package marketingest

import (
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/adjustment"
)

type stockBar struct {
	PeriodStart string   `json:"period_start"`
	FirstDate   string   `json:"first_date"`
	TradeDate   string   `json:"trade_date"`
	Completion  string   `json:"completion"`
	Open        float64  `json:"open"`
	High        float64  `json:"high"`
	Low         float64  `json:"low"`
	Close       float64  `json:"close"`
	RawClose    float64  `json:"raw_close"`
	Volume      *float64 `json:"volume"`
	Amount      *float64 `json:"amount"`
	Previous    *float64 `json:"pre_close"`
	Change      *float64 `json:"pct_chg"`
	Amplitude   *float64 `json:"amplitude"`
}

func periodBounds(date time.Time, period string) (time.Time, time.Time) {
	switch period {
	case "week":
		first := date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
		return first, first.AddDate(0, 0, 6)
	case "month":
		first := date.AddDate(0, 0, 1-date.Day())
		return first, first.AddDate(0, 1, -1)
	}
	return date, date
}

func periodCompletion(end time.Time, to string, calendar map[string]bool) string {
	state := "closed"
	for end.Format(time.DateOnly) > to {
		open, ok := calendar[end.Format(time.DateOnly)]
		if open {
			return "open"
		}
		if !ok {
			state = "unknown"
		}
		end = end.AddDate(0, 0, -1)
	}
	return state
}

func totalValue(a, b *float64) *float64 {
	if a == nil || b == nil {
		return nil
	}
	v := *a + *b
	return &v
}

// Input is ascending and includes at most one preceding close. It has
// already been checked for coverage, so a skipped day is a known non-trade.
func stockBars(days []stockQuote, prev *stockQuote, period, mode, to string, anchor float64, calendar map[string]bool) ([]stockBar, error) {
	raw := make([]*marketbar.MarketBar, 0, len(days)+1)
	add := func(d stockQuote) {
		raw = append(raw, &marketbar.MarketBar{Open: d.Open, High: d.High, Low: d.Low, Close: d.Close, AdjFactor: d.Factor})
	}
	if prev != nil {
		add(*prev)
	}
	for _, d := range days {
		add(d)
	}
	prices, err := adjustment.ApplyWithAnchor(raw, valueobject.Adjustment(mode), anchor)
	if err != nil {
		return nil, ErrSeriesFactor
	}
	var previous *float64
	if prev != nil {
		if !positive(prices[0].Close) {
			return nil, fmt.Errorf("%w（%s）", ErrSeriesFactor, prev.Date)
		}
		previous = &prices[0].Close
		prices = prices[1:]
	}
	out := make([]stockBar, 0, len(days))
	for i, d := range days {
		date, _ := time.Parse(time.DateOnly, d.Date)
		start, end := periodBounds(date, period)
		key := start.Format(time.DateOnly)
		p := prices[i]
		if !positive(p.Open) || !positive(p.High) || !positive(p.Low) || !positive(p.Close) {
			return nil, fmt.Errorf("%w（%s）", ErrSeriesFactor, d.Date)
		}
		if len(out) == 0 || out[len(out)-1].PeriodStart != key {
			if len(out) > 0 {
				previous = &out[len(out)-1].Close
			}
			out = append(out, stockBar{PeriodStart: key, FirstDate: d.Date, Completion: periodCompletion(end, to, calendar),
				Open: p.Open, High: p.High, Low: p.Low, Volume: d.Volume, Amount: d.Amount, Previous: previous})
		} else {
			bar := &out[len(out)-1]
			bar.High = max(bar.High, p.High)
			bar.Low = min(bar.Low, p.Low)
			bar.Volume = totalValue(bar.Volume, d.Volume)
			bar.Amount = totalValue(bar.Amount, d.Amount)
		}
		bar := &out[len(out)-1]
		bar.TradeDate = d.Date
		bar.Close = p.Close
		bar.RawClose = d.Close
		if period == "day" && mode == "none" {
			bar.Previous = d.Previous
			bar.Change = d.Change
		}
	}
	for i := range out {
		bar := &out[i]
		if bar.Previous != nil && positive(*bar.Previous) {
			amplitude := (bar.High - bar.Low) / *bar.Previous * 100
			bar.Amplitude = &amplitude
			if period != "day" || mode != "none" {
				change := (bar.Close - *bar.Previous) / *bar.Previous * 100
				bar.Change = &change
			}
		}
	}
	return out, nil
}
