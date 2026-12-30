package backtest

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/decision"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

// One state per run, never shared between retries or historical replays.
type decisionRun struct {
	staged    bool
	book      decision.Book
	peak      float64
	scheduled func(time.Time) bool
	rotation  []string
	retiring  map[string]bool
	caps      map[string]float64
}

func newDecisionRun(j *backtestjob.BacktestJob) *decisionRun {
	return &decisionRun{staged: j.Config.TradingPlan != nil, book: decision.Book{}, peak: j.InitialCapital, scheduled: newRebalanceTrigger(j.Config.RebalanceFrequency)}
}

// settle returns terminal fills for a single session. Never spend sale proceeds
// before confirmation. A gap through the reserved amount rejects the buy.
func (r *decisionRun) settle(orders []*order.Order, fills []*trade.Trade, cash float64) ([]*trade.Trade, []*order.Order, error) {
	byCode := map[string]*order.Order{}
	for _, o := range orders {
		byCode[o.StockCode] = o
	}
	seen := map[string]bool{}
	var accepted []*trade.Trade
	var rejected []*order.Order
	for _, f := range fills {
		c := f.StockCode
		o := byCode[c]
		if o == nil || o.ID != f.OrderID || o.JobID != f.JobID || o.Side != f.Side || f.Quantity <= 0 || f.Quantity > o.Quantity {
			return nil, nil, fmt.Errorf("inconsistent fill for %s", c)
		}
		if seen[c] {
			continue
		}
		seen[c] = true
		delta := f.Quantity
		if f.Side == vo.OrderSideBuy {
			cost := f.NetAmount()
			if o.Settlement == nil && !(cost > 0 && cost <= min(cash, r.caps[c])) {
				o.Status = vo.OrderStatusRejected
				o.FilledAt = nil
				o.FilledQty = 0
				o.FilledPrice = 0
				o.Reason = "budget_gap"
				rejected = append(rejected, o)
				r.book.Settle(c, 0, 0)
				continue
			}
			cash -= cost
		} else {
			delta = -delta
		}
		r.book.Settle(c, delta, f.NetAmount())
		if b, held := r.book[c]; held && r.staged {
			if strings.HasPrefix(o.Reason, "trim:") {
				b.TrimStage++
			}
			if o.Reason == "rebalance" && delta > 0 {
				b.Stage--
			}
			r.book[c] = b
		}
		if _, held := r.book[c]; !held {
			delete(r.retiring, c)
		}
		accepted = append(accepted, f)
	}
	for c := range byCode {
		if !seen[c] {
			r.book.Settle(c, 0, 0)
		}
	}
	return accepted, rejected, nil
}

type dailyDecision struct {
	orders             []*order.Order
	buy, sell, ranking []executor.Signal
	reason             string
	reasons            map[string]string
}
type dayRules struct {
	signals map[string][]executor.Signal
	hits    map[string]map[string]struct{}
	load    func(string) ([]executor.Signal, error)
}

func (d *dayRules) eval(rules ...string) error {
	for _, rule := range rules {
		if rule == "" {
			continue
		}
		if _, ok := d.signals[rule]; ok {
			continue
		}
		sig, err := d.load(rule)
		if err != nil {
			return fmt.Errorf("decision formula: %w", err)
		}
		d.signals[rule] = sig
		d.hits[rule] = signalSet(sig)
	}
	return nil
}

func (d *dayRules) hit(rule, code string) bool { _, ok := d.hits[rule][code]; return ok }

