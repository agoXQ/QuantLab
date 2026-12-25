package svc

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"

	"github.com/agoXQ/QuantLab/app/formula/research"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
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
	f := &forward.Service{AnalysisVersion: research.Version, DB: sc.DB, Resolver: sc.StrategyResolver, Days: source.days, PublishedDays: source.loadDays, Runtime: forward.Runtime{Matcher: m, Executor: sc.Executor, Bars: source.cachedBars(), Opening: source.open, Ready: source.ready, Benchmark: source.benchmark}}
	if versions != nil {
		f.Revision = versions.LatestIndicatorRevision
	}
	f.Prepare = func(ctx context.Context, j *backtestjob.BacktestJob) error {
		if formulaprofile.StoredSource(j.FormulaProfile) != formulaprofile.TDXDailyV1 {
			return forward.Invalid
		}
		r, why := PrepareResearch(ctx, j, "none")
		if why != "" || len(r.References) > 0 {
			return forward.Invalid
		}
		for _, field := range r.Fields {
			switch strings.ToLower(field) {
			case "open", "high", "low", "close", "vol", "volume", "amount", "pre_close":
			default:
				return forward.Invalid
			}
		}
		return nil
	}
	sc.Forward = f
	if os.Getenv("FORWARD_WORKER_ENABLED") == "true" {
		ctx, cancel := context.WithCancel(context.Background())
		sc.forwardCancel = cancel
		sc.forwardDone = make(chan struct{})
		go func() { defer close(sc.forwardDone); f.Run(ctx) }()
	}
}

type forwardMarket struct {
	db *sql.DB
}

func (f forwardMarket) days(ctx context.Context, start time.Time) ([]time.Time, error) {
	days, _, e := f.loadDays(ctx, start)
	return days, e
}
func (f forwardMarket) loadDays(ctx context.Context, start time.Time) ([]time.Time, bool, error) {
	rows, e := f.db.QueryContext(ctx, "select trade_date,is_open from market_ingest.session where source='daoshare' and trade_date>=$1 order by trade_date limit 45", start.Format(time.DateOnly))
	if e != nil {
		return nil, false, e
	}
	defer rows.Close()
	var days []time.Time
	for rows.Next() {
		var d time.Time
		var open bool
		if e = rows.Scan(&d, &open); e != nil {
			return nil, false, e
		}
		if d.Format(time.DateOnly) != start.Format(time.DateOnly) {
			return nil, false, forward.Unavailable
		}
		if open {
			days = append(days, d)
			if len(days) == 3 {
				break
			}
		}
		start = start.AddDate(0, 0, 1)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	published := len(days) == 3
	if !published {
		// Only extend the tail. Missing rows inside the published range fail above.
		var latest sql.NullTime
		if e = f.db.QueryRowContext(ctx, "select max(trade_date) from market_ingest.session where source='daoshare'").Scan(&latest); e != nil {
			return nil, false, e
		}
		if !latest.Valid || latest.Time.Format(time.DateOnly) >= start.Format(time.DateOnly) {
			return nil, false, forward.Unavailable
		}
		for len(days) < 3 && start.Year() == 2026 {
			if announcedOpen2026(start) {
				days = append(days, start)
			}
			start = start.AddDate(0, 0, 1)
		}
	}
	return days, published, nil
}

// SSE annual closures, https://www.sse.com.cn/disclosure/dealinstruc/closed/c/c_20251222_10802510.shtml
// Planning only. Never fabricate bars, bridge gaps or extrapolate into another year.
func announcedOpen2026(day time.Time) bool {
	if day.Year() != 2026 || day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		return false
	}
	md := int(day.Month())*100 + day.Day()
	for _, closed := range [][2]int{{101, 103}, {215, 223}, {404, 406}, {501, 505}, {619, 621}, {925, 927}, {1001, 1007}} {
		if md >= closed[0] && md <= closed[1] {
			return false
		}
	}
	return true
}

// Only complete published daily batches enter the warm-up window. Restrict the
// projection to OHLCVA so intraday processing cannot see later daily fields.
func (f forwardMarket) bars(ctx context.Context, at time.Time, n int) (map[string][]marketdata.Bar, string, error) {
	rows, e := f.db.QueryContext(ctx, `with sessions as (select trade_date from market_ingest.session where source='daoshare' and is_open and trade_date<=$1 order by trade_date desc limit $2)
 select p.trade_date,split_part(p.ts_code,'.',1),p.open,p.high,p.low,p.close,p.pre_close,p.vol,p.amount,b.last_success_at,false
 from sessions s join market_ingest.batch b on b.trade_date=s.trade_date and b.dataset='daily' and b.source='daoshare' and b.status='complete'
 join market_ingest.daily_price p on p.source=b.source and p.dataset=b.dataset and p.trade_date=s.trade_date
 union all
 select distinct h.trade_date,split_part(h.ts_code,'.',1),prior.close,prior.close,prior.close,prior.close,prior.close,0,0,b.last_success_at,true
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
		if seen.After(version) {
			version = seen
		}
		days[b.TradeDate.Format(time.DateOnly)] = true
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
	for c, b := range data {
		if len(b) != n {
			delete(data, c)
		}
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

// A worker shares the most recent complete window across accounts with the
// same horizon. Its consumers only read the returned bars.
func (f forwardMarket) cachedBars() func(context.Context, time.Time, int) (map[string][]marketdata.Bar, string, error) {
	var mu sync.Mutex
	var when time.Time
	var horizon int
	var rows map[string][]marketdata.Bar
	var version string
	return func(ctx context.Context, d time.Time, n int) (map[string][]marketdata.Bar, string, error) {
		mu.Lock()
		defer mu.Unlock()
		if when.Equal(d) && n == horizon && rows != nil {
			return rows, version, nil
		}
		bars, source, err := f.bars(ctx, d, n)
		if err == nil && len(bars) > 0 {
			when, horizon, rows, version = d, n, bars, source
		}
		return bars, source, err
	}
}
