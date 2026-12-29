package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/lib/pq"
)

var (
	ErrSeriesChanged = errors.New("行情版本或复权基准已变化，请刷新")
	ErrSeriesGap     = errors.New("行情覆盖不完整")
	ErrSeriesFactor  = errors.New("复权因子不可用")
	shanghai         = time.FixedZone("Asia/Shanghai", 8*3600)
)

func stockPublicationLimit(now time.Time, to string) (string, time.Time) {
	local := now.In(shanghai)
	if local.Hour() < 19 {
		local = local.AddDate(0, 0, -1)
	}
	effective := local.Format(time.DateOnly)
	if to == "" {
		return effective, now
	}
	effective = min(effective, to)
	day, _ := time.Parse(time.DateOnly, effective)
	return effective, VisibilityCutoff(day)
}

// All revision and reference reads for one response use the same transaction.
type stockSnapshot struct {
	tx           *sql.Tx
	code, listed string
	version      int64
	cutoff       time.Time
}

func resolveStock(ctx context.Context, tx *sql.Tx, code, to string, cutoff time.Time) (stockSnapshot, error) {
	s := stockSnapshot{tx: tx, cutoff: cutoff}
	bare, _, _ := strings.Cut(code, ".")
	err := tx.QueryRowContext(ctx, `
 SELECT ts_code,coalesce(list_date::text,'') FROM market_ingest.security_reference
 WHERE source='daoshare' AND dataset='stock_basic'
 AND ts_code IN ($1||'.SH',$1||'.SZ',$1||'.BJ') AND ($1=$2 OR ts_code=$2)
 AND (list_date IS NULL OR list_date<=$3::date)
 ORDER BY list_date DESC NULLS LAST,ts_code LIMIT 1`, bare, code, to).Scan(&s.code, &s.listed)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `SELECT symbol,coalesce(listing_date::text,'') FROM (
    SELECT stock_code||'.'||CASE exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ' END symbol,listing_date
    FROM public.security WHERE stock_code=$1 AND asset_type='STOCK' AND (listing_date IS NULL OR listing_date<=$3::date)
   ) stocks WHERE symbol IS NOT NULL AND ($2=$1 OR symbol=$2)
   ORDER BY listing_date DESC NULLS LAST,symbol LIMIT 1`, bare, code, to).Scan(&s.code, &s.listed)
	}
	if err != nil {
		return s, err
	}
	s.version, err = LatestSnapshot(ctx, tx, DailySource)
	return s, err
}

type stockRevision struct {
	full, withdrawn bool
	values          []json.RawMessage
}
type stockDay struct {
	price, factor, suspension stockRevision
}

