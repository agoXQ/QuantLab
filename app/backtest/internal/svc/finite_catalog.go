package svc

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	fw "github.com/agoXQ/QuantLab/app/backtest/domain/forwardwindow"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
)

// Select the publication before checking its scope: a withdrawal must
// never reveal a previous catalogue. The master can attest a listed stock
// independently but must not override conflicting dated evidence.
const finiteListingsSQL = `
with chosen as (
 select id,withdrawn,revision_scope from market_ingest.daily_revision
 where source='daoshare' and dataset='stock_basic' and id<=$1 and trade_date<=$2
 and visible_at < (($2::date+1)::timestamp at time zone 'Asia/Shanghai')
 order by trade_date desc,visible_at desc,id desc limit 1
), dated as (
 select c.id,r.object_code,split_part(r.object_code,'.',1) code,
 r.payload->>'exchange' venue, nullif(r.payload->>'list_date','')::date listed,
 nullif(r.payload->>'delist_date','')::date retired,r.payload->>'list_status' status
 from chosen c join market_ingest.daily_revision_row r on r.revision_id=c.id
 where not c.withdrawn and c.revision_scope='full'
), master as (
 select stock_code,exchange,listing_date,delisting_date from security where asset_type='STOCK'
)
select coalesce(m.stock_code,d.code), coalesce(m.exchange,''),coalesce(m.listing_date::text,''),coalesce(m.delisting_date::text,''),
 coalesce(d.object_code,''),coalesce(d.venue,''),coalesce(d.listed::text,''),coalesce(d.retired::text,''),coalesce(d.status,''),coalesce((select id from chosen),0)
 from master m full join dated d on m.stock_code=d.code
`

func marketSuffix(venue string) string {
	switch venue {
	case "SSE", "SH":
		return "SH"
	case "SZSE", "SZ":
		return "SZ"
	case "BSE", "BJ":
		return "BJ"
	}
	return ""
}

type finiteStock struct {
	symbol, listed    string
	conflict, retired bool
}