func (s *service) decide(ctx context.Context, r *decisionRun, j *backtestjob.BacktestJob, port *portfolio.Portfolio, day time.Time, prices map[string]float64, bars map[string][]marketdata.Bar) (dailyDecision, error) {
	cfg := j.Config
	p := cfg.DecisionPolicy
	held := sortedPositionCodes(port)
	equity := port.Cash
	for _, c := range held {
		equity += port.Positions[c].MarketValue
	}
	r.peak = max(r.peak, equity)
	dd := (r.peak - equity) / r.peak
	risk := decision.Risk{Freeze: p.FreezeDrawdown > 0 && dd >= p.FreezeDrawdown, Liquidate: p.LiquidateDrawdown > 0 && dd >= p.LiquidateDrawdown}
	cache := map[string]any{}
	rules := dayRules{signals: map[string][]executor.Signal{}, hits: map[string]map[string]struct{}{}, load: func(f string) ([]executor.Signal, error) {
		return s.executeStrategy(ctx, j, f, day, bars, cache)
	}}
	out := dailyDecision{reasons: map[string]string{}}
	mode := ""
	if cfg.FilterMode != "" {
		for _, rule := range []string{j.Formula, cfg.BuyRule, cfg.RankingRule, cfg.PositionRule} {
			if strings.Contains(strings.ToUpper(rule), "FILTER") {
				if err := rules.eval(rule); err != nil {
					return out, err
				}
			}
		}
	}
	scheduled := r.scheduled(day)
	if !risk.Liquidate && len(held) > 0 {
		if err := rules.eval(cfg.RiskRule, cfg.SellRule, p.TrimRule); err != nil {
			return out, err
		}
		out.sell = rules.signals[cfg.SellRule]
		if p.Rebalance != "" {
			trigger := scheduled
			if cfg.RebalanceRule != "" {
				if err := rules.eval(cfg.RebalanceRule); err != nil {
					return out, err
				}
				trigger = slices.ContainsFunc(held, func(c string) bool { return rules.hit(cfg.RebalanceRule, c) })
			}
			if trigger {
				mode = p.Rebalance
			}
		}
	}
	if risk.Liquidate {
		r.rotation = nil
		r.retiring = nil
	}
	exits := func(c string) bool {
		return rules.hit(cfg.SellRule, c) || rules.hit(cfg.RiskRule, c) || (mode == "" && r.retiring[c])
	}
	if cfg.TradingPlan != nil && !risk.Liquidate {
		for _, c := range held {
			if exits(c) {
				continue
			}
			trim, _, add := batchRules(cfg, r.book[c])
			if err := rules.eval(trim); err != nil {
				return out, err
			}
			if mode == "" && !risk.Freeze && !rules.hit(trim, c) {
				if err := rules.eval(add); err != nil {
					return out, err
				}
			}
		}
	} else if mode == "" && !risk.Freeze && !risk.Liquidate && slices.ContainsFunc(held, func(c string) bool {
		return !exits(c) && !rules.hit(p.TrimRule, c) && r.book[c].Stage < len(p.Steps)
	}) {
		if err := rules.eval(p.AddRule); err != nil {
			return out, err
		}
	}

	slots := cfg.MaxPositionCount - len(r.book)
	if slots == 0 && len(r.retiring) == 0 {
		r.rotation = nil
	}
	selecting := decision.Select(risk, mode, slots, r.book.Free(port.Cash))
	var ranked []string
	if selecting {
		if err := rules.eval(j.Formula); err != nil {
			return out, err
		}
		out.buy = rules.signals[j.Formula]
		if len(out.buy) > 0 {
			if err := rules.eval(cfg.RankingRule, cfg.BuyRule); err != nil {
				return out, err
			}
			out.ranking = rules.signals[cfg.RankingRule]
			out.buy = rankedBuySignals(applyRankingScores(out.buy, out.ranking), 0)
			for _, sig := range out.buy {
				ranked = append(ranked, sig.StockCode)
			}
		}
	}
	if !risk.Liquidate && (selecting || mode != "") {
		if err := rules.eval(cfg.PositionRule); err != nil {
			return out, err
		}
	}
	weights := map[string]float64{}
	for _, sig := range rules.signals[cfg.PositionRule] {
		if !(sig.Score >= 0 && sig.Score <= 1) {
			return out, fmt.Errorf("invalid position weight for %s", sig.StockCode)
		}
		weights[sig.StockCode] = sig.Score
	}
	budget := func(c string) float64 {
		if cfg.PositionRule != "" {
			return equity * weights[c]
		}
		return equity * p.BudgetRatio
	}
	canEnter := func(c string) bool {
		switch {
		case exits(c):
			out.reasons[c] = "exit"
		case prices[c] <= 0:
			out.reasons[c] = "no_price"
		case budget(c) <= 0:
			out.reasons[c] = "no_budget"
		case cfg.BuyRule != "" && !rules.hit(cfg.BuyRule, c):
			out.reasons[c] = "entry_condition_false"
		default:
			return true
		}
		return false
	}
	if mode == "rotate" {
		r.rotation = decision.Eligible(ranked, cfg.MaxPositionCount, func(c string) bool {
			return !exits(c) && (port.Position(c) != nil || canEnter(c))
		})
		r.retiring = make(map[string]bool)
		for _, code := range held {
			if !slices.Contains(r.rotation, code) {
				r.retiring[code] = true
			}
		}
	} else if mode == "weight" {
		r.retiring = nil
		r.rotation = nil
	}

	cash := r.planHeld(&out, j, day, held, port.Cash, mode, risk, prices, &rules, exits, budget)
	if selecting && !risk.Freeze && slots > 0 {
		free := min(cash, r.book.Free(port.Cash))
		if mode == "rotate" {
			ranked = r.rotation
		} else if len(r.rotation) > 0 {
			// Retry intended replacements first, but recheck today's eligibility.
			prior := make([]string, 0, len(r.rotation))
			for _, c := range r.rotation {
				if rules.hit(j.Formula, c) {
					prior = append(prior, c)
				}
			}
			ranked = append(prior, ranked...)
		}
		for _, c := range ranked {
			if slots <= 0 || free <= 0 {
				break
			}
			if _, reserved := r.book[c]; reserved {
				if out.reasons[c] == "" {
					out.reasons[c] = "held_or_pending"
				}
				continue
			}
			if !canEnter(c) {
				continue
			}
			limit := min(free, budget(c))
			cap := limit * p.Steps[0]
			qty := affordable(cap, prices[c], cfg)
			if qty <= 0 {
				out.reasons[c] = "below_lot"
				continue
			}
			r.book[c] = decision.Budget{Limit: limit}
			r.caps[c] = cap
			free -= limit
			slots--
			out.reasons[c] = "entry"
			reason := "entry"
			if cfg.TradingPlan != nil {
				reason = "entry:1"
			}
			out.submit(j, day, c, qty, reason)
		}

	}
	// The v1 planner already emitted held decisions in stable order,
	// followed by the ranked replacement list. Do not discard that rank.
	if cfg.SettlementVersion == "" {
		slices.SortFunc(out.orders, func(a, b *order.Order) int { return strings.Compare(a.StockCode, b.StockCode) })
	}
	if mode == "" {
		mode = "signal"
	}
	out.reason = fmt.Sprintf("v%d:%s select=%t freeze=%t exit=%t", p.Version, mode, selecting, risk.Freeze, risk.Liquidate)
	return out, nil
}

