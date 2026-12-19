package analysis

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"math"
	"sort"
	"time"
)

type Fill struct {
	Index                         int
	Code, Side                    string
	Quantity                      int64
	Price, Commission, Duty, Slip float64
}
type Day struct {
	Marks map[string]float64
	MV    map[string]float64
	Asset float64
}
type Period struct {
	Role       string  `json:"role"`
	From       string  `json:"from"`
	To         string  `json:"to"`
	StartAsset float64 `json:"start_asset"`
	EndAsset   float64 `json:"end_asset"`
	Return     float64 `json:"return"`
	Drawdown   float64 `json:"drawdown"`
	Sessions   int     `json:"sessions"`
}

// Chronological and retrospective. Never fit parameters on these points.
func Periods(p []report.EquityPoint, capital float64) []Period {
	if len(p) == 0 || capital <= 0 {
		return nil
	}
	last := p[len(p)-1].TradeDate.Year()
	if last-p[0].TradeDate.Year() < 3 {
		return nil
	}
	var out []Period
	var peak float64
	for _, v := range p {
		role := "development"
		if v.TradeDate.Year() == last {
			role = "retrospective_test"
		} else if v.TradeDate.Year() >= last-2 {
			role = "validation"
		}
		d := v.TradeDate.Format(time.DateOnly)
		if len(out) == 0 || out[len(out)-1].Role != role {
			if capital <= 0 {
				return nil
			}
			out = append(out, Period{Role: role, From: d, StartAsset: capital})
			peak = capital
		}
		r := &out[len(out)-1]
		r.Sessions++
		r.To = d
		r.EndAsset = v.TotalAsset
		capital = v.TotalAsset
		peak = max(peak, capital)
		r.Return = capital/r.StartAsset - 1
		r.Drawdown = max(r.Drawdown, 1-capital/peak)
	}
	if len(out) != 3 {
		return nil
	}
	return out
}

type contribution struct {
	Code string  `json:"symbol"`
	Net  float64 `json:"net_pnl"`
	Fees float64 `json:"explicit_fees"`
	Slip float64 `json:"embedded_slippage"`
}
type holding struct {
	cost  float64
	first int
	qty   int64
	pnl   float64
}

