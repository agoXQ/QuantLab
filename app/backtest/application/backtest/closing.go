package backtest

import (
	"math"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
)

type cycle struct {
	entry                               time.Time
	price, high, low, peak, best, worst float64
	first, lockedAt                     int
	factor                              float64
	qty, locked                         int64
	cost                                float64
}
type closeBook struct {
	peak      float64
	positions map[string]*cycle
}

func (b *closeBook) fill(t *trade.Trade, i int, day time.Time) {
	if t == nil || t.Quantity <= 0 {
		return
	}
	c := b.positions[t.StockCode]
	if t.Side == valueobject.OrderSideBuy {
		if c == nil {
			c = &cycle{factor: 1, entry: day, first: i, price: t.Price, low: math.Inf(1), best: math.Inf(-1), worst: math.Inf(1)}
			b.positions[t.StockCode] = c
		}
		c.cost = (c.cost*float64(c.qty) + t.NetAmount()) / float64(c.qty+t.Quantity)
		c.qty += t.Quantity
		if c.lockedAt != i {
			c.lockedAt = i
			c.locked = 0
		}
		c.locked += t.Quantity
	} else if c != nil {
		c.qty -= t.Quantity
		if c.qty <= 0 {
			delete(b.positions, t.StockCode)
		}
	}
}
func (b *closeBook) mark(s portfolio.Snapshot, i int, index map[string]map[time.Time]int, bars map[string][]marketdata.Bar) *trading.View {
	b.peak = max(b.peak, s.TotalAsset)
	v := &trading.View{Account: map[string]float64{"CASH": s.Cash}, Positions: make(map[string]map[string]float64, len(s.Positions))}
	if b.peak > 0 {
		v.Account["PORTFOLIO_DD"] = 1 - s.TotalAsset/b.peak
	}
	for _, p := range s.Positions {
		c := b.positions[p.StockCode]
		if c == nil {
			continue
		}
		c.syncFactor(&p, p.Quantity)
		locked := int64(0)
		if c.lockedAt == i {
			locked = c.locked
		}
		x := map[string]float64{"ENTRY_DATE": float64(c.entry.Year()*10000 + int(c.entry.Month())*100 + c.entry.Day()), "ENTRY_PRICE": c.price, "AVG_COST": c.cost, "HOLD_DAYS": float64(i - c.first + 1), "POSITION_QTY": float64(p.Quantity), "AVAILABLE_QTY": float64(max(0, p.Quantity-locked))}

		if s.TotalAsset != 0 {
			x["POSITION_WEIGHT"] = p.MarketValue / s.TotalAsset
		} else {
			x["POSITION_WEIGHT"] = math.NaN()
		}
		if j, ok := index[p.StockCode][normalizeDate(s.TradeDate)]; ok {
			bar := bars[p.StockCode][j]
			if bar.Volume > 0 && bar.Close > 0 && c.cost > 0 {
				gain := bar.Close/c.cost - 1
				c.best = max(c.best, gain)
				c.worst = min(c.worst, gain)
				c.high = max(c.high, bar.High)
				c.low = min(c.low, bar.Low)
				c.peak = max(c.peak, bar.Close)
			}
		}
		if c.peak > 0 {
			x["PCT_PROFIT"] = p.MarketPrice/c.cost - 1
			x["MAX_PROFIT"] = c.best
			x["MAX_LOSS"] = c.worst
			x["HIGH_SINCE_ENTRY"] = c.high
			x["LOW_SINCE_ENTRY"] = c.low
			x["DRAWDOWN_FROM_PEAK"] = 1 - p.MarketPrice/c.peak
		}
		v.Positions[p.StockCode] = x
	}
	for code := range b.positions {
		if _, ok := v.Positions[code]; !ok {
			delete(b.positions, code)
		}
	}
	return v
}

// Rebase historical prices exactly once before applying today's fills.
// Settlement owns the absolute quantity and the cumulative split factor.
func (c *cycle) syncFactor(position any, qty int64) {
	if c == nil {
		return
	}
	source, ok := position.(interface{ ShareFactor() float64 })
	if !ok {
		return
	}
	f := source.ShareFactor()
	if !(f > 0) || math.IsInf(f, 0) || f == c.factor {
		return
	}
	if c.factor <= 0 {
		c.factor = 1
	}
	ratio := c.factor / f
	c.price *= ratio
	c.cost *= ratio
	c.high *= ratio
	c.low *= ratio
	c.peak *= ratio
	c.factor = f
	c.qty = qty
}

func annotateClosing(log []explain.Signal, rule string, view *trading.View) {
	if len(log) == 0 || view == nil {
		return
	}
	upper := strings.ToUpper(rule)
	for _, name := range trading.Names() {
		if !strings.Contains(upper, name) {
			continue
		}
		unit := "ratio"
		switch name {
		case "ENTRY_DATE":
			unit = "YYYYMMDD"
		case "HOLD_DAYS":
			unit = "trading_days"
		case "AVAILABLE_QTY", "POSITION_QTY":
			unit = "shares"
		case "ENTRY_PRICE", "AVG_COST", "HIGH_SINCE_ENTRY", "LOW_SINCE_ENTRY", "CASH":
			unit = "CNY"
		}
		for i := range log {
			v := view.Value(log[i].StockCode, name)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			if log[i].Context == nil {
				log[i].Context = map[string]float64{}
				log[i].ContextUnits = map[string]string{}
			}
			log[i].Context[name] = v
			log[i].ContextUnits[name] = unit
		}
	}
}

func annotateSections(log []explain.Signal, trace trading.SectionTrace) {
	for i := range log {
		for k, v := range trace[log[i].StockCode] {
			if log[i].Context == nil {
				log[i].Context = map[string]float64{}
				log[i].ContextUnits = map[string]string{}
			}
			log[i].Context[k] = v
			log[i].ContextUnits[k] = "securities"
		}
	}
}