// Keep full images even if they lack this symbol, and keep withdrawals
// until after selection. An unrelated partial must never mask a prior row.
// The lateral lookup uses (revision_id, object_code), even for full releases.
func (s stockSnapshot) days(ctx context.Context, from, to string, factors bool) (map[string]stockDay, error) {
	datasets := []string{"daily", "suspend_d"}
	if factors {
		datasets = append(datasets, "adj_factor")
	}
	rows, err := s.tx.QueryContext(ctx, `
 WITH revisions AS MATERIALIZED (
   SELECT r.id,r.dataset,r.trade_date,r.visible_at,r.withdrawn,r.revision_scope,v.vals
   FROM market_ingest.daily_revision r
   LEFT JOIN LATERAL (
     SELECT jsonb_agg(o.payload) vals FROM market_ingest.daily_revision_row o
     WHERE o.revision_id=r.id AND o.object_code=$1
   ) v ON true
   WHERE r.source='daoshare' AND r.dataset=ANY($2) AND r.trade_date BETWEEN $3 AND $4
    AND r.id<=$5 AND r.visible_at<=$6
    AND (r.revision_scope='full' OR v.vals IS NOT NULL)
 ), whole AS (
   SELECT DISTINCT ON (trade_date) trade_date,NOT withdrawn AS complete FROM revisions
   WHERE dataset='daily' AND revision_scope='full'
   ORDER BY trade_date,visible_at DESC,id DESC
 )
 SELECT DISTINCT ON (r.trade_date,r.dataset)
   r.trade_date::text,r.dataset,r.withdrawn,coalesce(w.complete,false),r.vals
 FROM revisions r LEFT JOIN whole w USING(trade_date)
 ORDER BY r.trade_date,r.dataset,r.visible_at DESC,r.id DESC`, s.code, pq.Array(datasets), from, to, s.version, s.cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	days := map[string]stockDay{}
	for rows.Next() {
		var date, dataset string
		var raw []byte
		var r stockRevision
		if err := rows.Scan(&date, &dataset, &r.withdrawn, &r.full, &raw); err != nil {
			return nil, err
		}
		if raw != nil && !r.withdrawn {
			if err := json.Unmarshal(raw, &r.values); err != nil {
				return nil, err
			}
		}
		day := days[date]
		switch dataset {
		case "daily":
			day.price = r
		case "adj_factor":
			day.factor = r
		case "suspend_d":
			day.suspension = r
		}
		days[date] = day
	}
	return days, rows.Err()
}

func (d stockDay) suspended() bool {
	if len(d.price.values) != 0 || len(d.suspension.values) == 0 {
		return false
	}
	for _, v := range d.suspension.values {
		var row struct {
			Type   string `json:"suspend_type"`
			Timing string `json:"suspend_timing"`
		}
		if json.Unmarshal(v, &row) != nil || row.Type != "S" || strings.TrimSpace(row.Timing) != "" {
			return false
		}
	}
	return true
}

type stockQuote struct {
	Date                   string
	Open, High, Low, Close float64
	Factor                 float64  `json:"-"`
	Volume                 *float64 `json:"vol"`
	Amount                 *float64
	Previous               *float64 `json:"pre_close"`
	Change                 *float64 `json:"pct_chg"`
}

func positive(v float64) bool { return v > 0 && !math.IsInf(v, 0) }

func (d stockDay) quote(date string, factors bool) (*stockQuote, error) {
	gap := fmt.Errorf("%w（%s）", ErrSeriesGap, date)
	if !d.price.full || d.price.withdrawn {
		return nil, gap
	}
	if d.suspended() {
		return nil, nil
	}
	var v stockQuote
	if len(d.price.values) != 1 || json.Unmarshal(d.price.values[0], &v) != nil ||
		!positive(v.Open) || !positive(v.High) || !positive(v.Low) || !positive(v.Close) ||
		v.High < max(v.Open, v.Close) || v.Low > min(v.Open, v.Close) {
		return nil, gap
	}
	v.Date = date
	if v.Volume != nil {
		*v.Volume *= 100
		if *v.Volume < 0 || math.IsInf(*v.Volume, 0) {
			return nil, gap
		}
	}
	if v.Amount != nil {
		*v.Amount *= 1000
		if *v.Amount < 0 || math.IsInf(*v.Amount, 0) {
			return nil, gap
		}
	}
	if factors {
		var factor struct {
			Value float64 `json:"adj_factor"`
		}
		if len(d.factor.values) != 1 || json.Unmarshal(d.factor.values[0], &factor) != nil || !positive(factor.Value) {
			return nil, fmt.Errorf("%w（%s）", ErrSeriesFactor, date)
		}
		v.Factor = factor.Value
	}
	return &v, nil
}

func stockCalendar(ctx context.Context, tx *sql.Tx, from, to string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT trade_date::text,is_open FROM market_ingest.session
 WHERE source='daoshare' AND trade_date BETWEEN $1 AND $2`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var date string
		var open bool
		if err := rows.Scan(&date, &open); err != nil {
			return nil, err
		}
		out[date] = open
	}
	return out, rows.Err()
}