func finiteListings(ctx context.Context, tx *sql.Tx, frontier int64, day string, observed map[string]string) (map[string]finiteStock, int64, error) {
	rows, err := tx.QueryContext(ctx, finiteListingsSQL, frontier, day)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := map[string]finiteStock{}
	var rev int64
	for rows.Next() {
		var c, exchange, first, last, symbol, venue, listed, retired, status string
		if err := rows.Scan(&c, &exchange, &first, &last, &symbol, &venue, &listed, &retired, &status, &rev); err != nil {
			return nil, 0, err
		}
		if len(c) != 6 {
			continue
		}
		if retired != "" && retired <= day || symbol == "" && last != "" && last <= day {
			if _, ok := out[c]; !ok {
				out[c] = finiteStock{retired: true}
			}
			continue
		}
		if symbol != "" && listed > day && observed[c] == "" {
			continue
		}
		if symbol == "" && first > day && observed[c] == "" {
			continue
		}
		if symbol == "" && observed[c] == "" && (first == "" || exchange == "") {
			continue
		}
		suffix := marketSuffix(exchange)
		conflict := exchange != "" && suffix == ""
		if symbol != "" {
			_, ext, ok := strings.Cut(symbol, ".")
			conflict = conflict || !ok || marketSuffix(ext) != ext || ext == "" || suffix != "" && suffix != ext ||
				venue != "" && marketSuffix(venue) != ext || first != "" && listed != "" && first != listed ||
				last != "" && retired != "" && last != retired || last != "" && last <= day ||
				(status != "" && status != "L" && status != "P")
			if listed != "" {
				first = listed
			}
		} else if suffix != "" {
			symbol = c + "." + suffix
		}
		if prior, ok := out[c]; ok && !prior.retired {
			conflict = true
		}
		if code := observed[c]; code != "" && code != symbol {
			conflict = true
		}
		out[c] = finiteStock{symbol: symbol, listed: first, conflict: conflict}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for c, symbol := range observed {
		if _, ok := out[c]; !ok {
			out[c] = finiteStock{symbol: symbol, conflict: true}
		}
	}
	return out, rev, nil
}

func finiteDates(ctx context.Context, tx *sql.Tx, day string, n int, batched bool) ([]time.Time, error) {
	q := "select trade_date from market_ingest.session where source='daoshare' and is_open and trade_date<=$1 order by trade_date desc limit $2"
	if batched {
		q = "select trade_date from trading_calendar where is_open and trade_date<=$1 order by trade_date desc limit $2"
	}
	rows, err := tx.QueryContext(ctx, q, day, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var dates []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		if len(dates) > 0 && !historyDate(d).Before(dates[len(dates)-1]) {
			return nil, forward.Unavailable
		}
		dates = append(dates, historyDate(d))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if n <= 0 || len(dates) != n || dates[0].Format(time.DateOnly) != day {
		return nil, forward.MissingInput{Dependency: "预热交易日历"}
	}
	for i, j := 0, len(dates)-1; i < j; i, j = i+1, j-1 {
		dates[i], dates[j] = dates[j], dates[i]
	}
	return dates, nil
}

// A missing short-window session must not move the start back a day.
// Published calendars may be sparse historically; compare only their overlap.
func verifyWindowDays(ctx context.Context, tx *sql.Tx, first, day string, batched bool) error {
	var ok, dense bool
	err := tx.QueryRowContext(ctx, `
 with sessions as (select trade_date,is_open from market_ingest.session where source='daoshare' and trade_date between $1 and $2),
 actual as (select trade_date,is_open from trading_calendar where trade_date between $1 and $2)
 select not exists(select from sessions s full join actual a using(trade_date)
 where (s.trade_date is not null and a.trade_date is not null and s.is_open<>a.is_open)
 or (a.is_open and s.trade_date is null and (not $3 or a.trade_date >= (select min(trade_date) from sessions)))
 or (s.is_open and a.trade_date is null)),
 (select count(distinct trade_date) from actual) = $2::date-$1::date+1`, first, day, batched).Scan(&ok, &dense)
	if err != nil {
		return err
	}
	// Long windows also validate the extended FILTER prefix in buildHistory.
	if ok && !dense && !batched {
		ok, err = market.VerifySparseCalendar(ctx, tx, first, day)
		if err != nil {
			return err
		}
	}
	if !ok {
		return forward.MissingInput{Dependency: "预热交易日历"}
	}
	return nil
}

// The ordinary reader can synthesize a halt only if there is a previous
// close. Check the entire suspension chain, including the portion outside
// the requested window. A partial report is never proof of a full halt.
func verifyHalts(ctx context.Context, tx *sql.Tx, first, day string, facts map[string]*fw.Facts, short bool) error {
	rows, err := tx.QueryContext(ctx, `
 select x.ts_code,x.trade_date,b.status='complete',p.trade_date is not null,
 prior.trade_date,prior.close,
 not exists(select 1 from trading_calendar d where d.is_open and d.trade_date>prior.trade_date and d.trade_date<x.trade_date
 and not exists(select 1 from market_ingest.stock_suspension z join market_ingest.batch v
 on v.source=z.source and v.trade_date=z.trade_date and v.dataset='suspend_d' and v.status='complete'
 where z.source=x.source and z.ts_code=x.ts_code and z.trade_date=d.trade_date and z.suspend_type='S'
 and z.suspend_timing in ('','全天','09:30-15:00')))
 from market_ingest.stock_suspension x
 left join market_ingest.batch b on b.source=x.source and b.trade_date=x.trade_date and b.dataset='suspend_d'
 left join market_ingest.daily_price p on p.source=x.source and p.dataset='daily' and p.trade_date=x.trade_date and p.ts_code=x.ts_code
 left join lateral (select trade_date,close from market_ingest.daily_price q where q.source=x.source and q.dataset='daily'
 and q.ts_code=x.ts_code and q.trade_date<x.trade_date and $3 order by trade_date desc limit 1) prior on true
 where x.source='daoshare' and x.trade_date between $1 and $2 and x.suspend_type='S'
 and x.suspend_timing in ('','全天','09:30-15:00')`, first, day, short)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var symbol string
		var date time.Time
		var complete sql.NullBool
		var traded, chain bool
		var prior sql.NullTime
		var price sql.NullFloat64
		if err := rows.Scan(&symbol, &date, &complete, &traded, &prior, &price, &chain); err != nil {
			return err
		}
		c, _, _ := strings.Cut(symbol, ".")
		f := facts[c]
		if f == nil || date.Format(time.DateOnly) < f.First || f.Listed > f.First {
			continue
		}
		// A gap inside this window already requires exclusion or a wait.
		// Never use the synthetic price across that gap, and never excuse
		// a broken boundary anchor or contradictory suspension evidence.
		broken := short && !chain
		if broken && prior.Valid {
			for _, gap := range f.Missing {
				if gap > prior.Time.Format(time.DateOnly) && gap < date.Format(time.DateOnly) {
					broken = false
					break
				}
			}
		}
		if symbol != f.Symbol || !complete.Bool || traded || short && (!prior.Valid || prior.Time.Format(time.DateOnly) < f.Listed || broken || !(price.Float64 > 0)) {
			return forward.MissingInput{Dependency: "停牌证据或估值前收"}
		}
	}
	return rows.Err()
}