func lots(amount, price float64) int64 {
	if !(price > 0 && amount > 0) {
		return 0
	}
	return int64(amount/price/100) * 100
}

func affordable(amount, price float64, c backtestjob.Config) int64 {
	if c.SettlementVersion == portfolio.CashVersion {
		return portfolio.PlanBuy(amount, price, c.SlippageRate, c.CommissionRate, c.MinCommission)
	}
	fill := price * (1 + c.SlippageRate)
	return lots(min(amount-c.MinCommission, amount/(1+c.CommissionRate)), fill)
}

func (out *dailyDecision) submit(j *backtestjob.BacktestJob, day time.Time, c string, delta int64, reason string) {
	if delta == 0 {
		return
	}
	side := vo.OrderSideBuy
	if delta < 0 {
		side = vo.OrderSideSell
		delta = -delta
	}
	out.orders = append(out.orders, &order.Order{JobID: j.ID, StockCode: c, Side: side, Quantity: delta, Reason: reason, Status: vo.OrderStatusPending, SubmittedAt: normalizeDate(day).Add(7 * time.Hour)})
}

func (r *decisionRun) planHeld(out *dailyDecision, j *backtestjob.BacktestJob, day time.Time, held []string, cash float64, mode string, risk decision.Risk, prices map[string]float64, rules *dayRules, exits func(string) bool, budget func(string) float64) float64 {
	cfg := j.Config
	p := cfg.DecisionPolicy
	r.caps = map[string]float64{}

	for _, c := range held {
		b := r.book[c]
		qty := b.Shares
		trim, ratio, add := batchRules(cfg, b)
		i := decision.Intent{Current: qty, Exit: exits(c), Trim: rules.hit(trim, c), Removed: mode == "rotate" && !slices.Contains(r.rotation, c)}
		i.Reduce = min(qty, int64(math.Ceil(float64(qty)*ratio/100))*100)
		if mode != "" && !i.Removed && !i.Exit {
			b.Limit = budget(c)
			r.book[c] = b
			i.Rebalanced = true
			i.Reweight = qty
			if prices[c] > 0 {
				i.Reweight = lots(b.Limit, prices[c])
			}
		} else if rules.hit(add, c) && b.Stage < len(p.Steps) {
			i.Add = lots(min(cash, b.Limit-b.Cost, b.Limit*p.Steps[b.Stage]), prices[c])
		}
		target, reason := i.Target(risk)
		if target > qty {
			cap := min(cash, b.Limit-b.Cost)
			if !i.Rebalanced {
				cap = min(cap, b.Limit*p.Steps[b.Stage])
			}
			delta := min(target-qty, affordable(cap, prices[c], cfg))
			if delta <= 0 {
				continue
			}
			r.caps[c] = cap
			cash -= cap
			target = qty + delta
		}
		if cfg.TradingPlan != nil {
			switch reason {
			case "add":
				reason = fmt.Sprintf("add:%d", b.Stage)
			case "trim":
				reason = fmt.Sprintf("trim:%d", b.TrimStage+1)
			}
		}
		out.submit(j, day, c, target-qty, reason)
	}

	return cash
}

func batchRules(cfg backtestjob.Config, b decision.Budget) (trim string, ratio float64, add string) {
	plan := cfg.TradingPlan
	if plan == nil {
		p := cfg.DecisionPolicy
		return p.TrimRule, p.TrimRatio, p.AddRule
	}
	if b.TrimStage < len(plan.TrimSteps) {
		s := plan.TrimSteps[b.TrimStage]
		trim, ratio = s.Expression, s.Ratio
	}
	if b.Stage > 0 && b.Stage < len(plan.BuySteps) {
		add = plan.BuySteps[b.Stage].Expression
	}
	return
}
