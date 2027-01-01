package svc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"

	"github.com/agoXQ/QuantLab/app/formula/application/tradingrules"
	"github.com/agoXQ/QuantLab/app/formula/research"
)

func (sc *ServiceContext) startForward(m matching.Engine, versions interface {
	LatestIndicatorRevision(context.Context) (string, error)
}) {
	if os.Getenv("FORWARD_ENABLED") != "true" {
		return
	}
	if sc.DB == nil || sc.MarketDataDB == nil || sc.StrategyResolver == nil || len(os.Getenv("FORWARD_RPC_SECRET")) < 32 {
		log.Print("forward disabled: missing storage, resolver or RPC signing key")
		return
	}
	source := forwardMarket{db: sc.MarketDataDB}
	f := &forward.Service{AnalysisVersion: research.Version, DB: sc.DB, Resolver: sc.StrategyResolver, CalendarRange: calendarRange(sc.MarketDataDB), Days: source.days, PublishedDays: source.loadDays, Runtime: forward.Runtime{Matcher: m, Executor: sc.Executor, Bars: source.cachedBars(), Opening: source.open, Ready: source.ready, Benchmark: source.benchmark}}
	if versions != nil {
		f.Revision = versions.LatestIndicatorRevision
	}
	f.Prepare = func(ctx context.Context, j *backtestjob.BacktestJob) error {
		report, history, why := executionRequirements(ctx, j, "none")
		if why != "" {
			slot := ""
			if why == "CONTEXT_NOT_ALLOWED" {
				c := j.Config
				for _, rule := range research.Rules(j.Formula, c.BuyRule, c.SellRule, c.RiskRule, c.RebalanceRule, c.PositionRule, c.RankingRule, c.TradingPlan) {
					if tradingrules.Check(rule.Path, rule.Text) != nil {
						slot = rule.Path
						break
					}
				}
			}
			if len(report.Issues) > 0 {
				slot = report.Issues[0].Rule
			}
			return forward.RuleIssue(slot)
		}
		// The forward account has no user-specified replay warmup. The
		// analysis already includes all rule slots and the closing session.
		if !history {
			j.Config.LookbackBars = max(1, report.Bars)
		}
		j.Execution = &backtestjob.ExecutionPlan{Version: 1, Analysis: report.Version, Fields: report.Fields, References: report.References, History: history}
		if report.RunFilter {
			j.Execution.Version = 2
			j.Execution.FilterBars = report.FilterBars
		}
		c := j.Config
		for _, rule := range research.Rules(j.Formula, c.BuyRule, c.SellRule, c.RiskRule, c.RebalanceRule, c.PositionRule, c.RankingRule, c.TradingPlan) {
			u := strings.ToUpper(rule.Text)
			if strings.Contains(u, "ADVANCE_RATIO") || strings.Contains(u, "LIMIT_UP_COUNT") {
				j.Execution.Sessions = true
			}
		}
		return nil
	}
	f.Inputs = forwardInputs(sc.MarketDataDB, sc.Executor)
	f.FiniteInputs = finiteInputs(sc.MarketDataDB, sc.Executor)
	sc.Forward = f
	if os.Getenv("FORWARD_WORKER_ENABLED") == "true" {
		ctx, cancel := context.WithCancel(context.Background())
		sc.forwardCancel = cancel
		sc.forwardDone = make(chan struct{})
		monthly := os.Getenv("FORWARD_MONTHLY_ENABLED") == "true"
		go func() {
			defer close(sc.forwardDone)
			var wg sync.WaitGroup
			if monthly {
				wg.Go(func() { f.RunSchedule(ctx) })
			}
			f.Run(ctx)
			wg.Wait()
		}()
	}
}

type forwardMarket struct {
	db snapshotReader
}

// calendarRange returns actual observations first, followed only by future SSE plans.
// Missing natural days stay missing so the caller can identify the exact gap.
func calendarRange(db *sql.DB) func(context.Context, time.Time, time.Time) (map[string]bool, error) {
	return func(ctx context.Context, from, to time.Time) (map[string]bool, error) {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		var plans bool
		if err = tx.QueryRowContext(ctx, "select to_regclass('market_ingest.forward_calendar') is not null").Scan(&plans); err != nil {
			return nil, err
		}
		query := `select trade_date::text,is_open from market_ingest.session where source='daoshare' and trade_date between $1 and $2`
		if plans {
			query += ` union all select trade_date::text,is_open from market_ingest.forward_calendar
 where source='daoshare' and exchange='SSE' and trade_date between $1 and $2
 and trade_date>(select coalesce(max(trade_date),'-infinity'::date) from market_ingest.session where source='daoshare')`
		}
		rows, err := tx.QueryContext(ctx, query, from.Format(time.DateOnly), to.Format(time.DateOnly))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		days := map[string]bool{}
		for rows.Next() {
			var d string
			var open bool
			if err = rows.Scan(&d, &open); err != nil {
				return nil, err
			}
			if _, ok := days[d]; ok {
				return nil, fmt.Errorf("duplicate calendar day %s", d)
			}
			days[d] = open
		}
		return days, rows.Err()
	}
}

