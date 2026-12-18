package postgres

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// Build one in-snapshot limit map per session. No lookups for dates
// preceding the feed, and no second scan of the historical prices.
type dailyLimits struct {
	cursor   int
	packed   []byte
	allowed  map[string]bool
	revision int64
	levels   map[string][2]string
}
type limitBook map[string]*dailyLimits

func readLimits(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest) (limitBook, error) {
	if q.DataVersion != "tushare-daily-raw-v1" || slices.Contains(q.Required, "adjustment") {
		return nil, nil
	}
	var exists bool
	if e := tx.QueryRowContext(ctx, "select to_regclass('market_ingest.daily_revision') is not null and to_regclass('market_ingest.daily_revision_row') is not null").Scan(&exists); e != nil || !exists {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, `
 WITH versions AS MATERIALIZED (
 SELECT DISTINCT ON (trade_date) trade_date,id,withdrawn FROM market_ingest.daily_revision
 WHERE source='daoshare' AND dataset='stk_limit' AND trade_date BETWEEN $1 AND $2 AND visible_at<=now()
 ORDER BY trade_date,visible_at DESC,id DESC),
 names AS MATERIALIZED (SELECT stock_code,stock_code||case exchange when 'SSE' then '.SH' when 'SZSE' then '.SZ' end code FROM security WHERE stock_code=ANY($3))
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
			d = &dailyLimits{revision: id, levels: make(map[string][2]string, len(q.Codes))}
			book[day] = d
		}
		if code == "" {
			continue
		}
		if _, duplicate := d.levels[code]; duplicate {
			d.levels[code] = [2]string{}
			continue
		}
		hi, lo, _ := strings.Cut(raw, "|")
		d.levels[code] = [2]string{priceKey(hi), priceKey(lo)}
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
func (book limitBook) observe(o *replaydata.Opening, day, code, raw string) {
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
