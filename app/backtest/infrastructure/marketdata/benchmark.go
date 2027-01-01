package marketdata

import (
	"context"
	"database/sql"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
)

type BenchmarkReader struct {
	DB interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	}
}

// Select the latest revision before checking its state. Filtering withdrawn
// rows earlier would silently substitute an obsolete price.
const benchmarkSQL = `
SELECT to_char(p.trade_date,'YYYY-MM-DD'),p.close
FROM market_ingest.daily_price p
LEFT JOIN LATERAL (
    SELECT id, revision_scope, withdrawn
    FROM market_ingest.daily_revision
    WHERE source='daoshare' AND dataset='index_daily' AND trade_date=p.trade_date
      AND visible_at<=statement_timestamp()
    ORDER BY visible_at DESC,id DESC LIMIT 1
) r ON true
LEFT JOIN LATERAL (
    SELECT count(*) AS n, min(CASE WHEN jsonb_typeof(payload->'close')='number'
                                      THEN (payload->>'close')::numeric END) AS price
    FROM market_ingest.daily_revision_row
    WHERE revision_id=r.id AND object_code='000300.SH'
) o ON true
WHERE p.source='daoshare' AND p.dataset='index_daily' AND p.ts_code='000300.SH'
  AND p.trade_date BETWEEN $1 AND $2
  AND r.revision_scope='full' AND NOT r.withdrawn AND o.n=1 AND o.price=p.close
  AND p.close BETWEEN 4.9406564584124654e-324::numeric AND 1.7976931348623157e308::numeric
ORDER BY p.trade_date`

func (r BenchmarkReader) Closes(ctx context.Context, from, to time.Time) ([]backtest.BenchmarkClose, error) {
	rows, e := r.DB.QueryContext(ctx, benchmarkSQL, from.Format(time.DateOnly), to.Format(time.DateOnly))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var result []backtest.BenchmarkClose
	for rows.Next() {
		var p backtest.BenchmarkClose
		if e = rows.Scan(&p.Date, &p.Close); e != nil {
			return nil, e
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