func (f forwardMarket) days(ctx context.Context, start time.Time) ([]time.Time, error) {
	days, _, e := f.loadDays(ctx, start)
	return days, e
}
func (f forwardMarket) loadDays(ctx context.Context, start time.Time) ([]time.Time, bool, error) {
	var days []time.Time
	// Never use a plan to bridge a gap inside published observations.
	read := func(query string) error {
		rows, err := f.db.QueryContext(ctx, query, start.Format(time.DateOnly))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d time.Time
			var open bool
			if err := rows.Scan(&d, &open); err != nil {
				return err
			}
			if d.Format(time.DateOnly) != start.Format(time.DateOnly) {
				if len(days) >= 2 {
					return nil
				}
				return forward.Unavailable
			}
			if open {
				days = append(days, d)
			}
			start = start.AddDate(0, 0, 1)
			if len(days) == 3 {
				break
			}
		}
		return rows.Err()
	}
	if err := read(`select trade_date,is_open from market_ingest.session where source='daoshare' and trade_date>=$1 order by trade_date limit 45`); err != nil {
		return nil, false, err
	}
	if len(days) == 3 {
		return days, true, nil
	}
	var available bool
	if err := f.db.QueryRowContext(ctx, `select to_regclass('market_ingest.forward_calendar') is not null`).Scan(&available); err != nil {
		return nil, false, err
	}
	if available {
		if err := read(`select trade_date,is_open from market_ingest.forward_calendar where source='daoshare' and exchange='SSE' and trade_date>=$1 and trade_date>(select coalesce(max(trade_date),'-infinity'::date) from market_ingest.session where source='daoshare') order by trade_date limit 45`); err != nil {
			return nil, false, err
		}
	}
	return days, len(days) == 3, nil
}

// Only complete published daily batches enter the warm-up window. Restrict the
// projection to OHLCVA so intraday processing cannot see later daily fields.
func (f forwardMarket) window(ctx context.Context, at time.Time, n int, symbols map[string]string) (map[string][]marketdata.Bar, string, error) {
	rows, e := f.db.QueryContext(ctx, `with sessions as (select trade_date from market_ingest.session where source='daoshare' and is_open and trade_date<=$1 order by trade_date desc limit $2)
 select p.trade_date,p.ts_code,p.open,p.high,p.low,p.close,p.pre_close,p.vol,p.amount,b.last_success_at,false
 from sessions s join market_ingest.batch b on b.trade_date=s.trade_date and b.dataset='daily' and b.source='daoshare' and b.status='complete'
 join market_ingest.daily_price p on p.source=b.source and p.dataset=b.dataset and p.trade_date=s.trade_date
 union all
 select distinct h.trade_date,h.ts_code,prior.close,prior.close,prior.close,prior.close,prior.close,0,0,b.last_success_at,true
 from sessions s join market_ingest.batch b on b.trade_date=s.trade_date and b.dataset='suspend_d' and b.source='daoshare' and b.status='complete'
 join market_ingest.stock_suspension h on h.trade_date=s.trade_date and h.source=b.source
 join lateral (select close from market_ingest.daily_price where source=h.source and dataset='daily' and ts_code=h.ts_code and trade_date<h.trade_date order by trade_date desc limit 1) prior on true
 where h.suspend_type='S' and h.suspend_timing in ('','全天','09:30-15:00')
 and exists(select 1 from market_ingest.batch x where x.trade_date=s.trade_date and x.source=b.source and x.dataset='daily' and x.status='complete')
 and not exists(select 1 from market_ingest.daily_price p where p.source=h.source and p.dataset='daily' and p.trade_date=s.trade_date and p.ts_code=h.ts_code)
 order by 1,2`, at.Format(time.DateOnly), n)
	if e != nil {
		return nil, "", e
	}
	defer rows.Close()
	data := map[string][]marketdata.Bar{}
	var version time.Time
	days := map[string]bool{}
	for rows.Next() {
		var b marketdata.Bar
		var vol float64
		var seen time.Time
		if e = rows.Scan(&b.TradeDate, &b.StockCode, &b.Open, &b.High, &b.Low, &b.Close, &b.PreClose, &vol, &b.Amount, &seen, &b.Halted); e != nil {
			return nil, "", e
		}
		symbol := b.StockCode
		b.StockCode, _, _ = strings.Cut(symbol, ".")
		if symbols != nil {
			if old := symbols[b.StockCode]; old != "" && old != symbol {
				return nil, "", forward.MissingInput{Dependency: "证券身份"}
			}
			symbols[b.StockCode] = symbol
		}
		if seen.After(version) {
			version = seen
		}
		if symbols == nil || !b.Halted {
			days[b.TradeDate.Format(time.DateOnly)] = true
		}
		b.TradeDate = time.Date(b.TradeDate.Year(), b.TradeDate.Month(), b.TradeDate.Day(), 0, 0, 0, 0, time.UTC)
		b.Volume = int64(vol * 100)
		b.Amount *= 1000
		data[b.StockCode] = append(data[b.StockCode], b)
	}
	if e = rows.Err(); e != nil {
		return nil, "", e
	}
	if len(days) != n {
		return nil, "", forward.Unavailable
	}
	return data, "daily/" + version.UTC().Format(time.RFC3339Nano), nil
}

