package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Caller holds OpenExisting's ingestion writer lock through Save. Compare
// numeric values in PostgreSQL so textual formatting cannot hide a revision.
func verifyFactorRepair(ctx context.Context, db *sql.DB, day time.Time, rows []map[string]any) (bool, error) {
	body, err := json.Marshal(rows)
	if err != nil {
		return false, err
	}
	var valid, changed bool
	err = db.QueryRowContext(ctx, `with incoming as materialized (
 select * from jsonb_to_recordset($2::jsonb) as i(ts_code text,trade_date text,adj_factor numeric)
 ), latest as (
 select id,withdrawn,row_count from market_ingest.daily_revision where source='daoshare'
 and dataset='adj_factor' and trade_date=$1::date order by id desc limit 1
 ), previous as (
 select object_code code,(payload->>'adj_factor')::numeric factor from latest
 join market_ingest.daily_revision_row on revision_id=id
 ), prices as (
 select ts_code from market_ingest.daily_price where source='daoshare' and dataset='daily' and trade_date=$1
 )
 select exists(select from market_ingest.session where source='daoshare' and is_open and trade_date=$1)
 and exists(select from market_ingest.batch where source='daoshare' and dataset='daily' and trade_date=$1
 and status='complete' and row_count>0 and row_count=(select count(*) from prices))
 and (select count(*)=count(distinct ts_code) and bool_and(coalesce(trade_date=to_char($1::date,'YYYYMMDD') and ts_code<>'' and adj_factor>0 and adj_factor<'Infinity'::numeric,false)) from incoming)
 and not exists(select from latest where withdrawn or row_count<>(select count(*) from previous))
 and not exists(select from prices p left join incoming i using(ts_code) where i.ts_code is null)
 and not exists(select from previous p left join incoming i on p.code=i.ts_code where i.ts_code is null or i.adj_factor is distinct from p.factor),
 exists(select from prices p left join previous v on p.ts_code=v.code where v.code is null)`, day, string(body)).Scan(&valid, &changed)
	if err != nil {
		return false, err
	}
	if !valid {
		return false, errors.New("incomplete or conflicting factor repair; retained prior revision")
	}
	return changed, nil
}
