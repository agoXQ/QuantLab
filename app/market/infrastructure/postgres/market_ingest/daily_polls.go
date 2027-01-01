package marketingest

import (
	"context"
	"encoding/json"
	"errors"
)

type PollKey struct {
	Code    string  `json:"code"`
	Day     string  `json:"day"`
	Authors []int64 `json:"authors"`
}
type Poll struct {
	Code, Day, Name, Mine string
	Up                    *int32
	Authors               map[int64]string
}

var ErrPollClosed = errors.New("POLL_CLOSED")

// One row per stock/day. Author lookups never multiply the vote rows.
func (d Dashboard) DailyPolls(ctx context.Context, keys []PollKey, user int64) ([]Poll, error) {
	raw, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	rows, err := d.DB.QueryContext(ctx, `WITH keys AS (
 SELECT * FROM jsonb_to_recordset($1) AS k(code text,day date,authors bigint[])
 )
 SELECT k.code,k.day::text,coalesce(nullif(r.name,''),nullif(s.stock_name,''),k.code),
 coalesce(t.mine,''),t.up,t.authors
 FROM keys k
 LEFT JOIN public.security s ON s.stock_code=k.code AND s.asset_type='STOCK'
 LEFT JOIN LATERAL (SELECT name FROM market_ingest.security_reference WHERE source='daoshare' AND dataset='stock_basic'
 AND ts_code IN (k.code||'.SH',k.code||'.SZ',k.code||'.BJ')
 ORDER BY (list_status='L') DESC,list_date DESC NULLS LAST,ts_code LIMIT 1) r ON true
 CROSS JOIN LATERAL (
 SELECT max(direction) FILTER(WHERE user_id=$2 AND user_id>0) mine,
 round(1000.0 * count(*) FILTER(WHERE direction='up') / nullif(count(*),0))::int up,
 coalesce(jsonb_object_agg(user_id,direction) FILTER(WHERE user_id=ANY(k.authors)),'{}') authors
 FROM market_research.stock_prediction_vote WHERE stock_code=k.code AND vote_date=k.day
 ) t WHERE s.stock_code IS NOT NULL OR r.name IS NOT NULL OR t.up IS NOT NULL`, string(raw), user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Poll
	for rows.Next() {
		var p Poll
		var authors []byte
		if err = rows.Scan(&p.Code, &p.Day, &p.Name, &p.Mine, &p.Up, &authors); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(authors, &p.Authors); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (d Dashboard) InsertDailyVote(ctx context.Context, code, date string, user int64, direction string) error {
	var current bool
	err := d.DB.QueryRowContext(ctx, `WITH gate AS (
 SELECT (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date=$2::date AS open
 ), ins AS (
 INSERT INTO market_research.stock_prediction_vote(stock_code,vote_date,user_id,direction)
 SELECT $1,$2::date,$3,$4 FROM gate WHERE open ON CONFLICT(stock_code,vote_date,user_id) DO NOTHING
 ) SELECT open FROM gate`, code, date, user, direction).Scan(&current)
	if err != nil {
		return err
	}
	if !current {
		return ErrPollClosed
	}
	return nil
}
