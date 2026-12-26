package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// The direct branch may omit columns only if the original projection
// could read and convert them. In particular unconstrained numeric can
// overflow float64, even though the adapter doesn't use AdjFactor.
const rawDailyProof = dailyProof + `
 , readable AS MATERIALIZED (
   SELECT ok AND (
     SELECT count(*)=4 FROM pg_catalog.pg_attribute a
     WHERE a.attrelid='market_bar'::regclass
       AND NOT a.attisdropped
       AND ((a.attname IN ('stock_code','period','data_version') AND a.atttypid IN ('varchar'::regtype,'text'::regtype))
         OR (a.attname='adj_factor' AND pg_catalog.format_type(a.atttypid,a.atttypmod)='numeric(20,6)'))
       AND pg_catalog.has_column_privilege(a.attrelid,a.attnum,'SELECT')
   ) AS allowed FROM eligible
 )`

const rawDailyProjection = `stock_code,trade_date,
 COALESCE(open_price,0),COALESCE(high_price,0),COALESCE(low_price,0),
 COALESCE(close_price,0),COALESCE(volume,0),COALESCE(amount,0)`

func rawDailyStatement(project, ordered bool) string {
	columns, n := rawDailyProjection, 8
	if !project {
		columns, n = batchProjection, 11
	}
	order := ""
	if ordered {
		order = " ORDER BY stock_code,trade_date"
	}
	// The LIMIT prevents even starting the table scan on refusal. One
	// sentinel distinguishes refusal from an eligible but empty window.
	return rawDailyProof + `
 (SELECT true, ` + columns + `
 FROM market_bar WHERE stock_code=ANY($1) AND period=$2
 AND trade_date >= $3 AND trade_date <= $4 AND data_version=$5` + order + `
 LIMIT (SELECT CASE WHEN allowed THEN NULL ELSE 0 END FROM readable))
 UNION ALL SELECT false` + strings.Repeat(",NULL", n) + ` WHERE NOT (SELECT allowed FROM readable)`
}

var errRawDailyRejected = errors.New("raw daily projection unavailable")

// Scan the discriminator first. A sentinel has no business columns to decode.
type dailyMarker struct{}

func (dailyMarker) Scan(v any) error {
	ready, ok := v.(bool)
	if !ok {
		return errors.New("invalid raw daily marker")
	}
	if !ready {
		return errRawDailyRejected
	}
	return nil
}

// StreamRawDaily synchronously emits values. Only (false, nil) permits a
// fallback query. On error all rows already consumed must be discarded.
func (r *MarketBarRepository) StreamRawDaily(ctx context.Context, q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
	if emit == nil {
		return false, errors.New("nil raw daily consumer")
	}
	if q.RawDailyDays() == 0 {
		return false, nil
	}
	codes := normalizeStockCodes(q.StockCodes)
	if len(codes) == 0 {
		return false, nil
	}
	project := !replaymetrics.Disabled(ctx, "projection")
	ordered := replaymetrics.Disabled(ctx, "dayorder")
	replaymetrics.Add(ctx, "ordinary_sql", 1)
	rows, err := r.db.QueryContext(ctx, rawDailyStatement(project, ordered), pq.Array(codes), string(q.Period), q.Range.Start, q.Range.End, q.DataVersion)
	if err != nil {
		return false, fmt.Errorf("query market_bar batch: %w", err)
	}
	defer rows.Close()
	var b marketbar.RawDailyRow
	fields := []any{dailyMarker{}, &b.StockCode, &b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount}
	if !project {
		var period, version string
		var factor float64
		fields = []any{dailyMarker{}, &b.StockCode, &b.TradeDate, &period, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount, &factor, &version}
	}
	var count int64
	var rejected bool
	for rows.Next() {
		if rejected {
			return false, errors.New("unexpected row after raw daily refusal")
		}
		if err := rows.Scan(fields...); err != nil {
			if count == 0 && errors.Is(err, errRawDailyRejected) {
				rejected = true
				continue
			}
			return false, fmt.Errorf("scan market_bar batch: %w", err)
		}
		count++
		if err := emit(b); err != nil {
			return false, err
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if rejected {
		replaymetrics.Add(ctx, "ordinary_rejected", 1)
		return false, nil
	}
	replaymetrics.Add(ctx, "ordinary_streams", 1)
	replaymetrics.Add(ctx, "ordinary_stream_rows", count)
	if project {
		replaymetrics.Add(ctx, "ordinary_projected", 1)
	}
	if !ordered {
		replaymetrics.Add(ctx, "ordinary_unsorted", 1)
	}
	if count == 0 {
		replaymetrics.Add(ctx, "empty_queries", 1)
	} else {
		replaymetrics.Add(ctx, "direct_queries", 1)
	}
	return true, nil
}