func (f forwardMarket) open(ctx context.Context, at time.Time, codes []string) (map[string]matching.BarSnapshot, string, error) {
	day := at.Format(time.DateOnly)
	rows, e := f.db.QueryContext(ctx, `select l.ts_code,p.open,l.up_limit,l.down_limit,
 exists(select 1 from market_ingest.stock_suspension h where h.source=l.source and h.ts_code=l.ts_code and h.trade_date=l.trade_date and h.suspend_type='S' and h.suspend_timing in ('','全天','09:30-15:00'))
 from market_ingest.stock_price_limit l left join market_ingest.daily_price p on p.source=l.source and p.trade_date=l.trade_date and p.dataset='daily' and p.ts_code=l.ts_code and exists(select 1 from market_ingest.batch b where b.source=p.source and b.dataset=p.dataset and b.trade_date=p.trade_date and b.status='complete')
 where l.source='daoshare' and l.trade_date=$1 and split_part(l.ts_code,'.',1)=any($2)
 and (select count(*) from market_ingest.batch where source=l.source and dataset in ('stk_limit','suspend_d') and trade_date=l.trade_date and status='complete')=2`, day, pq.Array(codes))
	if e != nil {
		return nil, "", e
	}
	defer rows.Close()
	out := map[string]matching.BarSnapshot{}
	for rows.Next() {
		var symbol string
		var price sql.NullFloat64
		var up, down float64
		var halt bool
		if e = rows.Scan(&symbol, &price, &up, &down, &halt); e != nil {
			return nil, "", e
		}
		if !halt && (!price.Valid || price.Float64 <= 0) {
			return nil, "", forward.Unavailable
		}
		if !halt && !(up > down && down > 0) {
			return nil, "", forward.Unavailable
		}
		code, _, _ := strings.Cut(symbol, ".")
		out[code] = matching.BarSnapshot{FillTime: at, Open: price.Float64, Halted: halt, LimitUp: price.Float64 >= up, LimitDown: price.Float64 <= down}
	}
	if e = rows.Err(); e != nil {
		return nil, "", e
	}
	return out, fmt.Sprint("open/", day, "/", out), nil
}

// Store.Save commits even a zero-row suspension report as complete.
// The empty batch status indicates an unconfirmed response.
func (f forwardMarket) ready(ctx context.Context, day time.Time) error {
	var ok bool
	err := f.db.QueryRowContext(ctx, `select count(distinct dataset)=3 from market_ingest.batch
 where source='daoshare' and trade_date=$1 and dataset in ('daily','stk_limit','suspend_d') and status='complete'`, day.Format(time.DateOnly)).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return forward.Unavailable
	}
	return nil
}

