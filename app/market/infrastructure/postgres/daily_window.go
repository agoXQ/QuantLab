package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

// RangeDailyWindow is opt-in for the replay adapter. Formula callers keep
// RangeBatch's general per-stock ranking even on the same repository.
func (r *MarketBarRepository) RangeDailyWindow(ctx context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
	return r.rangeBatch(ctx, q, true)
}

// The query binds DATE endpoints. Reject ambiguous times instead of deriving
// a day count from elapsed hours (which can cross DST or saturate Duration).
func boundedDailyWindow(q marketbar.BatchRangeQuery) bool {
	if q.Period != valueobject.PeriodDay || q.Limit <= 0 || strings.TrimSpace(q.DataVersion) == "" {
		return false
	}
	start, end := q.Range.Start, q.Range.End
	for _, d := range []time.Time{start, end} {
		_, offset := d.Zone()
		if d.IsZero() || d.Year() < 1 || d.Year() > 9999 || offset != 0 || d.Hour() != 0 || d.Minute() != 0 || d.Second() != 0 || d.Nanosecond() != 0 {
			return false
		}
	}
	return !end.Before(start) && (end.Unix()-start.Unix())/86400 < int64(q.Limit)
}

// Resolve the same relation as the SELECT, under the same statement
// snapshot. A valid immediate unique key made entirely of constrained
// columns proves at most one row per stock and date. Inherited data,
// partial/expression indexes and non-default equality require ranking.
const dailyProof = `
WITH eligible AS MATERIALIZED (
    SELECT EXISTS (
        SELECT 1 FROM pg_catalog.pg_class c
        JOIN pg_catalog.pg_index i ON i.indrelid=c.oid
        JOIN pg_catalog.pg_attribute d ON d.attrelid=c.oid AND d.attname='trade_date'
        WHERE c.oid='market_bar'::regclass AND c.relkind='r' AND NOT c.relhassubclass
          AND d.atttypid='date'::regtype
          AND i.indisunique AND i.indisvalid AND i.indisready AND i.indimmediate
          AND i.indpred IS NULL AND i.indexprs IS NULL
          AND i.indnkeyatts BETWEEN 1 AND 4 AND i.indnkeyatts=(
              SELECT count(*) FROM generate_series(0,i.indnkeyatts-1) k(n)
              JOIN pg_catalog.pg_attribute a ON a.attrelid=c.oid AND a.attnum=i.indkey[k.n]
              JOIN pg_catalog.pg_opclass op ON op.oid=i.indclass[k.n]
              WHERE a.attname IN ('stock_code','trade_date','period','data_version')
                AND a.attcollation=i.indcollation[k.n] AND op.opcdefault
          )
    ) AS ok
) `

const batchColumns = `stock_code,trade_date,period,open_price,high_price,low_price,
    close_price,volume,amount,adj_factor,data_version`

const batchProjection = `stock_code,trade_date,period,
    COALESCE(open_price,0),COALESCE(high_price,0),COALESCE(low_price,0),
    COALESCE(close_price,0),COALESCE(volume,0),COALESCE(amount,0),
    COALESCE(adj_factor,0),COALESCE(data_version,'')`

func batchStatement(where string, limitArg int, guarded, observe bool) string {
	source := " FROM market_bar WHERE " + where
	ranked := fmt.Sprintf(`SELECT %s, ROW_NUMBER() OVER (PARTITION BY stock_code ORDER BY trade_date DESC) AS rn%s`, batchColumns, source)
	recent := fmt.Sprintf(" FROM (%s) ranked WHERE rn <= $%d", ranked, limitArg)
	const order = " ORDER BY stock_code,trade_date"
	if !guarded {
		return "SELECT " + batchProjection + recent + order
	}
	projection := batchProjection
	if observe {
		projection += ", direct"
	}
	// A false predicate below WindowAgg would still start that node. A
	// one-time LIMIT above it skips the entire ranked subtree (NULL = all).
	return dailyProof + `
        SELECT ` + projection + ` FROM (
            SELECT ` + batchColumns + `, true AS direct` + source + ` AND (SELECT ok FROM eligible)
            UNION ALL
            (SELECT ` + batchColumns + `, false AS direct` + recent + `
              LIMIT (SELECT CASE WHEN ok THEN 0 END FROM eligible))
        ) recent_bars` + order
}
