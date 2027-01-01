package postgres

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

// Build one in-snapshot limit map per session. No lookups for dates
// preceding the feed, and no second scan of the historical prices.
type dailyLimits struct {
	warm     *warmDay
	partial  bool
	cursor   int
	packed   []byte
	allowed  map[string]bool
	revision int64
	levels   map[string][2]string
}
type limitBook map[string]*dailyLimits

func readLimits(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, preview bool) (limitBook, error) {
	if q.DataVersion != "tushare-daily-raw-v1" || slices.Contains(q.Required, "adjustment") {
		return nil, nil
	}
	var exists bool
	replaymetrics.Add(ctx, "supplement_queries", 1)
	if e := tx.QueryRowContext(ctx, "select to_regclass('market_ingest.daily_revision') is not null and to_regclass('market_ingest.daily_revision_row') is not null").Scan(&exists); e != nil || !exists {
		return nil, e
	}
	// Before the scope migration only complete daily replacements existed.
	var partial, unknown bool
	replaymetrics.Add(ctx, "supplement_queries", 1)
	if err := tx.QueryRowContext(ctx, `SELECT
 count(*) FILTER (WHERE to_jsonb(r)->>'revision_scope'='partial')>0,
 count(*) FILTER (WHERE to_jsonb(r)?'revision_scope' AND coalesce(to_jsonb(r)->>'revision_scope','') NOT IN ('full','partial'))>0
 FROM market_ingest.daily_revision r WHERE source='daoshare' AND dataset='stk_limit' AND trade_date BETWEEN $1 AND $2 AND visible_at<=now()`, q.Start, q.End).Scan(&partial, &unknown); err != nil {
		return nil, err
	}
	if unknown {
		return nil, errors.New("unknown daily limit revision scope")
	}
	background, _ := ctx.Value(warmKey{}).(bool)
	if partial {
		if background {
			return nil, errWarmBudget
		}
		return overlayLimits(ctx, tx, q)
	}
	// Legacy packed levels have only been verified for Shanghai and Shenzhen.
	if preview {
		if b, ok := frozenLimits(ctx, tx, q); ok {
			return b, nil
		}
	}
	var index *warmIndex
	if background {
		index = newWarmIndex(q.Codes)
	}
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, e := tx.QueryContext(ctx, `
 WITH versions AS MATERIALIZED (
 SELECT DISTINCT ON (trade_date) trade_date,id,withdrawn FROM market_ingest.daily_revision
 WHERE source='daoshare' AND dataset='stk_limit' AND trade_date BETWEEN $1 AND $2 AND visible_at<=now()
 ORDER BY trade_date,visible_at DESC,id DESC),
 names AS MATERIALIZED (SELECT stock_code,stock_code||`+venueSuffix(ctx, "exchange")+` code FROM security WHERE stock_code=ANY($3))
 SELECT to_char(v.trade_date,'YYYY-MM-DD'),v.id,coalesce(n.stock_code,''),
 CASE WHEN x.payload->>'ts_code'=x.object_code AND x.payload->>'trade_date'=to_char(v.trade_date,'YYYYMMDD')
 AND jsonb_typeof(x.payload->'up_limit')='number' AND jsonb_typeof(x.payload->'down_limit')='number'
 THEN (x.payload->>'up_limit')||'|'||(x.payload->>'down_limit') ELSE '' END
 FROM versions v LEFT JOIN LATERAL (SELECT object_code,payload FROM market_ingest.daily_revision_row WHERE revision_id=v.id OFFSET 0) x ON true
 LEFT JOIN names n ON n.code=x.object_code WHERE NOT v.withdrawn`, q.Start, q.End, pq.Array(q.Codes))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	book := limitBook{}
	for rows.Next() {
		var day, code, raw string
		var id int64
		if e = rows.Scan(&day, &id, &code, &raw); e != nil {
			return nil, e
		}
		d := book[day]
		if d == nil {
			d = &dailyLimits{revision: id}
			if index != nil {
				d.warm, e = index.day()
				if e != nil {
					return nil, e
				}
			} else {
				d.levels = make(map[string][2]string, len(q.Codes))
			}
			book[day] = d
		}
		if code == "" {
			continue
		}
		if d.warm != nil {
			if e = d.warm.put(code, raw); e != nil {
				return nil, e
			}
			continue
		}
		if _, duplicate := d.levels[code]; duplicate {
			d.levels[code] = [2]string{}
			continue
		}
		hi, lo, _ := strings.Cut(raw, "|")
		d.levels[code] = dailyPair(hi, lo)
	}
	return book, rows.Err()
}

