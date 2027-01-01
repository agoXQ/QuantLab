package forward

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	fw "github.com/agoXQ/QuantLab/app/backtest/domain/forwardwindow"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
)

type MissingInput struct{ Dependency string }

func (e MissingInput) Error() string { return "missing execution input" }
func (e MissingInput) Unwrap() error { return Unavailable }

// MaxCachedBars bounds the shared short-window path. Longer windows keep
// the same requested length and are processed in per-security batches.
const MaxCachedBars = 128

// ConsumeClose runs before the market snapshot is released.
type ConsumeClose func(map[string][]marketdata.Bar, executor.StrategyExecutor) error
type Inputs func(context.Context, *backtestjob.BacktestJob, time.Time, ConsumeClose) (string, error)
type Runtime struct {
	FiniteInputs FiniteInputs
	Inputs       Inputs
	Ready        func(context.Context, time.Time) error
	Benchmark    func(context.Context, time.Time, time.Time) (float64, error)
	Prepare      func(context.Context, *backtestjob.BacktestJob) error
	Executor     executor.StrategyExecutor
	Matcher      matching.Engine
	Revision     func(context.Context) (string, error)
	Bars         func(context.Context, time.Time, int) (map[string][]marketdata.Bar, string, error)
	Opening      func(context.Context, time.Time, []string) (map[string]matching.BarSnapshot, string, error)
}
type account struct {
	AsOf   time.Time
	Halted map[string]bool
	bt.ForwardState
	Previous, Drawdown float64
}

func cash(v float64) string { return fmt.Sprintf("%.2f", v) }

func rate(v float64) string { return fmt.Sprintf("%.10f", v) }

func mark(p *portfolio.Portfolio, at time.Time) M {
	total := p.Cash
	rows := []M{}
	for code, h := range p.Positions {
		price := h.MarketPrice
		value := price * float64(h.Quantity)
		total += value
		rows = append(rows, M{"code": code, "qty": h.Quantity, "price": cash(price), "cost": cash(h.CostPrice), "value": cash(value), "pnl": cash(value - h.CostPrice*float64(h.Quantity))})
	}
	sort.Slice(rows, func(i, j int) bool { return str(rows[i], "code") < str(rows[j], "code") })
	return M{"cash": cash(p.Cash), "equity": cash(total), "positions": rows, "as_of": stamp(at)}
}

type event struct {
	A, Rev, Gen int64
	Phase       string
	Due         time.Time
	State       account
	F           frozen
}

func (s *Service) claim(ctx context.Context) (event, error) {
	var v event
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return v, e
	}
	defer tx.Rollback()
	now, e := s.now(ctx, tx)
	if e != nil {
		return v, e
	}
	var checkpoint, payload []byte
	var sum string
	e = tx.QueryRowContext(ctx, `with pick as (select id from forward_accounts where due<=$1 and (phase <> 'open' or due+interval '5 hours 30 minutes'<=$1) and (lease_until is null or lease_until<clock_timestamp()) order by due,id limit 1 for update skip locked)
 update forward_accounts a set generation=generation+1,lease_until=clock_timestamp()+interval '3 minutes' from pick,forward_snapshots b where a.id=pick.id and b.account_id=a.id returning a.id,a.revision,a.generation,a.phase,a.due,a.checkpoint,b.payload,b.digest`, now).Scan(&v.A, &v.Rev, &v.Gen, &v.Phase, &v.Due, &checkpoint, &payload, &sum)
	if e != nil {
		return v, e
	}
	if e = tx.Commit(); e != nil {
		return v, e
	}
	v.Due = v.Due.In(zone)
	v.F, e = thaw(payload, sum)
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(checkpoint, &v.State); e != nil {
		return v, e
	}
	if v.F.Config.FilterMode != "" && v.Rev > 0 {
		f := v.State.Filters
		if v.State.Sessions == 0 || v.State.Last.IsZero() || f.Check(v.F.Config.FilterStart, v.F.Config.DependencyDigest) != nil || f.Keep != v.F.Config.FilterBars {
			return v, Unavailable
		}
	}
	if v.State.Port == nil {
		if v.Rev != 0 {
			return v, Unavailable
		}
		v.State.Port = portfolio.New(v.A, v.F.Capital)
		v.State.Previous = v.F.Capital
	}
	return v, nil
}

func (s *Service) Step(ctx context.Context) error {
	v, e := s.claim(ctx)
	if e == nil {
		e = s.process(ctx, v)
	}
	if e != nil && v.A != 0 {
		reason := "模拟处理暂时受阻，将自动重试"
		if errors.Is(e, Unavailable) {
			reason = "等待补数或执行条件恢复，保留最近结算结果"
		}
		var missing MissingInput
		if errors.As(e, &missing) {
			reason = fmt.Sprintf("等待 %s %s，补齐后自动重试", date(v.Due), missing.Dependency)
		}
		_, err := s.DB.ExecContext(ctx, `update forward_accounts set blocked=$4, lease_until=clock_timestamp()+interval '1 minute' where id=$1 and generation=$2 and revision=$3`, v.A, v.Gen, v.Rev, reason)
		if err != nil {
			return err
		}
		return fmt.Errorf("account %d %s: %w", v.A, v.Phase, e)
	}
	return e
}

