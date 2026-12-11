package marketingest

import (
	"context"
	"encoding/json"
)

func (d Dashboard) LegacyForecast(ctx context.Context, id int64) (json.RawMessage, error) {
	return d.query(ctx, `SELECT document||jsonb_build_object('id',id) FROM market_ingest.stock_forecast WHERE id=$1`, id)
}

func (d Dashboard) StockPredictionPoll(ctx context.Context, code, date string, user int64, direction string) (json.RawMessage, error) {
	var name string
	err := d.DB.QueryRowContext(ctx, `
  SELECT coalesce(nullif(r.name,''),nullif(s.stock_name,''),$1)
  FROM (SELECT 1) AS base
  LEFT JOIN public.security s ON s.stock_code=$1 AND s.asset_type='STOCK'
  LEFT JOIN LATERAL (
   SELECT name FROM market_ingest.security_reference
   WHERE source='daoshare' AND dataset='stock_basic' AND ts_code IN ($1||'.SH',$1||'.SZ',$1||'.BJ')
   ORDER BY (list_status='L') DESC, list_date DESC NULLS LAST, ts_code LIMIT 1
  ) r ON true
  WHERE s.stock_code IS NOT NULL OR r.name IS NOT NULL`, code).Scan(&name)
	if err != nil {
		return nil, err
	}
	if direction != "" {
		_, err = d.DB.ExecContext(ctx, `
   INSERT INTO market_research.stock_prediction_vote(stock_code,vote_date,user_id,direction)
   VALUES($1,$2,$3,$4) ON CONFLICT (stock_code,vote_date,user_id) DO NOTHING`, code, date, user, direction)
		if err != nil {
			return nil, err
		}
	}

	// Aggregate only when the caller has voted, using a single read snapshot.
	return d.query(ctx, `
  WITH mine AS (
   SELECT direction FROM market_research.stock_prediction_vote
   WHERE stock_code=$1 AND vote_date=$2 AND user_id=$3
  ), tally AS (
   SELECT count(*) FILTER (WHERE direction='up') AS up, count(*) FILTER (WHERE direction='down') AS down
   FROM market_research.stock_prediction_vote
   WHERE stock_code=$1 AND vote_date=$2 AND EXISTS (SELECT 1 FROM mine)
  )
  SELECT jsonb_build_object('code',$1::text,'name',$4::text,'vote_date',$2::date) ||
   coalesce((SELECT jsonb_build_object('direction',mine.direction,'up',tally.up,'down',tally.down)
    FROM mine CROSS JOIN tally),'{}'::jsonb)`, code, date, user, name)
}
