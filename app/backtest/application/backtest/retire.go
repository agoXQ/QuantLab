package backtest

import (
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	domorder "github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"slices"
	"sort"
	"time"
)

// A conservative stress case. No trade or hypothetical cash proceeds.
func retire(p *portfolio.Portfolio, last map[string]string, d string) []string {
	var removed []string
	for code := range p.Positions {
		if end := last[code]; end != "" && d >= end {
			delete(p.Positions, code)
			removed = append(removed, code)
		}
	}
	return removed
}
func completeRetired(bars []m.Bar, src replaydata.RetiredMember, code string, start, end time.Time, halts map[string]replaydata.Halt) []m.Bar {
	if len(src.Bars) == 0 {
		return bars
	}
	seen := map[string]bool{}
	for _, b := range bars {
		seen[b.TradeDate.Format(time.DateOnly)] = true
	}
	lo, hi := start.Format(time.DateOnly), end.Format(time.DateOnly)
	for key, q := range src.Bars {
		if key < lo || key > hi || seen[key] || halts[key].ID > 0 {
			continue
		}
		d, _ := time.Parse(time.DateOnly, key)
		bars = append(bars, m.Bar{StockCode: code, TradeDate: d, Open: q.Open, High: q.High, Low: q.Low, Close: q.Close, Volume: q.Volume, Amount: q.Amount, Halted: q.Status != "trade"})
	}
	sort.Slice(bars, func(i, j int) bool { return bars[i].TradeDate.Before(bars[j].TradeDate) })
	return bars
}
func (r *decisionRun) removeRetired(code string) {
	if r == nil {
		return
	}
	delete(r.book, code)
	delete(r.caps, code)
	delete(r.retiring, code)
	r.rotation = slices.DeleteFunc(r.rotation, func(c string) bool { return c == code })
}

// Partition in place, preserving the priority order of surviving orders.
func cancelDelisted(port *portfolio.Portfolio, cashBook *portfolio.CashBook, pendingOrders []*domorder.Order, last map[string]string, date string) ([]*domorder.Order, []*domorder.Order) {
	var canceled []*domorder.Order
	active := pendingOrders[:0]
	for _, o := range pendingOrders {
		if end := last[o.StockCode]; end != "" && date >= end {
			if cashBook != nil {
				o.Settlement = portfolio.CancelEvidence(port, o, cashBook, len(canceled)+1)
			}
			o.Status = valueobject.OrderStatusCanceled
			o.Reason = "delisted"
			canceled = append(canceled, o)
		} else {
			active = append(active, o)
		}
	}

	return active, canceled
}
