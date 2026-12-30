package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"time"
)

// publishArchive reads source evidence in one statement. Only immutable
// projections, never the mutable archive view, enter replay.
func publishArchive(ctx context.Context, db *sql.DB, store *ingest.Store, start, end time.Time) error {
	rs, e := db.QueryContext(ctx, `with sessions as materialized (
 select trade_date from trading_calendar where is_open and trade_date between $1 and $2
 ), latest as (
 select distinct on (trade_date) trade_date,id,withdrawn,revision_scope
 from market_ingest.daily_revision where source='daoshare' and dataset='index_daily'
 and trade_date between $1 and $2 order by trade_date,id desc
 ), feed as (
 select trade_date,object_code,payload->>'close' price from latest join market_ingest.daily_revision_row on revision_id=id
 where not withdrawn and revision_scope='full')
 select s.trade_date,coalesce(a.symbol,''),coalesce(a.bar->>3,'0'),coalesce(a.digest,''),p.bao,p.sina,f.price
 from sessions s left join bao_history_v1.latest a on a.trade_date=s.trade_date
 and a.symbol in ('sh.000001','sh.000300') and a.is_index and a.verdict in ('INDEX_OBSERVED','INDEX_MATCH')
 left join bao_history_v1.hs300_pair p on p.trade_date=s.trade_date and p.is_open and a.symbol='sh.000300'
 left join feed f on f.trade_date=s.trade_date and f.object_code=substring(a.symbol,4)||'.SH'
 order by 1,2`, start.Format(time.DateOnly), end.Format(time.DateOnly))
	if e != nil {
		return e
	}
	defer rs.Close()
	var days []time.Time
	byDay := map[time.Time][]ingest.ArchiveClose{}
	for rs.Next() {
		var d time.Time
		var v ingest.ArchiveClose
		if e = rs.Scan(&d, &v.Symbol, &v.Close, &v.Digest, &v.Bao, &v.Sina, &v.Dao); e != nil {
			return e
		}
		if _, seen := byDay[d]; !seen {
			days = append(days, d)
		}
		if v.Symbol != "" {
			byDay[d] = append(byDay[d], v)
		} else {
			byDay[d] = nil
		}
	}
	if e = rs.Err(); e != nil {
		return e
	}
	if len(days) == 0 {
		return errors.New("empty trading calendar")
	}
	var gaps []error
	for _, d := range days {
		if e = store.SaveArchiveClose(ctx, d, byDay[d]); e != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			gaps = append(gaps, fmt.Errorf("%s: %w", d.Format(time.DateOnly), e))
		}
	}
	return errors.Join(gaps...)
}
