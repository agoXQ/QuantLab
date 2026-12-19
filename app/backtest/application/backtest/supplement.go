package backtest

import (
	"fmt"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"sort"
	"time"
)

// Apply before rolling windows are joined. Only the effective universe is eligible.
func ApplySessions(b map[string][]m.Bar, p *replaydata.Sessions, codes []string, start, end time.Time) error {
	if p == nil {
		return nil
	}
	var book replaydata.RetiredBook
	if p.Retired != nil {
		var err error
		book, err = replaydata.Retired(p.Retired.SHA)
		if err != nil {
			return err
		}
	}
	for _, code := range codes {
		bars := completeRetired(b[code], book[code], code, start, end, p.Halts[code])
		if ipo := p.Listing[code]; ipo != "" {
			split := sort.Search(len(bars), func(i int) bool { return bars[i].TradeDate.Format(time.DateOnly) >= ipo })
			bars = bars[split:]
		}
		if last := p.Delisting[code]; last != "" {
			bars = bars[:sort.Search(len(bars), func(i int) bool { return bars[i].TradeDate.Format(time.DateOnly) >= last })]
		}
		if p.History != nil {
			for i := range bars {
				if bars[i].Volume == 0 {
					bars[i].Halted = true
				}
			}
		}
		if p.Opening != nil {
			if hits := p.Opening.Hits[code]; len(hits) > 0 {
				for i := range bars {
					bars[i].OpeningLimit = hits[bars[i].TradeDate.Format(time.DateOnly)]
				}
			}
		}
		changed := false
		for key, h := range p.Halts[code] {
			if last := p.Delisting[code]; last != "" && key >= last || key < p.Listing[code] {
				continue
			}
			d, e := time.Parse(time.DateOnly, key)
			if e != nil || h.Close <= 0 {
				return fmt.Errorf("invalid frozen halt")
			}
			if d.Before(normalizeDate(start)) || d.After(normalizeDate(end)) {
				continue
			}
			bars = append(bars, m.Bar{StockCode: code, TradeDate: d, Halted: true, Open: h.Close, High: h.Close, Low: h.Close, Close: h.Close})
			changed = true
		}
		if changed {
			sort.Slice(bars, func(i, j int) bool { return bars[i].TradeDate.Before(bars[j].TradeDate) })
			for i := 1; i < len(bars); i++ {
				if normalizeDate(bars[i-1].TradeDate) == normalizeDate(bars[i].TradeDate) {
					return fmt.Errorf("halt conflicts with live bar")
				}
			}
		}
		if len(bars) > 0 {
			b[code] = bars
		} else {
			delete(b, code)
		}
	}
	return nil
}

func applySessions(b map[string][]m.Bar, p *replaydata.Sessions, codes []string, start, end time.Time) error {
	return ApplySessions(b, p, codes, start, end)
}