// PostgreSQL numeric text is decimal. Keep exact precision even at a limit.
func priceKey(s string) string {
	a, b, _ := strings.Cut(s, ".")
	b = strings.TrimRight(b, "0")
	if len(a) == 0 || len(a) > 12 || a == "0" && b == "" {
		return ""
	}
	for _, c := range s {
		if (c < '0' || c > '9') && c != '.' {
			return ""
		}
	}
	return "000000000000"[len(a):] + a + "." + b
}

// BSE XXZTJG/XXDTJG encode no daily price limits as 99999.99/0.
// Preserve the pair separately from missing data. It is not a tradable
// boundary and still requires verified listing evidence at observation.
const noDailyLimit = "BSE_NO_LIMIT"

func bseMarker(hi, lo string) bool {
	if lo != "0" && !(len(lo) > 2 && strings.HasPrefix(lo, "0.") && strings.TrimRight(lo[2:], "0") == "") {
		return false
	}
	return strings.TrimRight(hi, "0") == "99999.99"
}
func dailyPair(hi, lo string) [2]string {
	if bseMarker(hi, lo) {
		return [2]string{noDailyLimit, noDailyLimit}
	}
	return [2]string{priceKey(hi), priceKey(lo)}
}
func (book limitBook) observe(o *replaydata.Opening, day, code, raw, bseFirstDay string) {
	d := book[day]
	if d == nil {
		o.Unknown++
		return
	}
	if o.Revisions == nil {
		o.Revisions = map[string]int64{}
	}
	o.Revisions[day] = d.revision
	limits := d.pair(code)
	hi, lo := limits[0], limits[1]
	v := priceKey(raw)
	if lo == noDailyLimit {
		if day == bseFirstDay && v != "" && v <= priceKey("99999.99") {
			o.Checked++
		} else {
			o.Unknown++
		}
		return
	}
	if lo == "" || hi <= lo || v < lo || v > hi {
		o.Unknown++
		return
	}
	o.Checked++
	side := 0
	if v == hi {
		o.Up++
		side = 1
	} else if v == lo {
		o.Down++
		side = -1
	} else {
		return
	}
	if o.Hits == nil {
		o.Hits = map[string]map[string]int{}
	}
	if o.Hits[code] == nil {
		o.Hits[code] = map[string]int{}
	}
	o.Hits[code][day] = side
}

// The current revision set is selected in the caller's repeatable-read snapshot.
// Never reuse cached opening data at submission or for a missing revision.
func frozenLimits(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest) (limitBook, bool) {
	if q.Start < "2020-01-01" || q.End > "2025-12-31" {
		return nil, false
	}
	if _, e := tx.ExecContext(ctx, "SAVEPOINT frozen_levels"); e != nil {
		return nil, false
	}
	defer tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT frozen_levels")
	var valid bool
	replaymetrics.Add(ctx, "supplement_queries", 1)
	e := tx.QueryRowContext(ctx, `select not exists(select from replay_pack.level_events)
 and (select count(*) from pg_trigger where tgrelid='market_ingest.daily_revision_row'::regclass
 and tgname in ('levels_append','levels_modify') and tgenabled in ('O','A') and tgfoid='replay_pack.expire_levels()'::regprocedure)=2`).Scan(&valid)
	if e != nil || !valid {
		return nil, false
	}
	replaymetrics.Add(ctx, "supplement_queries", 1)
	names, e := tx.QueryContext(ctx, `select stock_code,`+venueSuffix(ctx, "exchange")+` from security where stock_code=any($1) and exchange in ('SSE','SZSE','BSE')`, pq.Array(q.Codes))
	if e != nil {
		return nil, false
	}
	defer names.Close()
	allowed := map[string]string{}
	for names.Next() {
		var code, suffix string
		if names.Scan(&code, &suffix) != nil || len(code) != 6 {
			return nil, false
		}
		if suffix == ".BJ" {
			return nil, false
		}
		allowed[code+suffix] = code
	}
	if names.Err() != nil {
		return nil, false
	}
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, e := tx.QueryContext(ctx, `with v as (select distinct on (trade_date) trade_date,id,withdrawn from market_ingest.daily_revision
 where source='daoshare' and dataset='stk_limit' and trade_date between $1 and $2 and visible_at<=now()
 order by trade_date,visible_at desc,id desc)
 select to_char(v.trade_date,'YYYY-MM-DD'),v.id,l.packed from v left join replay_pack.levels l on l.revision_id=v.id and l.d=v.trade_date where not v.withdrawn`, q.Start, q.End)
	if e != nil {
		return nil, false
	}
	defer rows.Close()
	b := limitBook{}
	var index *warmIndex
	if background, _ := ctx.Value(warmKey{}).(bool); background {
		index = newWarmIndex(q.Codes)
	}
	for rows.Next() {
		var d, s string
		var id int64
		if rows.Scan(&d, &id, &s) != nil {
			return nil, false
		}
		x := &dailyLimits{revision: id}
		if index != nil {
			x.warm, e = index.day()
			if e != nil {
				return nil, false
			}
		} else {
			x.levels = make(map[string][2]string, len(allowed))
		}
		for t := range strings.SplitSeq(s, ";") {
			if t == "" {
				continue
			}
			n, prices, ok := strings.Cut(t, "|")
			if !ok {
				return nil, false
			}
			code := allowed[n]
			if code == "" {
				continue
			}
			hi, lo, ok := strings.Cut(prices, "|")
			if !ok {
				return nil, false
			}
			if x.warm != nil {
				if x.warm.put(code, prices) != nil {
					return nil, false
				}
				continue
			}
			if _, dup := x.levels[code]; dup {
				x.levels[code] = [2]string{}
			} else {
				x.levels[code] = [2]string{priceKey(hi), priceKey(lo)}
			}
		}
		b[d] = x
	}
	return b, rows.Err() == nil
}

