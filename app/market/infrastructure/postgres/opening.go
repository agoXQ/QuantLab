package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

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
	excluded := make(map[string]bool, len(out.MissingCodes))
	for _, code := range out.MissingCodes {
		excluded[code] = true
	}
	tally := &openingTally{Opening: o, bseFirstDays: out.bseFirstDays, excluded: excluded, removed: &out.excludedOpening}
	var err error
	if sink == nil {
		replaymetrics.Add(ctx, "source_scans", 1)
		err = readOpening(ctx, tx, tally, openingLive, q.Start, q.End, pq.Array(q.Codes), q.DataVersion)
	} else {
		err = stagedOpening(ctx, tx, tally, q, sink)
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

type openingTally struct {
	*replaydata.Opening
	bseFirstDays map[string]string
	excluded     map[string]bool
	removed      *replaydata.OpeningCounts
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

func readOpening(ctx context.Context, tx *sql.Tx, o *openingTally, source string, args ...any) error {
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, err := tx.QueryContext(ctx, `
 WITH versions AS MATERIALIZED (
 SELECT DISTINCT ON (trade_date) trade_date,id,withdrawn FROM market_ingest.daily_revision
 WHERE source='daoshare' AND dataset='stk_limit' AND trade_date BETWEEN $1 AND $2 AND visible_at<=now()
 ORDER BY trade_date,visible_at DESC,id DESC),
 bars AS (
 SELECT b.trade_date,b.stock_code,b.open_price,b.stock_code||`+venueSuffix(ctx, "s.exchange")+` code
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
 SELECT trade_date,stock_code,id,case
 WHEN hi=99999.99 AND lo=0 AND open_price>0 AND open_price<=hi THEN 2
 WHEN hi>lo AND lo>0 AND open_price BETWEEN lo AND hi
 THEN case when open_price=hi then 1 when open_price=lo then -1 else 0 end end hit FROM bounds)
 SELECT to_char(trade_date,'YYYY-MM-DD'),coalesce(id,0),count(hit),count(*)-count(hit),
 array_agg(stock_code ORDER BY stock_code) filter(where hit=1),
 array_agg(stock_code ORDER BY stock_code) filter(where hit=-1),
 array_agg(stock_code) filter(where hit between -1 and 1), array_agg(stock_code) filter(where hit is null),
 array_agg(stock_code) filter(where hit=2)
 FROM hits GROUP BY trade_date,id ORDER BY trade_date`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var date string
		var id int64
		var checked, unknown int
		var up, down, valid, invalid, markers []string
		if err = rows.Scan(&date, &id, &checked, &unknown, pq.Array(&up), pq.Array(&down), pq.Array(&valid), pq.Array(&invalid), pq.Array(&markers)); err != nil {
			return err
		}
		if id > 0 {
			if o.Revisions == nil {
				o.Revisions = map[string]int64{}
			}
			o.Revisions[date] = id
		}
		// The SQL marker is a candidate, never a price hit.
		for _, code := range markers {
			if o.bseFirstDays[code] == date {
				valid = append(valid, code)
			} else {
				checked--
				unknown++
				invalid = append(invalid, code)
			}
		}
		for _, code := range valid {
			if o.excluded[code] {
				o.removed.Checked++
			}
		}
		for _, code := range invalid {
			if o.excluded[code] {
				o.removed.Unknown++
			}
		}
		o.Checked += checked
		o.Unknown += unknown
		o.Up += len(up)
		o.Down += len(down)
		for side, codes := range map[int][]string{1: up, -1: down} {
			for _, c := range codes {
				if o.excluded[c] {
					if side == 1 {
						o.removed.Up++
					} else {
						o.removed.Down++
					}
				}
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

// The day spool can avoid decoding entire warm-up pages. Older sinks still
// get the same range restriction at the SQL boundary.
type openingRangeRows interface {
	OpeningPricesBetween(ctx context.Context, first, last int, visit func([]string, []int64, []string) error) error
}

func stagedOpening(ctx context.Context, tx *sql.Tx, o *openingTally, q *pb.CoverageRequest, sink CoverageRows) error {
	start, err := time.Parse(time.DateOnly, q.Start)
	if err != nil {
		return err
	}
	end, err := time.Parse(time.DateOnly, q.End)
	if err != nil {
		return err
	}
	const epoch = 10957
	first, last := start.Unix()/86400-epoch, end.Unix()/86400-epoch
	clip := !replaymetrics.Disabled(ctx, "opening")
	visit := func(codes []string, days []int64, prices []string) error {
		if len(codes) != len(days) || len(prices) != len(days) {
			return fmt.Errorf("opening evidence column lengths differ")
		}
		lo, hi := first, last
		if clip {
			codes, days, prices, lo, hi = clipOpening(codes, days, prices, first, last)
			if len(days) == 0 {
				replaymetrics.Add(ctx, "opening_skipped", 1)
				return nil
			}
		}
		if replaymetrics.Enabled(ctx) {
			var size int64
			for i, c := range codes {
				size += int64(len(c) + len(prices[i]) + 8)
			}
			replaymetrics.Add(ctx, "opening_array_bytes", size)
			replaymetrics.Add(ctx, "opening_rows", int64(len(days)))
			replaymetrics.Add(ctx, "opening_days", hi-lo+1)
			replaymetrics.Add(ctx, "opening_queries", 1)
		}
		date := func(n int64) string { return time.Unix((n+epoch)*86400, 0).UTC().Format(time.DateOnly) }
		return readOpening(ctx, tx, o, openingStaged, date(lo), date(hi), pq.Array(codes), pq.Array(days), pq.Array(prices))
	}
	if r, ok := sink.(openingRangeRows); ok && clip {
		return r.OpeningPricesBetween(ctx, int(first), int(last), visit)
	}
	return sink.OpeningPrices(ctx, visit)
}

// Spool pages can be reversed. Use actual extrema, never the endpoints.
// Keep the fast full-bucket path allocation-free and leave borrowed slices
// untouched, including when a legacy sink reuses them after this call.
func clipOpening(codes []string, days []int64, prices []string, first, last int64) ([]string, []int64, []string, int64, int64) {
	lo, hi := last, first
	n := 0
	for _, d := range days {
		if d >= first && d <= last {
			lo = min(lo, d)
			hi = max(hi, d)
			n++
		}
	}
	if n == len(days) {
		return codes, days, prices, lo, hi
	}
	cs, ds, ps := make([]string, 0, n), make([]int64, 0, n), make([]string, 0, n)
	for i, d := range days {
		if d >= first && d <= last {
			cs = append(cs, codes[i])
			ds = append(ds, d)
			ps = append(ps, prices[i])
		}
	}
	return cs, ds, ps, lo, hi
}