func (f forwardMarket) benchmark(ctx context.Context, first, day time.Time) (float64, error) {
	var nav float64
	err := f.db.QueryRowContext(ctx, `select p.close/nullif(b.close,0) from market_ingest.daily_price p join market_ingest.daily_price b using(source,dataset,ts_code) where p.source='daoshare' and p.dataset='index_daily' and p.ts_code='000300.SH' and p.trade_date=$1 and b.trade_date=$2`, day.Format(time.DateOnly), first.Format(time.DateOnly)).Scan(&nav)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return nav, err
}

// Keep only the most recent raw window. Reference series are separately
// resolved inside the same transaction and never cached across revisions.
type publishedWindow struct {
	symbols  map[string]string
	first    string
	short    []string
	mu       sync.Mutex
	key      [32]byte
	data     map[string][]marketdata.Bar
	evidence string
}

func (w *publishedWindow) read(ctx context.Context, f forwardMarket, at time.Time, n int) (historyBars, string, error) {
	return w.fetch(ctx, f, at, n, nil)
}

// A non-nil symbol map requests raw finite-window facts. Each adapter
// owns its cache. Never cache the eligibility of a particular account.
func (w *publishedWindow) fetch(ctx context.Context, f forwardMarket, at time.Time, n int, symbols map[string]string) (historyBars, string, error) {
	var batches string
	err := f.db.QueryRowContext(ctx, `with days as (
 select trade_date from market_ingest.session where source='daoshare' and is_open and trade_date<=$1 order by trade_date desc limit $2)
 select coalesce(string_agg(concat_ws('/',d.trade_date,b.dataset,b.status,b.last_success_at),',' order by d.trade_date,b.dataset),'')
 from days d left join market_ingest.batch b on b.trade_date=d.trade_date and b.source='daoshare' and b.dataset in ('daily','suspend_d')`, at.Format(time.DateOnly), n).Scan(&batches)
	if err != nil {
		return nil, "", err
	}
	raw, err := json.Marshal([]any{at.Format(time.DateOnly), n, batches, symbols != nil})
	if err != nil {
		return nil, "", err
	}
	key := sha256.Sum256(raw)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.data == nil || w.key != key {
		data, version, err := f.window(ctx, at, n, symbols)
		if err != nil {
			return nil, "", err
		}
		if symbols != nil {
			w.key, w.evidence, w.data, w.symbols = key, fmt.Sprintf("%s/batches/%x", version, key), data, symbols
			return data, w.evidence, nil
		}
		last := at.Format(time.DateOnly)
		first := last
		var short []string
		for code, bars := range data {
			first = min(first, bars[0].TradeDate.Format(time.DateOnly))
			if bars[len(bars)-1].TradeDate.Format(time.DateOnly) == last {
				if len(bars) == n {
					continue
				}
				short = append(short, code)
			}
			delete(data, code)
		}
		sort.Strings(short)
		w.first, w.short = first, short
		w.key, w.evidence, w.data = key, fmt.Sprintf("%s/batches/%x", version, key), data
	}
	if symbols != nil {
		for code, symbol := range w.symbols {
			symbols[code] = symbol
		}
		return w.data, w.evidence, nil
	}
	// Listing corrections are independent of daily batch revisions. Recheck
	// every excluded current symbol even when the underlying bars are cached.
	if len(w.short) > 0 {
		listing, err := listingCTE(ctx, f.db)
		if err != nil {
			return nil, "", err
		}
		last := at.Format(time.DateOnly)
		var code string
		err = f.db.QueryRowContext(ctx, listing+`
   select c from unnest($1::text[]) c
   where not exists (select 1 from listed where stock_code=c
    and listing_date>$2 and listing_date<=$3)
   order by c limit 1`, pq.Array(w.short), w.first, last).Scan(&code)
		if err == nil {
			return nil, "", forward.MissingInput{Dependency: "窗口行情 " + code + " " + w.first + " 至 " + last}
		}
		if err != sql.ErrNoRows {
			return nil, "", err
		}
	}
	return w.data, w.evidence, nil
}

func (f forwardMarket) cachedBars() func(context.Context, time.Time, int) (map[string][]marketdata.Bar, string, error) {
	var cache publishedWindow
	return func(ctx context.Context, d time.Time, n int) (map[string][]marketdata.Bar, string, error) {
		db, ok := f.db.(*sql.DB)
		if !ok {
			return cache.read(ctx, f, d, n)
		}
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return nil, "", err
		}
		defer tx.Rollback()
		data, source, err := cache.read(ctx, forwardMarket{db: tx}, d, n)
		if err != nil {
			return nil, "", err
		}
		return data, source, tx.Commit()
	}
}
