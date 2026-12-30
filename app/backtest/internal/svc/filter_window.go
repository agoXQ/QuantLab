package svc

import (
	"context"

	"github.com/lib/pq"
)

// Count only full halts inside each security's required prefix. A halt
// can bring another halt into the prefix, so walk backwards in date order.
// The coverage reader still has to verify every gap against its revision.
func filterPrefix(ctx context.Context, db snapshotReader, first string, codes []string, bars int) (map[string]int, int, error) {
	extra := map[string]int{}
	if bars <= 1 || db == nil || len(codes) == 0 {
		return extra, bars, nil
	}
	var available bool
	if err := db.QueryRowContext(ctx, `select to_regclass('market_ingest.stock_suspension') is not null and to_regclass('market_ingest.batch') is not null`).Scan(&available); err != nil || !available {
		return extra, bars, err
	}
	rows, err := db.QueryContext(ctx, `with days as (
 select trade_date,row_number() over(order by trade_date desc) as distance from trading_calendar
 where is_open and trade_date<$1::date)
 select distinct split_part(h.ts_code,'.',1), d.distance from market_ingest.stock_suspension h
 join days d using(trade_date)
 join market_ingest.batch b on b.source=h.source and b.trade_date=h.trade_date and b.dataset='suspend_d' and b.status='complete'
 where h.source='daoshare' and h.suspend_type='S' and h.suspend_timing in ('','全天','09:30-15:00')
 and split_part(h.ts_code,'.',1)=any($2::text[]) order by 2`, first, pq.Array(codes))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	width := bars
	for rows.Next() {
		var code string
		var distance int
		if err = rows.Scan(&code, &distance); err != nil {
			return nil, 0, err
		}
		if distance >= width {
			break
		}
		if distance < bars+extra[code] {
			extra[code]++
			width = max(width, bars+extra[code])
		}
	}
	return extra, width, rows.Err()
}
