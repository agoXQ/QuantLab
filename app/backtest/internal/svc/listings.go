package svc

import (
	"context"

	"github.com/lib/pq"
)

type listing struct {
	symbol, first, last string
	revision            int64
}

// Resolve the whole published catalogue before joining symbols. A withdrawal
// or duplicate cannot resurrect a stale code from an earlier catalogue.
func resolveListings(ctx context.Context, db snapshotReader, codes []string, frontier int64, asOf string) (map[string]listing, error) {
	rows, err := db.QueryContext(ctx, `
 with pub as (select id,(withdrawn or revision_scope<>'full') withdrawn from market_ingest.daily_revision where dataset='stock_basic'
 and source='daoshare' and id<=$2 and trade_date<=$3 and visible_at<(($3::date+1)::timestamp at time zone 'Asia/Shanghai')
 order by trade_date desc,visible_at desc,id desc limit 1),
 master as (select *,stock_code||'.'||case exchange when 'SZSE' then 'SZ' when 'SSE' then 'SH' when 'BSE' then 'BJ' when 'SH' then 'SH' when 'SZ' then 'SZ' when 'BJ' then 'BJ' end symbol
 from security where stock_code=any($1) and asset_type='STOCK'),
 candidates as (select s.*,r.revision_id, nullif(r.payload->>'list_date','')::date listed,nullif(r.payload->>'delist_date','')::date retired,
 r.payload->>'exchange' venue from master s left join market_ingest.daily_revision_row r on r.object_code=s.symbol and r.revision_id=(select id from pub where not withdrawn))
 select stock_code,min(symbol),coalesce(min(coalesce(listing_date,listed))::text,''),coalesce(min(coalesce(delisting_date,retired))::text,''),coalesce(min(revision_id),0)
 from candidates group by stock_code having count(*)=1 and min(symbol) is not null
 and bool_and((venue is null or venue=exchange) and (listing_date is null or listed is null or listed=listing_date)
 and (retired is null or delisting_date is null or retired=delisting_date)
 and coalesce(listing_date,listed) is not null and (coalesce(delisting_date,retired) is null or coalesce(delisting_date,retired)>coalesce(listing_date,listed)))`, pq.Array(codes), frontier, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]listing{}
	for rows.Next() {
		var code string
		var x listing
		if err := rows.Scan(&code, &x.symbol, &x.first, &x.last, &x.revision); err != nil {
			return nil, err
		}
		out[code] = x
	}
	return out, rows.Err()
}

// Old signed plans used the exchange-qualified import fallback. Never use it
// to replace a missing or withdrawn snapshot in a new plan.
func snapshotListings(ctx context.Context, db snapshotReader, codes []string, frontier int64, asOf string, legacy bool) (map[string]listing, error) {
	if !legacy {
		return resolveListings(ctx, db, codes, frontier, asOf)
	}
	cte, err := listingCTE(ctx, db)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, cte+`select stock_code,stock_code||'.'||case exchange when 'SZSE' then 'SZ' when 'SSE' then 'SH' when 'BSE' then 'BJ' else exchange end,
 listing_date::text,coalesce(delisting_date::text,'') from listed where stock_code=any($1) and listing_date is not null`, pq.Array(codes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]listing{}
	for rows.Next() {
		var c string
		var id listing
		if err := rows.Scan(&c, &id.symbol, &id.first, &id.last); err != nil {
			return nil, err
		}
		if _, ok := out[c]; ok {
			return nil, nil
		}
		out[c] = id
	}
	return out, rows.Err()
}
