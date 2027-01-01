package svc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"hash"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	fw "github.com/agoXQ/QuantLab/app/backtest/domain/forwardwindow"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// A history executor lives only inside a repeatable-read close. Re-read the
// same snapshot for subsequent rules rather than retaining the market in RAM.
type historyExecutor struct {
	boundaryClose                map[string]float64
	tx                           *sql.Tx
	base                         executor.StrategyExecutor
	codes                        []string
	dates                        []time.Time
	offsets                      map[string]int
	current                      map[string][]marketdata.Bar
	stops                        map[string]map[time.Time]bool
	first, last, version, digest string
	amount, checked              bool
}

// A finite rule needs N sessions, not an IPO prefix. Exclude only securities
// proved to be too new. A gap within an eligible history fails the entire close.
func eligibleWindow(ctx context.Context, tx *sql.Tx, current historyBars, last string, n int) (historyBars, error) {
	listing, err := listingCTE(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, listing+`
 select stock_code from listed where listing_date > (select trade_date from trading_calendar
 where is_open and trade_date<=$1 order by trade_date desc offset $2 limit 1)`, last, n-1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := maps.Clone(current)
	for rows.Next() {
		var c string
		if err = rows.Scan(&c); err != nil {
			return nil, err
		}
		delete(out, c)
	}
	return out, rows.Err()
}

func newHistoryExecutor(ctx context.Context, tx *sql.Tx, j *job.BacktestJob, base executor.StrategyExecutor, current historyBars) (*historyExecutor, error) {
	return buildHistory(ctx, tx, j, base, current, nil, nil, j.Config.LookbackBars)
}

func buildHistory(ctx context.Context, tx *sql.Tx, j *job.BacktestJob, base executor.StrategyExecutor, current historyBars, facts map[string]*fw.Facts, extra map[string]int, required int) (*historyExecutor, error) {
	last := j.Range.End.Format(time.DateOnly)
	if len(current) == 0 || len(j.Universe) != len(current) {
		return nil, forward.Unavailable
	}
	h := &historyExecutor{
		tx: tx, base: base, current: current, codes: slices.Clone(j.Universe),
		first: last, last: last, version: j.DataVersion, amount: j.Config.RequiresAmount,
		offsets: map[string]int{}, stops: map[string]map[time.Time]bool{},
	}
	var starts map[string]string
	if j.Execution.History {
		data := j.Config.ReplayData
		if data == nil || len(data.HistoryStart) != len(current) {
			return nil, forward.Unavailable
		}
		starts = data.HistoryStart
		for _, d := range starts {
			h.first = min(h.first, d)
		}
	} else {
		err := tx.QueryRowContext(ctx, `select to_char(trade_date,'YYYY-MM-DD') from trading_calendar
 where is_open and trade_date<=$1 order by trade_date desc offset $2 limit 1`, last, j.Config.LookbackBars-1).Scan(&h.first)
		if err == sql.ErrNoRows {
			return nil, forward.MissingInput{Dependency: "预热交易日历"}
		}
		if err != nil {
			return nil, err
		}
	}
	var dates pq.StringArray
	var dense bool
	err := tx.QueryRowContext(ctx, `select array_agg(to_char(trade_date,'YYYY-MM-DD') order by trade_date) filter(where is_open),
 count(distinct trade_date)=$2::date-$1::date+1 from trading_calendar where trade_date between $1 and $2`, h.first, last).Scan(&dates, &dense)
	if err != nil {
		return nil, err
	}
	if !dense {
		dense, err = market.VerifySparseCalendar(ctx, tx, h.first, last)
		if err != nil {
			return nil, err
		}
	}
	if !dense || len(dates) != j.Config.LookbackBars || len(dates) == 0 || dates[len(dates)-1] != last {
		return nil, forward.MissingInput{Dependency: "上市历史交易日历"}
	}
	pos := map[string]int{}
	for i, d := range dates {
		if i > 0 && dates[i-1] >= d {
			return nil, forward.Unavailable
		}
		day, err := time.Parse(time.DateOnly, d)
		if err != nil {
			return nil, err
		}
		h.dates = append(h.dates, day)
		pos[d] = i
	}
	for _, code := range h.codes {
		start := h.first
		if starts != nil {
			start = starts[code]
		}
		i, ok := pos[start]
		if facts != nil {
			i = len(dates) - required - extra[code]
			if i < 0 || i >= len(dates) {
				return nil, forward.Unavailable
			}
			facts[code].First = dates[i]
		}
		if !ok || facts == nil && len(current[code]) == 0 {
			return nil, forward.Unavailable
		}
		h.offsets[code] = i
	}
	// A missing bar may be bridged only by confirmed full-day suspension
	// evidence. A partial session or an uncommitted report is not a halt.
	rows, err := tx.QueryContext(ctx, `select x.ts_code,x.trade_date from market_ingest.stock_suspension x
 join market_ingest.batch b on b.source=x.source and b.trade_date=x.trade_date and b.dataset='suspend_d' and b.status='complete'
 left join security s on x.ts_code=s.stock_code||case s.exchange when 'SSE' then '.SH' when 'SZSE' then '.SZ' when 'BSE' then '.BJ' end
 where ($3 or s.stock_code is not null) and x.source='daoshare' and x.suspend_type='S' and x.suspend_timing in ('','全天','09:30-15:00') and x.trade_date between $1 and $2
 and not exists(select 1 from market_ingest.daily_price p where p.source=x.source and p.dataset='daily'
 and p.ts_code=x.ts_code and p.trade_date=x.trade_date)`, h.first, last, facts != nil)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		var d time.Time
		if err = rows.Scan(&c, &d); err != nil {
			return nil, err
		}
		symbol := c
		c, _, _ = strings.Cut(symbol, ".")
		if facts != nil && (facts[c] == nil || facts[c].Symbol != symbol) {
			continue
		}
		if h.stops[c] == nil {
			h.stops[c] = map[time.Time]bool{}
		}
		h.stops[c][historyDate(d)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !j.Execution.History {
		if err := h.loadBoundaryCloses(ctx, facts); err != nil {
			return nil, err
		}
	}
	return h, nil
}

// A finite window can start during a suspension. Resolve only the
// valuation anchor, never expose earlier sessions to the formula.
func (h *historyExecutor) loadBoundaryCloses(ctx context.Context, facts map[string]*fw.Facts) error {
	var codes []string
	for _, code := range h.codes {
		if h.stops[code][h.dates[h.offsets[code]]] {
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	args := []any{pq.Array(codes), h.version, h.first}
	var listing string
	if facts == nil {
		cte, err := listingCTE(ctx, h.tx)
		if err != nil {
			return err
		}
		listing = cte + `, anchors as (select stock_code,listing_date,$3::date start_day,
 stock_code||case exchange when 'SSE' then '.SH' when 'SZSE' then '.SZ' when 'BSE' then '.BJ' end symbol
 from listed where stock_code=any($1)) `
	} else {
		var symbols, listed, starts []string
		for _, c := range codes {
			symbols = append(symbols, facts[c].Symbol)
			listed = append(listed, facts[c].Listed)
			starts = append(starts, facts[c].First)
		}
		listing = "with anchors as (select stock_code,symbol,nullif(listed,'')::date listing_date,start_day from unnest($1::text[],$4::text[],$5::text[],$6::date[]) s(stock_code,symbol,listed,start_day)) "
		args = append(args, pq.Array(symbols), pq.Array(listed), pq.Array(starts))
	}
	query := listing + `
 select s.stock_code,p.trade_date,p.close_price
 from anchors s cross join lateral (
  select trade_date,close_price,volume from market_bar
  where stock_code=s.stock_code and period='day' and data_version=$2
   and trade_date>=s.listing_date and trade_date<s.start_day
  order by trade_date desc limit 1
 ) p join trading_calendar cal on cal.trade_date=p.trade_date and cal.is_open
 where s.start_day >= $3::date and p.close_price>0 and p.volume>=0
 and not exists (
  select 1 from trading_calendar c where c.is_open and c.trade_date>p.trade_date and c.trade_date<s.start_day
  and not exists (
   select 1 from market_ingest.stock_suspension x
   join market_ingest.batch b on b.trade_date=x.trade_date and b.source=x.source and b.dataset='suspend_d' and b.status='complete'
   where x.trade_date=c.trade_date and x.source='daoshare' and x.suspend_type='S'
   and x.suspend_timing in ('','全天','09:30-15:00')
   and x.ts_code=s.symbol
   and not exists(select 1 from market_ingest.daily_price d where d.source=x.source and d.dataset='daily' and d.ts_code=x.ts_code and d.trade_date=x.trade_date)
  )
 )`
	rows, err := h.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	first := h.first
	h.boundaryClose = make(map[string]float64, len(codes))
	for rows.Next() {
		var code string
		var d time.Time
		var px float64
		if err := rows.Scan(&code, &d, &px); err != nil {
			return err
		}
		if math.IsNaN(px) || math.IsInf(px, 0) {
			return historyGap(code, d)
		}
		first = min(first, d.Format(time.DateOnly))
		h.boundaryClose[code] = px
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if first == h.first {
		return nil
	}
	var complete bool
	err = h.tx.QueryRowContext(ctx, `select count(distinct trade_date)=$2::date-$1::date+1 from trading_calendar where trade_date between $1 and $2`, first, h.first).Scan(&complete)
	if err == nil && !complete {
		complete, err = market.VerifySparseCalendar(ctx, h.tx, first, h.first)
	}
	if err != nil {
		return err
	}
	if !complete {
		return forward.MissingInput{Dependency: "停牌前收交易日历"}
	}
	return nil
}

func historyDate(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
}

type historyBars = map[string][]marketdata.Bar

func (h *historyExecutor) load(ctx context.Context, codes []string) (historyBars, error) {
	return h.scan(ctx, codes, nil)
}
func (h *historyExecutor) scan(ctx context.Context, codes []string, audit map[string]*fw.Facts) (historyBars, error) {
	out := make(historyBars, len(codes))
	for _, c := range codes {
		out[c] = make([]marketdata.Bar, len(h.dates)-h.offsets[c])
	}
	rows, err := h.tx.QueryContext(ctx, `select stock_code,trade_date,open_price,high_price,low_price,close_price,volume,amount
 from market_bar where stock_code=any($1) and period='day' and data_version=$2 and trade_date between $3 and $4 order by stock_code,trade_date`, pq.Array(codes), h.version, h.first, h.last)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b marketdata.Bar
		var amount sql.NullFloat64
		if err = rows.Scan(&b.StockCode, &b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &amount); err != nil {
			return nil, err
		}
		b.TradeDate = historyDate(b.TradeDate)
		// The batch starts at the earliest IPO across the pool. Rows
		// belonging to a previous listing of this symbol are out of scope.
		if audit != nil && audit[b.StockCode].Listed > audit[b.StockCode].First {
			continue
		}
		if b.TradeDate.Before(h.dates[h.offsets[b.StockCode]]) {
			continue
		}
		bars := out[b.StockCode]
		i, ok := slices.BinarySearchFunc(h.dates[h.offsets[b.StockCode]:], b.TradeDate, time.Time.Compare)
		validOHLC := b.Low > 0 && b.Open > 0 && b.Close > 0 && b.High >= b.Low
		validAmount := (!h.amount || amount.Valid) && amount.Float64 >= 0
		if !ok || !bars[i].TradeDate.IsZero() || !validOHLC || b.Volume < 0 || !validAmount ||
			math.IsInf(b.Open+b.Close+b.High+b.Low+amount.Float64, 0) {
			return nil, historyGap(b.StockCode, b.TradeDate)
		}
		b.Amount = amount.Float64
		b.Halted = b.Volume == 0
		if !b.Halted && h.stops[b.StockCode][b.TradeDate] {
			return nil, historyGap(b.StockCode, b.TradeDate)
		}
		bars[i] = b
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, c := range codes {
		bars := out[c]
		if audit != nil {
			f := audit[c]
			if f.Listed > f.First {
				continue
			}
			f.Missing = nil
		}
		for i := range bars {
			d := h.dates[h.offsets[c]+i]
			if bars[i].TradeDate.IsZero() {
				if !h.stops[c][d] {
					if audit != nil {
						audit[c].Missing = append(audit[c].Missing, d.Format(time.DateOnly))
						continue
					}
					return nil, historyGap(c, d)
				}
				px := h.boundaryClose[c]
				if i > 0 {
					// A preceding hole already disqualifies this stock. Do not
					// invent a valuation across it or report the halt as a gap.
					if audit != nil && bars[i-1].TradeDate.IsZero() && len(audit[c].Missing) > 0 {
						continue
					}
					px = bars[i-1].Close
				}
				if px <= 0 {
					return nil, historyGap(c, d)
				}
				bars[i] = marketdata.Bar{StockCode: c, TradeDate: d, Open: px, High: px, Low: px, Close: px, Halted: true}
			}
			if i > 0 {
				bars[i].PreClose = bars[i-1].Close
			}
		}
		if audit != nil {
			if len(h.current[c]) == 0 {
				if !bars[len(bars)-1].TradeDate.IsZero() {
					audit[c].Missing = append(audit[c].Missing, h.last)
				}
				continue
			}
			if bars[len(bars)-1].TradeDate.IsZero() {
				continue
			}
		}
		now := h.current[c][len(h.current[c])-1]
		last := bars[len(bars)-1]
		if last.Close != now.Close || last.Halted != now.Halted {
			return nil, historyGap(c, last.TradeDate)
		}
	}
	return out, nil
}

func historyGap(code string, d time.Time) error {
	return forward.MissingInput{Dependency: "上市历史行情 " + code + " " + d.Format(time.DateOnly)}
}

func stampBars(sum hash.Hash, c string, bars []marketdata.Bar) {
	fmt.Fprintf(sum, "%s/%d/", c, len(bars))
	var buf [56]byte
	for _, b := range bars {
		for i, v := range [...]uint64{uint64(b.TradeDate.Unix()), math.Float64bits(b.Open), math.Float64bits(b.High), math.Float64bits(b.Low), math.Float64bits(b.Close), uint64(b.Volume), math.Float64bits(b.Amount)} {
			binary.LittleEndian.PutUint64(buf[i*8:], v)
		}
		sum.Write(buf[:])
	}
}

func (h *historyExecutor) walk(ctx context.Context, visit func([]string, historyBars) error) error {
	sum := sha256.New()
	// Bound both the names and rows in flight. Never shorten a security's prefix.
	width := min(64, max(1, 100000/len(h.dates)))
	for codes := range slices.Chunk(h.codes, width) {
		if err := ctx.Err(); err != nil {
			return err
		}
		bars, err := h.load(ctx, codes)
		if err != nil {
			return err
		}
		if !h.checked {
			for _, c := range codes {
				stampBars(sum, c, bars[c])
			}
		}
		if visit != nil {
			if err = visit(codes, bars); err != nil {
				return err
			}
		}
	}
	if !h.checked {
		h.digest = fmt.Sprintf("%x", sum.Sum(nil))
		h.checked = true
	}
	return nil
}

func (h *historyExecutor) Execute(ctx context.Context, r executor.Request) (*executor.Result, error) {
	active := make(map[string]bool, len(r.Universe))
	for _, c := range r.Universe {
		active[c] = true
	}
	var sections evaluator.SectionBatches
	var out executor.Result
	pass := func() error {
		return h.walk(ctx, func(codes []string, bars historyBars) error {
			part := r
			part.Universe = nil
			for _, c := range codes {
				if active[c] {
					part.Universe = append(part.Universe, c)
				}
			}
			if len(part.Universe) == 0 {
				return nil
			}
			part.Bars = bars
			part.RuntimeCache = make(map[string]any)
			// FILTER cursors own input and output series, so use a fresh cache per batch.
			local := replaydata.With(sections.Context(ctx), replaydata.Get(ctx))
			res, err := h.base.Execute(local, part)
			if err != nil {
				return err
			}
			if res != nil {
				out.Signals = append(out.Signals, res.Signals...)
			}
			return nil
		})
	}
	if err := pass(); err != nil {
		return nil, err
	}
	if sections.Reduce(ctx) {
		out.Signals = nil
		if err := pass(); err != nil {
			return nil, err
		}
	}
	return &out, nil
}