func (s *Service) process(ctx context.Context, v event) error {
	a, f := &v.State, v.F
	day := midnight(v.Due)
	if s.PublishedDays != nil {
		days, _, err := s.PublishedDays(ctx, day)
		if err != nil || len(days) == 0 {
			return MissingInput{Dependency: "交易日历"}
		}
		if date(days[0]) != date(day) {
			next := midnight(days[0]).Add(15 * time.Hour)
			if next.Before(v.Due) || f.End != "" && date(next) > f.End {
				return MissingInput{Dependency: "赛季交易日历"}
			}
			res, e := s.DB.ExecContext(ctx, `update forward_accounts set due=$4,blocked=$5,lease_until=null where id=$1 and revision=$2 and generation=$3 and lease_until>clock_timestamp()`, v.A, v.Rev, v.Gen, next, "交易日历修订，"+date(day)+" 顺延至 "+date(next))
			if e != nil {
				return e
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return Unavailable
			}
			return nil
		}
	}
	if s.Ready == nil {
		return Unavailable
	}
	if err := s.Ready(ctx, day); err != nil {
		return err
	}
	sv := f.Snapshot
	j := &backtestjob.BacktestJob{ID: v.A, UserID: sv.AuthorID, StrategyID: sv.StrategyID, VersionID: sv.VersionID, Config: f.Config, FormulaProfile: sv.FormulaProfile, Formula: sv.FormulaText, InitialCapital: f.Capital, CreatedAt: f.First, IndicatorRevision: f.Revision}
	var benchmark any
	var err error
	var fills []*trade.Trade
	var orders []*order.Order
	var next time.Time
	phase := "close"
	final := date(day) == f.End
	var executed []*order.Order
	var openEvidence string
	protected := a.protected(f.Plan)
	// Only orders committed by the previous session may use today's open.
	if len(a.Pending) > 0 {
		executed = a.Pending
		opening := day.Add(570 * time.Minute)
		codes := []string{}
		for _, o := range executed {
			codes = append(codes, o.StockCode)
		}
		b, source, e := s.Opening(ctx, opening, codes)
		if e != nil {
			return e
		}
		if source == "" {
			return Unavailable
		}
		openEvidence = source
		fills, err = a.Open(j, day, b, s.Matcher)
		if err != nil {
			return err
		}
	}
	if !final {
		days, e := s.Days(ctx, day.AddDate(0, 0, 1))
		if e != nil {
			return e
		}
		if len(days) == 0 || !midnight(days[0]).After(day) {
			return Unavailable
		}
		next = midnight(days[0]).Add(570 * time.Minute)
	}
	if s.Benchmark != nil {
		nav, err := s.Benchmark(ctx, f.First, day)
		if err == nil && nav > 0 {
			benchmark = rate(nav)
		}
	}
	var evidence string
	j.Execution = f.Plan
	consume := func(bars map[string][]marketdata.Bar, ex executor.StrategyExecutor) error {
		j.Universe = nil
		if len(bars) == 0 {
			return Unavailable
		}
		for c := range a.Port.Positions {
			if len(bars[c]) == 0 {
				return Unavailable
			}
		}
		a.Halted = map[string]bool{}
		for c, b := range bars {
			if len(b) == 0 || date(b[len(b)-1].TradeDate) != date(day) || b[len(b)-1].Close <= 0 {
				return Unavailable
			}
			if !b[len(b)-1].Halted {
				j.Universe = append(j.Universe, c)
			} else if a.Port.Position(c) != nil {
				a.Halted[c] = true
			}
		}
		sort.Strings(j.Universe)
		return a.Close(ctx, j, day, bars, ex)
	}
	needsSnapshot := false
	if f.Plan != nil {
		for _, field := range f.Plan.Fields {
			if strings.HasPrefix(field, "snapshot:") {
				needsSnapshot = true
			}
		}
	}
	if s.FiniteInputs != nil && j.Execution == nil {
		j.Execution = s.legacyWindow(ctx, j)
	}
	if s.FiniteInputs != nil && j.Execution != nil && !j.Execution.History {
		for c := range a.Port.Positions {
			protected[c] |= fw.HeldAfter
		}
		var report WindowReport
		evidence, report, err = s.FiniteInputs(ctx, j, day.Add(15*time.Hour), protected, consume)
		report.write(v.A, v.Gen)
	} else if f.Plan != nil && (needsSnapshot || (j.Config.FilterMode != "" && j.Config.LookbackBars > 1) || j.Config.LookbackBars > MaxCachedBars || f.Plan.History || len(f.Plan.References) > 0 || f.Plan.Sessions) {
		if s.Inputs == nil {
			return Unavailable
		}
		evidence, err = s.Inputs(ctx, j, day.Add(15*time.Hour), consume)
	} else {
		var bars map[string][]marketdata.Bar
		bars, evidence, err = s.Bars(ctx, day.Add(15*time.Hour), j.Config.LookbackBars)
		if err == nil && evidence != "" {
			err = consume(bars, s.Executor)
		}
	}
	if err != nil {
		return err
	}
	if evidence == "" {
		return Unavailable
	}
	orders = a.Pending
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var valid bool
	e = tx.QueryRowContext(ctx, "select revision=$2 and generation=$3 and lease_until>clock_timestamp() from forward_accounts where id=$1 for update", v.A, v.Rev, v.Gen).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return Conflict
	}
	now, e := s.now(ctx, tx)
	if e != nil {
		return e
	}
	outcome, status := "done", "active"
	var due any = midnight(next).Add(15 * time.Hour)
	if final || !next.After(now) || len(orders) == 0 {
		if final {
			status = "finished"
			due = nil
		} else if !next.After(now) {
			outcome = "skipped"
		}
		a.Pending = nil
		orders = nil
	}
	eq := math.Round(a.Port.Snapshot(day).TotalAsset*100) / 100
	a.Drawdown = max(a.Drawdown, 1-eq/a.Peak)
	_, e = tx.ExecContext(ctx, "insert into forward_daily(account_id,day,equity,nav,daily_pnl,max_drawdown,benchmark_nav) values($1,$2,$3,$4,$5,$6,$7)", v.A, date(day), cash(eq), rate(eq/f.Capital), cash(eq-a.Previous), rate(a.Drawdown), benchmark)
	if e != nil {
		return e
	}
	a.Previous = eq
	for _, o := range executed {
		_, e = tx.ExecContext(ctx, "update forward_orders set payload=payload||jsonb_build_object('status',$3::text,'reason',$4::text) where account_id=$1 and seq=$2", v.A, o.ID, o.Status, o.Reason)
		if e != nil {
			return e
		}
	}
	for _, o := range orders {
		b, _ := json.Marshal(M{"code": o.StockCode, "qty": o.Quantity, "side": o.Side, "reason": o.Reason, "status": o.Status, "planned_at": stamp(next)})
		_, e = tx.ExecContext(ctx, "insert into forward_orders values($1,$2,$3,$4)", v.A, o.ID, next, string(b))

		if e != nil {
			return e
		}
	}
	for _, t := range fills {
		b, _ := json.Marshal(M{"qty": t.Quantity, "price": fmt.Sprintf("%.8f", t.Price), "fee": fmt.Sprintf("%.10f", t.Commission+t.StampDuty), "filled_at": stamp(t.TradeTime), "booked_at": stamp(now)})
		if _, e = tx.ExecContext(ctx, "insert into forward_fills(account_id,seq,payload) values($1,$2,$3)", v.A, t.OrderID, string(b)); e != nil {
			return e
		}
	}
	if len(orders) > 0 && s.Now == nil {
		var late bool
		if e = tx.QueryRowContext(ctx, "select clock_timestamp()>=$1", next).Scan(&late); e != nil {
			return e
		}
		if late {
			return Conflict
		}
	}
	if len(executed) > 0 {
		if _, e = tx.ExecContext(ctx, "insert into forward_events(account_id,day,phase,outcome,evidence) values($1,$2,'open','done',$3)", v.A, date(day), openEvidence); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "insert into forward_events(account_id,day,phase,outcome,evidence) values($1,$2,$3,$4,$5)", v.A, date(day), phase, outcome, evidence); e != nil {
		return e
	}
	a.AsOf = day.Add(15 * time.Hour)
	checkpoint, e := json.Marshal(a)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `update forward_accounts set revision=revision+1,checkpoint=$2,phase=$3,due=$4,status=$5,blocked=null,quote=null,lease_until=null,checked_at=$6 where id=$1`, v.A, string(checkpoint), phase, due, status, now)
	if e != nil {
		return e
	}
	return tx.Commit()
}

func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for i := 0; i < 100; i++ {
			run, cancel := context.WithTimeout(ctx, 150*time.Second)
			e := s.Step(run)
			cancel()
			if errors.Is(e, sql.ErrNoRows) {
				break
			}
			if e != nil {
				log.Printf("forward event: %v", e)
				if !errors.Is(e, Unavailable) {
					break
				}
			}
		}
		if e := s.publish(ctx); e != nil {
			log.Printf("forward board: %v", e)
		}
	}
}