// Only a full image resets the date. A missing key in a partial image
// inherits its predecessor. An explicit empty pair masks the packed base.
func overlayLimits(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest) (limitBook, error) {
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, e := tx.QueryContext(ctx, `
 WITH revisions AS (
 SELECT trade_date,id,visible_at,withdrawn,revision_scope,
 count(*) FILTER (WHERE revision_scope='full') OVER (PARTITION BY trade_date ORDER BY visible_at DESC,id DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) newer
 FROM market_ingest.daily_revision WHERE source='daoshare' AND dataset='stk_limit'
 AND trade_date BETWEEN $1 AND $2 AND visible_at<=now()),
 names AS (SELECT stock_code,stock_code||`+venueSuffix(ctx, "exchange")+` code FROM security WHERE stock_code=ANY($3))
 SELECT to_char(v.trade_date,'YYYY-MM-DD'),v.id,v.revision_scope='partial',v.withdrawn,
 coalesce(x.object_code,''),coalesce(n.stock_code,''),
 CASE WHEN x.payload->>'ts_code'=x.object_code AND x.payload->>'trade_date'=to_char(v.trade_date,'YYYYMMDD')
 AND jsonb_typeof(x.payload->'up_limit')='number' AND jsonb_typeof(x.payload->'down_limit')='number'
 THEN (x.payload->>'up_limit')||'|'||(x.payload->>'down_limit') ELSE '' END
 FROM revisions v LEFT JOIN market_ingest.daily_revision_row x ON x.revision_id=v.id
 LEFT JOIN names n ON n.code=x.object_code WHERE v.newer=0
 ORDER BY v.trade_date,v.visible_at,v.id,x.object_code`, q.Start, q.End, pq.Array(q.Codes))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	book := limitBook{}
	var previous int64
	var last string
	for rows.Next() {
		var day, object, code, raw string
		var id int64
		var partial, withdrawn bool
		if e = rows.Scan(&day, &id, &partial, &withdrawn, &object, &code, &raw); e != nil {
			return nil, e
		}
		if partial && object == "" || previous == id && last == object {
			return nil, errors.New("ambiguous limit revision")
		}
		last, previous = object, id
		d := book[day]
		if d == nil {
			d = &dailyLimits{partial: partial, levels: map[string][2]string{}}
			book[day] = d
		}
		d.revision = id
		if code == "" {
			continue
		}
		if withdrawn {
			d.levels[code] = [2]string{}
			continue
		}
		hi, lo, ok := strings.Cut(raw, "|")
		pair := dailyPair(hi, lo)
		valid := pair[1] != "" && pair[0] > pair[1]
		if pair[1] == noDailyLimit {
			valid = venueVersion(ctx) >= firstDayVersion
		}
		if !ok || !valid {
			return nil, errors.New("invalid limit revision")
		}
		d.levels[code] = pair
	}
	return book, rows.Err()
}
