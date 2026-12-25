package patternstore

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/lib/pq"
)

// The publication vector is read in the same repeatable-read transaction
// as prices. Only a newer complete image can supersede a withdrawal.
type publication struct {
	date                           string
	count                          int
	prices, factors                []int64
	priceBase, factorBase, invalid bool
	withdrawn                      []int64
}

func (s *Snapshot) prepareDao(ctx context.Context) error {
	rows, err := s.Tx.QueryContext(ctx, `
 SELECT b.trade_date::text,b.row_count,coalesce(r.dataset,'daily'),coalesce(r.id,0),coalesce(r.revision_scope,'full'),coalesce(r.withdrawn,true),coalesce(r.row_count,0)
 FROM market_ingest.batch b LEFT JOIN market_ingest.daily_revision r
 ON r.source=b.source AND r.trade_date=b.trade_date AND r.dataset IN ('daily','adj_factor')
 WHERE b.source='daoshare' AND b.dataset='daily' AND b.status='complete'
 ORDER BY b.trade_date DESC,r.visible_at DESC,r.id DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	h := sha256.New()
	for rows.Next() {
		var date, kind, scope string
		var id int64
		var count, n int
		var withdrawn bool
		if err = rows.Scan(&date, &count, &kind, &id, &scope, &withdrawn, &n); err != nil {
			return err
		}
		if len(s.days) == 0 || s.days[len(s.days)-1].date != date {
			s.days = append(s.days, publication{date: date, count: count})
		}
		d := &s.days[len(s.days)-1]
		ids, base := &d.prices, &d.priceBase
		if kind == "adj_factor" {
			ids, base = &d.factors, &d.factorBase
		}
		if *base {
			continue
		}
		fmt.Fprintln(h, date, count, kind, id, scope, withdrawn, n)
		*ids = append(*ids, id)
		if scope == "full" {
			*base = true
			if withdrawn || n <= 0 || kind == "daily" && len(*ids) == 1 && n != count {
				d.invalid = true
			}
		} else if withdrawn {
			d.withdrawn = append(d.withdrawn, id)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = s.Tx.QueryRowContext(ctx, `SELECT trade_date::text FROM market_ingest.batch
 WHERE source='daoshare' AND dataset='daily' AND status='complete' ORDER BY trade_date DESC LIMIT 1`).Scan(&s.Date); err != nil {
		return err
	}
	if len(s.days) == 0 || s.days[0].date != s.Date || !s.days[0].valid() {
		return ErrMissing
	}
	var count int
	if err = s.Tx.QueryRowContext(ctx, `SELECT count(*) FROM market_ingest.daily_price WHERE source='daoshare' AND dataset='daily' AND trade_date=$1`, s.Date).Scan(&count); err != nil {
		return err
	}
	if count != s.days[0].count {
		return ErrMissing
	}
	for _, d := range s.days {
		if len(d.prices) > 1 {
			// A partial price image is usable only after the projection reflects every amended object.
			var mismatch bool
			err = s.Tx.QueryRowContext(ctx, `WITH changes AS (
 SELECT DISTINCT ON (object_code) object_code,payload,revision_id FROM market_ingest.daily_revision_row
 WHERE revision_id=ANY($1::bigint[]) ORDER BY object_code,array_position($1::bigint[],revision_id))
 SELECT EXISTS(SELECT 1 FROM changes c LEFT JOIN market_ingest.daily_price p ON p.source='daoshare'
 AND p.dataset='daily' AND p.trade_date=$2 AND p.ts_code=c.object_code
 WHERE CASE WHEN c.revision_id=ANY($3::bigint[]) THEN p.ts_code IS NOT NULL ELSE p.ts_code IS NULL OR
 (p.open,p.high,p.low,p.close,p.vol) IS DISTINCT FROM
 ((payload->>'open')::numeric,(payload->>'high')::numeric,(payload->>'low')::numeric,(payload->>'close')::numeric,(payload->>'vol')::numeric) END)`, pq.Array(d.prices[:len(d.prices)-1]), d.date, pq.Array(d.withdrawn)).Scan(&mismatch)
			if err != nil {
				return err
			}
			if mismatch {
				return ErrMissing
			}
		}
	}
	s.Batch = fmt.Sprintf("%x", h.Sum(nil))
	return nil
}
func (d publication) valid() bool { return d.priceBase && d.factorBase && !d.invalid && d.count > 0 }

// A compact quote avoids retaining the domain object's strings and pointers
// for every one of the hundreds of thousands of candidate bars.
type Quote struct {
	Day                            time.Time
	Open, High, Low, Close, Factor float64
	Volume                         int64
}

func (c Stock) History() []*marketbar.MarketBar {
	if c.Quotes == nil {
		return c.Bars
	}
	out := make([]*marketbar.MarketBar, len(c.Quotes))
	for i, v := range c.Quotes {
		out[i] = &marketbar.MarketBar{StockCode: c.Code, TradeDate: v.Day, Open: v.Open, High: v.High, Low: v.Low, Close: v.Close, Volume: v.Volume, AdjFactor: v.Factor}
	}
	return out
}

func (s Snapshot) universe(ctx context.Context, end string, codes []string) ([]Stock, error) {
	rows, err := s.Tx.QueryContext(ctx, `SELECT stock_code,coalesce(stock_name,''),coalesce(exchange,'')
 FROM security WHERE market='CN' AND asset_type='STOCK'
 AND ($1::text[] IS NULL OR stock_code=ANY($1))
 AND (listing_date IS NULL OR listing_date<=$2::date)
 AND (delisting_date IS NULL OR delisting_date>$2::date) ORDER BY stock_code`, pq.Array(codes), end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stocks []Stock
	for rows.Next() {
		var st Stock
		var exchange string
		if err = rows.Scan(&st.Code, &st.Name, &exchange); err != nil {
			return nil, err
		}
		switch exchange {
		case "SSE", "SH":
			st.symbol = st.Code + ".SH"
		case "SZSE", "SZ":
			st.symbol = st.Code + ".SZ"
		case "BSE", "BJ":
			st.symbol = st.Code + ".BJ"
		case "":
			// Older securities without exchange metadata use unambiguous A-share prefixes.
			if len(st.Code) == 6 {
				switch st.Code[0] {
				case '6':
					st.symbol = st.Code + ".SH"
				case '0', '3':
					st.symbol = st.Code + ".SZ"
				case '4', '8', '9':
					st.symbol = st.Code + ".BJ"
				}
			}
		}
		stocks = append(stocks, st)
	}
	return stocks, rows.Err()
}

func (s Snapshot) readDao(ctx context.Context, end string, limit int, codes []string, exclude string) ([]Stock, error) {
	stocks, err := s.readWindow(ctx, end, limit, codes, exclude != "")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(stocks, func(st Stock) bool { return st.Code == exclude }), nil
}

// Warm loads the largest selectable public window including MA20 history.
func (s Snapshot) Warm(ctx context.Context) error {
	_, err := s.readWindow(ctx, s.Date, 60+19, nil, true)
	return err
}

func (s Snapshot) readWindow(ctx context.Context, end string, limit int, codes []string, candidates bool) ([]Stock, error) {
	stocks, err := s.universe(ctx, end, codes)
	if err != nil {
		return nil, err
	}
	load := func() ([]Stock, error) { return stocks, s.fill(ctx, stocks, end, limit, candidates) }
	if codes == nil && candidates && s.Cache != nil {
		stocks, err = s.Cache.window(ctx, s.windowKey(stocks, end), limit, load)
	} else {
		stocks, err = load()
	}
	if err != nil {
		return nil, err
	}
	return stocks, nil
}

const quoteSQL = `SELECT p.ts_code,coalesce(p.open,0)::float8,coalesce(p.high,0)::float8,coalesce(p.low,0)::float8,coalesce(p.close,0)::float8,
 round(p.vol*100)::bigint,coalesce(a.factor,0)
 FROM market_ingest.daily_price p LEFT JOIN (`
const factorSQL = `SELECT object_code, (payload->>'adj_factor')::float8 factor
 FROM market_ingest.daily_revision_row WHERE revision_id=$2`
const priceSQL = `) a ON a.object_code=p.ts_code
 WHERE p.source='daoshare' AND p.dataset='daily' AND p.trade_date=$1 AND p.vol>0`

func (s Snapshot) fill(ctx context.Context, stocks []Stock, end string, limit int, candidates bool) error {
	active := make(map[string]int, len(stocks))
	for i, c := range stocks {
		if c.symbol != "" {
			active[c.symbol] = i
		}
	}
	for j := 0; j < len(s.days); j++ {
		d := s.days[j]
		if len(active) == 0 {
			break
		}
		if d.date > end {
			continue
		}
		if !d.valid() {
			// Do not require a revision that predates every remaining security.
			// Any actual trade across the gap still fails closed.
			keys := make([]string, 0, len(active))
			for code := range active {
				keys = append(keys, code)
			}
			var earlier bool
			err := s.Tx.QueryRowContext(ctx, `SELECT EXISTS(
    SELECT FROM unnest($1::text[]) u(code)
    CROSS JOIN LATERAL (SELECT 1 FROM market_ingest.daily_price
     WHERE source='daoshare' AND dataset='daily' AND ts_code=u.code
       AND trade_date <= $2 AND vol>0 LIMIT 1) p)`, pq.Array(keys), d.date).Scan(&earlier)
			if err != nil {
				return err
			}
			if earlier {
				return ErrMissing
			}
			break
		}
		// A symbol-first range scan stops at the requested number of trades
		// or the first listing. Never cross a partial revision or invalid day.
		if (len(active) <= 64 || len(active) >= 512) && len(d.factors) == 1 {
			// Do not read past the requested window when a pool is dense.
			// Extra history is fetched only for symbols that still need it.
			stop := len(s.days)
			if len(active) >= 512 {
				stop = min(stop, j+8)
				for _, i := range active {
					stop = min(stop, j+limit-len(stocks[i].Quotes))
				}
			}
			k := j
			for k < stop && s.days[k].valid() && len(s.days[k].factors) == 1 {
				k++
			}
			started, pending := time.Now(), len(active)
			err := s.loadRange(ctx, s.days[j:k], stocks, active, limit, candidates, end)
			if elapsed := time.Since(started); elapsed > 250*time.Millisecond {
				log.Printf("pattern read offset=%d days=%d pending=%d remaining=%d elapsed=%s", j, k-j, pending, len(active), elapsed)
			}
			if err != nil {
				return err
			}
			j = k - 1
			continue
		}
		date, err := time.Parse(time.DateOnly, d.date)
		if err != nil {
			return err
		}
		if err = s.loadDay(ctx, d, date, stocks, active, limit); err != nil {
			return err
		}
		if candidates && d.date == end {
			for sym, i := range active {
				if len(stocks[i].Quotes) == 0 {
					delete(active, sym)
				}
			}
		}
	}
	for i := range stocks {
		slices.Reverse(stocks[i].Quotes)
	}
	return nil
}
func (s Snapshot) loadDay(ctx context.Context, d publication, date time.Time, stocks []Stock, active map[string]int, limit int) error {
	factors := factorSQL
	args := []any{d.date, d.factors[0]}
	if len(d.factors) > 1 {
		args[1] = pq.Array(d.factors)
		args = append(args, pq.Array(d.withdrawn))
		factors = `SELECT DISTINCT ON(object_code) object_code,CASE WHEN revision_id=ANY($3::bigint[]) THEN NULL ELSE (payload->>'adj_factor')::float8 END factor
 FROM market_ingest.daily_revision_row WHERE revision_id=ANY($2::bigint[]) `
	}
	suffix := ""
	if len(active) < 512 {
		keys := make([]string, 0, len(active))
		for sym := range active {
			keys = append(keys, sym)
		}
		args = append(args, pq.Array(keys))
		factors += fmt.Sprintf(" AND object_code=ANY($%d::text[])", len(args))
		suffix = fmt.Sprintf(" AND p.ts_code=ANY($%d::text[])", len(args))
	}
	if len(d.factors) > 1 {
		factors += " ORDER BY object_code,array_position($2::bigint[],revision_id)"
	}
	rows, err := s.Tx.QueryContext(ctx, quoteSQL+factors+priceSQL+suffix, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sym string
		q := Quote{Day: date}
		if err = rows.Scan(&sym, &q.Open, &q.High, &q.Low, &q.Close, &q.Volume, &q.Factor); err != nil {
			return err
		}
		i, ok := active[sym]
		if !ok {
			continue
		}
		c := &stocks[i]
		if c.Quotes == nil {
			c.Quotes = make([]Quote, 0, limit)
		}
		if len(c.Quotes) > 0 && c.Quotes[len(c.Quotes)-1].Day == date {
			return ErrMissing
		}
		c.Quotes = append(c.Quotes, q)
		if len(c.Quotes) == limit {
			delete(active, sym)
		}
	}
	return rows.Err()
}

// The day and revision arrays are zipped. A separate join on date and symbol
// would allow a correction from a different session to leak into this window.
func (s Snapshot) loadRange(ctx context.Context, days []publication, stocks []Stock, active map[string]int, limit int, candidates bool, end string) error {
	dates := make([]string, len(days))
	ids := make([]int64, len(days))
	for i, d := range days {
		dates[i] = d.date
		ids[i] = d.factors[0]
	}
	const fields = `select p.ts_code,p.trade_date,
 coalesce(p.open,0)::float8,coalesce(p.high,0)::float8,coalesce(p.low,0)::float8,coalesce(p.close,0)::float8,
 round(p.vol*100)::bigint,`
	args := []any{pq.Array(dates), pq.Array(ids)}
	query := fields + `coalesce(p.factor,0)
 from unnest($1::date[],$2::bigint[]) d(day,id)
 cross join lateral (
  select price.ts_code,price.trade_date,price.open,price.high,price.low,price.close,price.vol,
         (rev.payload->>'adj_factor')::float8 factor
  from market_ingest.daily_price price left join
    (select object_code,payload from market_ingest.daily_revision_row where revision_id=d.id offset 0) rev
    on rev.object_code=price.ts_code
  where price.source='daoshare' and price.dataset='daily' and price.trade_date=d.day and price.vol>0
  offset 0
 ) p order by p.trade_date desc`
	if len(active) <= 64 {
		keys := make([]string, 0, len(active))
		needed := make([]int64, 0, len(active))
		for k, i := range active {
			keys = append(keys, k)
			needed = append(needed, int64(limit-len(stocks[i].Quotes)))
		}
		args = append(args, pq.Array(keys), dates[len(dates)-1], dates[0], pq.Array(needed))
		query = fields + `coalesce((f.payload->>'adj_factor')::float8,0)
 from unnest($3::text[],$6::bigint[]) as u(code,needed)
 cross join lateral (
   select trade_date,ts_code,open,high,low,close,vol,
          ($2::bigint[])[array_position($1::date[],trade_date)] as factor_id
   from market_ingest.daily_price
   where source='daoshare' and dataset='daily' and ts_code=u.code
     and trade_date between $4 and $5 and vol>0
     and array_position($1::date[],trade_date) is not null
   order by trade_date desc limit u.needed
 ) p
 left join lateral (select payload from market_ingest.daily_revision_row
 where revision_id=p.factor_id and object_code=p.ts_code offset 0) f on true
 order by p.trade_date desc`
	}
	rows, err := s.Tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sym string
		var q Quote
		if err = rows.Scan(&sym, &q.Day, &q.Open, &q.High, &q.Low, &q.Close, &q.Volume, &q.Factor); err != nil {
			return err
		}
		i, ok := active[sym]
		if !ok {
			continue
		}
		c := &stocks[i]
		if candidates && len(c.Quotes) == 0 && Day(q.Day) != end {
			delete(active, sym)
			continue
		}
		if len(c.Quotes) > 0 && Day(c.Quotes[len(c.Quotes)-1].Day) == Day(q.Day) {
			return ErrMissing
		}
		if c.Quotes == nil {
			c.Quotes = make([]Quote, 0, limit)
		}
		c.Quotes = append(c.Quotes, q)
		if len(c.Quotes) == limit {
			delete(active, sym)
		}
	}
	if candidates {
		for k, i := range active {
			if len(stocks[i].Quotes) == 0 {
				delete(active, k)
			}
		}
	}
	return rows.Err()
}
