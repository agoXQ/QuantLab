package dataport

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	ev "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/lib/pq"
)

// Resolve each dataset revision before selecting symbols. A withdrawn or
// replaced batch must never resurrect an older quote for a missing symbol.
const screenReferenceSQL = `
WITH latest AS MATERIALIZED (
 SELECT DISTINCT ON (trade_date,dataset) id,trade_date,dataset,withdrawn
 FROM market_ingest.daily_revision
 WHERE source='daoshare' AND id<=$1 AND visible_at<=$2 AND trade_date=ANY($3::date[])
 AND dataset IN ('daily','index_daily','index_daily_major','trade_cal','suspend_d')
 ORDER BY trade_date,dataset,visible_at DESC,id DESC
)
SELECT to_char(r.trade_date,'YYYY-MM-DD'), r.dataset, o.object_code,
 CASE WHEN r.dataset='trade_cal' THEN (o.payload->>'is_open'='false')::int::float8
      WHEN r.dataset='suspend_d' THEN (o.payload->>'suspend_type'='S')::int::float8
      ELSE (o.payload->>'close')::float8 END
FROM latest r JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id
WHERE NOT r.withdrawn AND o.object_code=ANY($4::text[])`

func (p *RepositoryDataPort) LoadScreenReferences(ctx context.Context, asOf time.Time, keys, dates []string) (map[string]map[string]float64, error) {
	if p.dailyFieldsDB == nil || ev.DailySnapshot(ctx) == "" {
		return nil, fmt.Errorf("REFERENCE_UNVERIFIED")
	}
	id, err := ingest.ResolveSnapshot(ctx, p.dailyFieldsDB, ingest.DailySource, ev.DailySnapshot(ctx))
	if err != nil {
		return nil, err
	}
	trade, cutoff := dailyQueryTime(ctx, asOf)
	codes := []string{"SSE", "SZSE", "BSE"}
	result := make(map[string]map[string]float64)
	for _, key := range keys {
		_, code, _ := strings.Cut(key, ":")
		codes = append(codes, code)
		result[key] = map[string]float64{}
	}
	rows, err := p.dailyFieldsDB.QueryContext(ctx, screenReferenceSQL, id, cutoff, pq.Array(dates), pq.Array(codes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	closed := map[string]bool{}
	for rows.Next() {
		var date, dataset, code string
		var value *float64
		if err := rows.Scan(&date, &dataset, &code, &value); err != nil {
			return nil, err
		}
		if value == nil {
			continue
		}
		key := "equity:" + code
		switch dataset {
		case "trade_cal", "suspend_d":
			if *value == 1 {
				closed[code+date] = true
			}
			continue
		case "index_daily", "index_daily_major":
			key = "index:" + code
		}
		if quotes := result[key]; quotes != nil {
			if old, ok := quotes[date]; (ok && old != *value) || !(*value > 0) || math.IsInf(*value, 0) {
				return nil, fmt.Errorf("REFERENCE_CONFLICT: %s %s", key, date)
			}
			quotes[date] = *value
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, key := range keys {
		kind, code, _ := strings.Cut(key, ":")
		_, suffix, _ := strings.Cut(code, ".")
		exchange := map[string]string{"SH": "SSE", "SZ": "SZSE", "BJ": "BSE"}[suffix]
		for _, d := range dates {
			if d > trade.Format(time.DateOnly) {
				return nil, fmt.Errorf("REFERENCE_UNVERIFIED: %s", d)
			}
			if closed[exchange+d] || kind == "equity" && closed[code+d] {
				result[key][d] = 0
			} else if result[key][d] == 0 {
				return nil, fmt.Errorf("REFERENCE_GAP: %s %s", key, d)
			}
		}
	}
	return result, nil
}
