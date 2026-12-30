package portfolio

import (
	"errors"
	"math"
	"math/big"
	"sort"
	"strconv"
	"time"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

const CashVersion = "cash_v1"

var invalid = errors.New("invalid settlement inputs")

// CashBook is local to a single replay. Decimal amounts are never recovered
// from rounded snapshot or trade columns.
type CashBook struct {
	ReservedSlots  map[string]bool
	ReservedCash   float64
	ReservedShares map[string]int64
	balance        *big.Rat
	Limit          int
	last           time.Time
}

func decimal(x float64) *big.Rat {
	v, _ := new(big.Rat).SetString(strconv.FormatFloat(x, 'f', -1, 64))
	return v
}

func number(x *big.Rat) float64 { v, _ := x.Float64(); return v }

func amount(x *big.Rat) string {
	// The denominator of a finite decimal divides 10^n for n <= bit length.
	s := x.FloatString(x.Denom().BitLen())
	for len(s) > 0 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if len(s) > 0 && s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	return s
}

func NewCashBook(capital float64, limit int) (*CashBook, error) {
	v := decimal(capital)
	if v == nil || v.Sign() <= 0 || limit < 1 {
		return nil, invalid
	}
	return &CashBook{balance: v, Limit: limit}, nil
}

type quote struct{ price, slip, rate, minimum, duty *big.Rat }
type bill struct{ gross, fee, tax, slip, net *big.Rat }

func mul(x, y *big.Rat) *big.Rat { return new(big.Rat).Mul(x, y) }

func (q quote) charge(n int64, buy bool) bill {
	units := big.NewRat(n, 1)
	gross := mul(q.price, units)
	fee := mul(gross, q.rate)
	if n > 0 && fee.Cmp(q.minimum) < 0 {
		fee = q.minimum
	}
	tax := new(big.Rat)
	if !buy {
		tax = mul(gross, q.duty)
	}
	net := new(big.Rat).Add(fee, tax)
	if buy {
		net.Add(net, gross)
	} else {
		net.Sub(net, gross)
	}
	return bill{gross, fee, tax, mul(q.slip, units), net}
}

// Return the greatest affordable number of shares (A-share buy lot = 100).
func (q quote) affordable(request int64, budget *big.Rat) int64 {
	lo, hi := int64(0), request/100
	if q.charge(hi*100, true).net.Cmp(budget) <= 0 {
		return hi * 100
	}
	for lo < hi {
		k := lo + (hi-lo+1)/2
		if q.charge(k*100, true).net.Cmp(budget) <= 0 {
			lo = k
		} else {
			hi = k - 1
		}
	}
	return lo * 100
}

// PlanBuy uses the same precision for staged hard caps as settlement.
func PlanBuy(budget, price, slip, fee, minimum float64) int64 {
	if !(budget > 0 && price > 0 && slip >= 0 && fee >= 0 && minimum >= 0) || math.IsInf(budget+price+slip+fee+minimum, 0) {
		return 0
	}
	q, _, err := openQuote(m.BarSnapshot{Open: price}, m.CostConfig{SlippageRate: slip, CommissionRate: fee, MinCommission: minimum}, true)
	if err != nil {
		return 0
	}
	cash := decimal(budget)
	units := new(big.Rat).Quo(cash, q.price)
	ceiling := new(big.Int).Quo(units.Num(), units.Denom())
	if !ceiling.IsInt64() {
		return 0
	}
	return q.affordable(ceiling.Int64(), cash)
}

func openQuote(b m.BarSnapshot, c m.CostConfig, buy bool) (quote, string, error) {
	if b.Halted {
		return quote{}, "halted", nil
	}
	open := decimal(b.Open)
	if open == nil || open.Sign() <= 0 {
		return quote{}, "", invalid
	}
	if buy && b.LimitUp {
		return quote{}, "limit_up", nil
	}
	if !buy && b.LimitDown {
		return quote{}, "limit_down", nil
	}
	slip := mul(open, decimal(c.SlippageRate))
	p := new(big.Rat).Sub(open, slip)
	if buy {
		p.Add(open, slip)
	}
	if p.Sign() <= 0 {
		return quote{}, "", invalid
	}
	return quote{p, slip, decimal(c.CommissionRate), decimal(c.MinCommission), decimal(c.StampDutyRate)}, "", nil
}

// Settle validates a whole opening batch on private copies. Sellability is
// the opening book, so shares bought by this batch never fund a sale.
func (a *CashBook) Settle(day time.Time, p *Portfolio, orders []*order.Order, bars map[string]m.BarSnapshot, cost m.CostConfig, caps map[string]float64) ([]*trade.Trade, error) {
	if !day.After(a.last) || cost.SlippageRate >= 1 || len(p.Positions) > a.Limit {
		return nil, invalid
	}
	for _, v := range []float64{cost.SlippageRate, cost.CommissionRate, cost.MinCommission, cost.StampDutyRate} {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, invalid
		}
	}
	left := map[string]*big.Rat{}
	for code, v := range caps {
		r := decimal(v)
		if r == nil || r.Sign() < 0 {
			return nil, invalid
		}
		left[code] = r
	}
	seq := make([]int, len(orders))
	staged := make([]order.Order, len(orders))
	seen := map[int64]bool{}
	for i, o := range orders {
		if o == nil || o.ID <= 0 || o.Status != vo.OrderStatusPending || o.Quantity <= 0 || o.StockCode == "" || o.JobID != p.JobID || (o.Side != vo.OrderSideBuy && o.Side != vo.OrderSideSell) || seen[o.ID] {
			return nil, invalid
		}
		seen[o.ID] = true
		if _, ok := bars[o.StockCode]; !ok {
			return nil, errors.New("missing opening evidence for " + o.StockCode + " on " + day.Format(time.DateOnly))
		}
		seq[i] = i
		staged[i] = *o
	}
	// The planner has already ranked buys and resolved score ties by code.
	sort.SliceStable(seq, func(i, j int) bool {
		l, r := staged[seq[i]], staged[seq[j]]
		if l.Side != r.Side {
			return l.Side == vo.OrderSideSell
		}
		if l.Priority != r.Priority {
			return l.Priority < r.Priority
		}
		return l.StockCode < r.StockCode
	})
	held, sellable := map[string]int64{}, map[string]int64{}
	for code, pos := range p.Positions {
		if pos == nil || pos.Quantity <= 0 {
			return nil, invalid
		}
		held[code] = pos.Quantity
		sellable[code] = pos.Quantity
	}
	// Count the union of outstanding reservations and positive holdings.
	occupied := map[string]bool{}
	for code, ok := range a.ReservedSlots {
		if ok {
			occupied[code] = true
		}
	}
	for code := range held {
		occupied[code] = true
	}
	if len(occupied) > a.Limit {
		return nil, invalid
	}
	for code, n := range a.ReservedShares {
		if n < 0 || n > sellable[code] {
			return nil, invalid
		}
		sellable[code] -= n
	}
	reserved := decimal(a.ReservedCash)
	if reserved == nil || reserved.Sign() < 0 || reserved.Cmp(a.balance) > 0 {
		return nil, invalid
	}
	cash := new(big.Rat).Set(a.balance)
	var fills []*trade.Trade
	for step, i := range seq {
		o := &staged[i]
		code := o.StockCode
		buy := o.Side == vo.OrderSideBuy
		b := bars[code]
		q, why, err := openQuote(b, cost, buy)
		if err != nil {
			return nil, err
		}
		n := o.Quantity
		x := &order.Settlement{Version: CashVersion, Sequence: step + 1, Intent: o.Reason, CashBefore: amount(cash), SharesBefore: held[code], SlotsBefore: len(occupied), SellableBefore: sellable[code]}
		o.Settlement = x
		x.AvailableBefore = amount(new(big.Rat).Sub(cash, reserved))
		cap := left[code]
		if cap != nil {
			x.BudgetBefore = amount(cap)
		}
		if caps != nil && buy && cap == nil {
			return nil, invalid
		}
		reason := ""
		if why == "" && buy {
			if !occupied[code] && len(occupied) >= a.Limit {
				why = "position_limit"
			} else {
				budget := new(big.Rat).Sub(cash, reserved)
				constraint := "cash"
				if cap != nil && cap.Cmp(budget) <= 0 {
					budget = cap
					constraint = "budget"
				}
				n = q.affordable(n, budget)
				if q.charge(n, true).net.Cmp(budget) > 0 || (o.Quantity-n >= 100 && q.charge(n+100, true).net.Cmp(budget) <= 0) {
					return nil, invalid
				}
				if n == 0 || n < o.Quantity && caps != nil {
					why = constraint + "_gap"
				} else if n < o.Quantity {
					reason = "reduced_" + constraint
				}
			}
		} else if why == "" {
			n = min(n, sellable[code])
			if n < held[code] {
				n = n / 100 * 100
			}
			if n == 0 {
				why = "sellable_gap"
			} else if n < o.Quantity {
				reason = "reduced_sellable"
			}
		}
		if why == "" {
			bill := q.charge(n, buy)
			if bill.net.Cmp(new(big.Rat).Sub(cash, reserved)) > 0 {
				why = "cash_gap"
			} else {
				if n <= 0 || buy && n > math.MaxInt64-held[code] || math.IsInf(number(bill.gross), 0) {
					return nil, invalid
				}
				cash.Sub(cash, bill.net)
				if buy {
					held[code] += n
					occupied[code] = true
					if cap != nil {
						cap.Sub(cap, bill.net)
					}
				} else {
					held[code] -= n
					sellable[code] -= n
					if held[code] == 0 {
						delete(held, code)
						if !a.ReservedSlots[code] {
							delete(occupied, code)
						}
					}
				}
				if cash.Sign() < 0 || sellable[code] < 0 || len(occupied) > a.Limit || math.IsInf(number(cash), 0) {
					return nil, invalid
				}
				x.Gross = amount(bill.gross)
				x.Commission = amount(bill.fee)
				x.StampDuty = amount(bill.tax)
				x.Slippage = amount(bill.slip)
				at := b.FillTime
				if at.IsZero() {
					at = day.Add(90 * time.Minute)
				}
				o.FilledAt = &at
				o.FilledPrice = number(q.price)
				o.FilledQty = n
				o.Status = vo.OrderStatusFilled
				if reason != "" {
					o.Reason = reason
				}
				fills = append(fills, &trade.Trade{JobID: o.JobID, OrderID: o.ID, StockCode: code, Side: o.Side, Quantity: n, Price: o.FilledPrice, Commission: number(bill.fee), StampDuty: number(bill.tax), Slippage: number(bill.slip), TradeTime: at})
			}
		}
		if why != "" {
			o.Status = vo.OrderStatusRejected
			o.Reason = why
		}
		x.AvailableAfter = amount(new(big.Rat).Sub(cash, reserved))
		if cap != nil {
			x.BudgetAfter = amount(cap)
		}
		x.CashAfter = amount(cash)
		x.SharesAfter = held[code]
		x.SellableAfter = sellable[code]
		x.SlotsAfter = len(occupied)
	}
	for i, o := range orders {
		*o = staged[i]
	}
	a.balance = cash
	a.last = day
	return fills, nil
}

func (a *CashBook) Cash() float64 { return number(a.balance) }

func CancelEvidence(p *Portfolio, o *order.Order, a *CashBook, seq int) *order.Settlement {
	n := int64(0)
	if pos := p.Positions[o.StockCode]; pos != nil {
		n = pos.Quantity
	}
	c := amount(a.balance)
	return &order.Settlement{Version: CashVersion, Sequence: seq, Intent: o.Reason, CashBefore: c, CashAfter: c, AvailableBefore: c, AvailableAfter: c, SharesBefore: n, SharesAfter: n, SlotsBefore: len(p.Positions), SlotsAfter: len(p.Positions)}
}