// Shares sold, including partial sales, stay in the same cycle until flat.
// Forced removals without a sell remain in portfolio attribution only.
func Attribute(fills []Fill, days []Day, net float64) map[string]any {
	if len(days) == 0 {
		return nil
	}
	ledger := map[string]*contribution{}
	held := map[string]*holding{}
	var comm, duty, slip, turn, wins, losses, exposure float64
	var sells, profitable int
	var n, win, loss, forced, age, empty, idx, peakCount, minimum int
	var durations [4]int
	var durationPnL [4]float64
	for i, d := range days {
		for idx < len(fills) && fills[idx].Index == i {
			f := fills[idx]
			idx++
			if f.Code == "" || f.Quantity <= 0 || f.Price <= 0 || min(f.Commission, f.Duty, f.Slip) < 0 {
				return nil
			}
			s := ledger[f.Code]
			if s == nil {
				s = &contribution{Code: f.Code}
				ledger[f.Code] = s
			}
			gross := float64(f.Quantity) * f.Price
			turn += gross
			if f.Commission == 5 {
				minimum++
			}
			comm += f.Commission
			duty += f.Duty
			slip += f.Slip
			h := held[f.Code]
			switch f.Side {
			case "BUY":
				if h == nil {
					h = &holding{first: i}
					held[f.Code] = h
				}
				h.cost = (h.cost*float64(h.qty) + gross) / float64(h.qty+f.Quantity)
				h.qty += f.Quantity
				gross = -gross
			case "SELL":
				sells++
				if h == nil || h.qty < f.Quantity {
					return nil
				}
				if f.Price > h.cost {
					profitable++
				}
				h.qty -= f.Quantity
			default:
				return nil
			}
			cash := gross - f.Commission - f.Duty
			h.pnl += cash
			s.Net += cash
			s.Fees += f.Commission + f.Duty
			s.Slip += f.Slip
			if h.qty == 0 {
				n++
				age += i - h.first
				bucket := 0
				for _, limit := range []int{1, 3, 5} {
					if i-h.first > limit {
						bucket++
					}
				}
				durations[bucket]++
				durationPnL[bucket] += h.pnl
				if h.pnl > 0 {
					win++
					wins += h.pnl
				} else if h.pnl < 0 {
					loss++
					losses -= h.pnl
				}
				delete(held, f.Code)
			}
		}
		for c := range held {
			if _, ok := d.MV[c]; !ok {
				delete(held, c)
				forced++
			}
		}
		if len(d.MV) == 0 {
			empty++
		}
		peakCount = max(peakCount, len(d.MV))
		for c, v := range d.MV {
			if held[c] == nil {
				return nil
			}
			if d.Asset > 0 {
				exposure += v / d.Asset
			}
			if i == len(days)-1 {
				ledger[c].Net += v
			}
		}
	}
	if idx != len(fills) {
		return nil
	}
	var sum float64
	a := make([]contribution, 0, len(ledger))
	for _, s := range ledger {
		a = append(a, *s)
	}
	sort.Slice(a, func(i, j int) bool {
		if a[i].Net == a[j].Net {
			return a[i].Code < a[j].Code
		}
		return a[i].Net < a[j].Net
	})
	for _, s := range a {
		sum += s.Net
	}
	// Persisted fills have four decimal prices; expose rounding separately.
	residual := net - sum
	if math.Abs(residual) > max(1, turn*0.00001) {
		return nil
	}
	x := map[string]any{"net_pnl": net, "pre_cost_pnl": net + comm + duty + slip, "commission": comm, "stamp_duty": duty, "embedded_slippage": slip, "total_cost": comm + duty + slip, "gross_turnover": turn, "reconciliation_residual": residual,
		"closed_cycles": n, "winning_cycles": win, "losing_cycles": loss, "non_sale_removals": forced, "open_positions": len(held), "flat_days": empty, "max_positions": peakCount, "mean_exposure": exposure / float64(len(days)),
		"worst_contributions": a[:min(5, len(a))], "best_contributions": a[max(0, len(a)-5):],
		"basis": "成交价已含滑点。成本前损益仅为同一成交路径加回费用，不模拟重新撮合。持仓从首次买入至清仓，天数为交易日间隔；未平仓与非卖出移除不计入闭合周期。"}
	x["sell_count"] = sells
	x["profitable_sells"] = profitable
	if sells == 0 {
		x["win_rate_reason"] = "NO_SALES"
	}
	if n == 0 {
		x["cycle_win_rate_reason"] = "NO_CLOSED_CYCLES"
	}
	if win == 0 {
		x["mean_win_reason"] = "NO_WINNING_CYCLES"
	}
	if loss == 0 {
		x["mean_loss_reason"] = "NO_LOSING_CYCLES"
		x["profit_factor_reason"] = "NO_LOSING_CYCLES"
	}
	if win == 0 || loss == 0 {
		x["payoff_ratio_reason"] = "NEED_WIN_AND_LOSS"
	}
	if win > 0 && loss > 0 {
		x["payoff_ratio"] = (wins / float64(win)) / (losses / float64(loss))
	}
	x["commission_equal_5_count"] = minimum
	x["holding_sessions"] = map[string]any{"intervals": []string{"0-1", "2-3", "4-5", "6+"}, "closed_counts": durations, "net_pnl": durationPnL}
	if n > 0 {
		x["mean_holding_sessions"] = float64(age) / float64(n)
		x["mean_closed_pnl"] = (wins - losses) / float64(n)
		x["cycle_win_rate"] = float64(win) / float64(n)
	}
	if win > 0 {
		x["mean_win"] = wins / float64(win)
	}
	if loss > 0 {
		x["mean_loss"] = losses / float64(loss)
		x["profit_factor"] = wins / losses
	}
	return x
}

// First close after a buy is observable without fetching or revising market bars.
func FirstClose(fills []Fill, days []Day) map[string]any {
	n, positive, skipped := 0, 0, 0
	var total float64
	for _, f := range fills {
		if f.Side != "BUY" {
			continue
		}
		if f.Index < 0 || f.Index >= len(days) || f.Quantity <= 0 || f.Price <= 0 {
			skipped++
			continue
		}
		price := days[f.Index].Marks[f.Code]
		if price <= 0 {
			skipped++
			continue
		}
		r := price/(f.Price+f.Commission/float64(f.Quantity)) - 1
		total += r
		n++
		if r > 0 {
			positive++
		}
	}
	a := map[string]any{"samples": n, "unpriced": skipped, "basis": "实际买入成交至当日收盘的等权收益，含买入佣金及价内滑点，不含卖出成本。"}
	if n > 0 {
		a["mean_return"] = total / float64(n)
		a["positive_rate"] = float64(positive) / float64(n)
	}
	return a
}

func Split(p []report.EquityPoint, capital float64, from, to string) map[string]any {
	if len(p) < 2 || capital <= 0 {
		return nil
	}
	var n int
	x := map[string]any{"basis": "回顾性时间留出，继承此前持仓，未重新训练。"}
	for _, role := range []string{"before", "holdout"} {
		r := Period{Role: role, StartAsset: capital}
		peak := capital
		for n < len(p) {
			d := p[n].TradeDate.Format(time.DateOnly)
			if role == "before" && d >= from || d > to {
				break
			}
			if r.Sessions == 0 {
				r.From = d
			}
			r.Sessions++
			r.To = d
			capital = p[n].TotalAsset
			peak = max(peak, capital)
			r.Drawdown = max(r.Drawdown, 1-capital/peak)
			n++
		}
		if r.Sessions == 0 || r.StartAsset <= 0 {
			return nil
		}
		r.EndAsset = capital
		r.Return = capital/r.StartAsset - 1
		x[role] = r
	}
	return x
}
