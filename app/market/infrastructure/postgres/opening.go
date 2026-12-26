package postgres

import (
	"context"
	"database/sql"
	"slices"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

// CheckOpeningCoverage is reserved for newly signed, unadjusted daily replays.
func CheckOpeningCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*CoverageDetails, error) {
	return checkCoverage(ctx, db, q, true, true, false)
}

// Use a single latest version per day, including withdrawals. This is
// retrospective execution evidence, never a signal or an as-of publication.
func opening(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, out *CoverageDetails, sink CoverageRows) error {
	if q.DataVersion != "tushare-daily-raw-v1" || slices.Contains(q.Required, "adjustment") {
		return nil
	}
	var present bool
	replaymetrics.Add(ctx, "supplement_queries", 1)
	if err := tx.QueryRowContext(ctx, "select to_regclass('market_ingest.daily_revision') is not null and to_regclass('market_ingest.daily_revision_row') is not null").Scan(&present); err != nil || !present {
		return err
	}
	o := &replaydata.Opening{}
	var err error
	if sink == nil {
		replaymetrics.Add(ctx, "source_scans", 1)
		err = readOpening(ctx, tx, o, openingLive, q.Start, q.End, pq.Array(q.Codes), q.DataVersion)
	} else {
		err = sink.OpeningPrices(ctx, func(codes []string, days []int64, prices []string) error {
			return readOpening(ctx, tx, o, openingStaged, q.Start, q.End, pq.Array(codes), pq.Array(days), pq.Array(prices))
		})
	}
	if err != nil {
		return err
	}
	if out.SessionsProof == nil {
		out.SessionsProof = &replaydata.Sessions{}
	}
	out.SessionsProof.Opening = o
	return nil
}

// Only the source differs. Keep limit visibility and numeric comparison in PostgreSQL.
const openingLive = ` FROM market_bar b JOIN security s ON s.stock_code=b.stock_code
 JOIN trading_calendar c ON c.trade_date=b.trade_date AND c.is_open
 WHERE b.period='day' AND b.data_version=$4 AND b.stock_code=ANY($3)
 AND b.trade_date BETWEEN $1 AND $2),
`
const openingStaged = `
 FROM (SELECT stock_code,date '2000-01-01'+day_number trade_date,nullif(price,'')::numeric open_price
       FROM unnest($3::text[],$4::int[],$5::text[]) AS x(stock_code,day_number,price)) b
 JOIN security s ON s.stock_code=b.stock_code
 JOIN trading_calendar c ON c.trade_date=b.trade_date AND c.is_open
 WHERE b.trade_date BETWEEN $1 AND $2),
`

func readOpening(ctx context.Context, tx *sql.Tx, o *replaydata.Opening, source string, args ...any) error {
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, err := tx.QueryContext(ctx, `
 WITH versions AS MATERIALIZED (
 SELECT DISTINCT ON (trade_date) trade_date,id,withdrawn FROM market_ingest.daily_revision
 WHERE source='daoshare' AND dataset='stk_limit' AND trade_date BETWEEN $1 AND $2 AND visible_at<=now()
 ORDER BY trade_date,visible_at DESC,id DESC),
 bars AS (
 SELECT b.trade_date,b.stock_code,b.open_price,b.stock_code||case s.exchange when 'SSE' then '.SH' when 'SZSE' then '.SZ' end code
`+source+` evidence AS (
 SELECT b.trade_date,b.stock_code,b.open_price,v.id,
 CASE WHEN x.n=1 AND x.payload->>'ts_code'=b.code AND x.payload->>'trade_date'=to_char(b.trade_date,'YYYYMMDD')
 AND jsonb_typeof(x.payload->'up_limit')='number' AND jsonb_typeof(x.payload->'down_limit')='number'
 THEN x.payload END payload
 FROM bars b LEFT JOIN versions v ON v.trade_date=b.trade_date AND NOT v.withdrawn
 LEFT JOIN LATERAL (
 SELECT d.payload,count(*) over() n FROM (SELECT payload FROM market_ingest.daily_revision_row
 WHERE revision_id=v.id AND object_code=b.code LIMIT 2) d LIMIT 1
 ) x ON true),
 bounds AS (
 SELECT trade_date,stock_code,open_price,id,(payload->>'up_limit')::numeric hi,(payload->>'down_limit')::numeric lo FROM evidence),
 hits AS (
 SELECT trade_date,stock_code,id,case when hi>lo AND lo>0 AND open_price BETWEEN lo AND hi
 THEN case when open_price=hi then 1 when open_price=lo then -1 else 0 end end hit FROM bounds)
 SELECT to_char(trade_date,'YYYY-MM-DD'),coalesce(id,0),count(hit),count(*)-count(hit),
 array_agg(stock_code ORDER BY stock_code) filter(where hit=1),
 array_agg(stock_code ORDER BY stock_code) filter(where hit=-1)
 FROM hits GROUP BY trade_date,id ORDER BY trade_date`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var date string
		var id int64
		var checked, unknown int
		var up, down []string
		if err = rows.Scan(&date, &id, &checked, &unknown, pq.Array(&up), pq.Array(&down)); err != nil {
			return err
		}
		if id > 0 {
			if o.Revisions == nil {
				o.Revisions = map[string]int64{}
			}
			o.Revisions[date] = id
		}
		o.Checked += checked
		o.Unknown += unknown
		o.Up += len(up)
		o.Down += len(down)
		for side, codes := range map[int][]string{1: up, -1: down} {
			for _, c := range codes {
				if o.Hits == nil {
					o.Hits = map[string]map[string]int{}
				}
				if o.Hits[c] == nil {
					o.Hits[c] = map[string]int{}
				}
				o.Hits[c][date] = side
			}
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return nil
}

func CheckStrictPreview(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*CoverageDetails, error) {
	return checkCoverage(ctx, db, q, true, true, true)
}
