package svc

import (
	"context"
	"database/sql"
	"github.com/lib/pq"
	"math"
	"strings"
)

const IndexWarning = "研究模式使用事后双源核实的同日指数收盘价，仅适用于收盘后信号，不证明当日15:00已发布。"

func reconstructIndex(ctx context.Context, db *sql.DB, frontier int64, code string, q map[string]float64, ex map[string]string) (map[string]int64, error) {
	var dates, early []string
	for day, reason := range ex {
		if reason == "NO_FEED" {
			early = append(early, day)
		}
		if reason == "NOT_PUBLISHED" && q[day] == 0 {
			dates = append(dates, day)
		}
	}
	var proofs map[string]int64
	if len(early) > 0 {
		if code != "000300.SH" {
			return nil, errMissingReference
		}
		var e error
		proofs, e = pairedHistory(ctx, db, frontier, early, q, ex)
		if e != nil {
			return nil, e
		}
	}
	if len(dates) == 0 {
		return proofs, nil
	}
	var exists bool
	if err := db.QueryRowContext(ctx, "select to_regclass('bao_history_v1.latest') is not null").Scan(&exists); err != nil || !exists {
		return nil, err
	}
	ticker, exchange, ok := strings.Cut(code, ".")
	if !ok {
		return nil, errMissingReference
	}
	symbol := strings.ToLower(exchange) + "." + ticker
	rows, err := db.QueryContext(ctx, `
 SELECT to_char(trade_date,'YYYY-MM-DD'),id,(bar->>3)::float8 FROM bao_history_v1.latest h
 WHERE is_index AND symbol=$1 AND trade_date=ANY($2::date[]) AND verdict='INDEX_MATCH'
 AND EXISTS (SELECT 1 FROM jsonb_each_text(evidence#>'{reference,revision_ids}') x
 WHERE x.key in ('index_daily','index_daily_major') AND x.value::bigint between 1 and $3
 AND x.value::bigint=(SELECT CASE WHEN NOT r.withdrawn THEN r.id END
 FROM market_ingest.daily_revision r WHERE r.source='daoshare' AND r.dataset=x.key
 AND r.trade_date=h.trade_date AND r.visible_at<=now() AND r.id<=$3
 ORDER BY r.visible_at DESC,r.id DESC LIMIT 1)
 AND abs((bar->>3)::numeric-(evidence->'reference'->x.key->>'close')::numeric)<=0.0005)`, symbol, pq.Array(dates), frontier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var id int64
		var close float64
		if err = rows.Scan(&day, &id, &close); err != nil {
			return nil, err
		}
		if id <= 0 || close <= 0 || math.IsNaN(close) || math.IsInf(close, 0) || ex[day] != "NOT_PUBLISHED" {
			return nil, errMissingReference
		}
		if proofs == nil {
			proofs = map[string]int64{}
		}
		proofs[day] = id
		q[day] = close
		delete(ex, day)
	}
	return proofs, rows.Err()
}

// Paired history is available only before coverage by the original feed.
// Negative ids separate these observations from original positive revision ids.
func pairedHistory(ctx context.Context, db *sql.DB, frontier int64, dates []string, q map[string]float64, ex map[string]string) (map[string]int64, error) {
	var exists bool
	if err := db.QueryRowContext(ctx, "select to_regclass('bao_history_v1.hs300_pair') is not null").Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, errMissingReference
	}
	rows, err := db.QueryContext(ctx, `
 SELECT to_char(h.trade_date,'YYYY-MM-DD'),h.id,h.bao::float8
 FROM bao_history_v1.hs300_pair h
 WHERE h.is_open AND h.trade_date=any($1::date[]) AND h.bao>0 AND h.sina>0 AND abs(h.bao-h.sina)<=0.001
 AND NOT EXISTS (SELECT FROM market_ingest.daily_revision r WHERE r.source='daoshare'
 AND r.dataset IN ('index_daily','index_daily_major') AND r.trade_date<=h.trade_date AND r.id<=$2)`, pq.Array(dates), frontier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	proof := map[string]int64{}
	for rows.Next() {
		var date string
		var id int64
		var v float64
		if err = rows.Scan(&date, &id, &v); err != nil {
			return nil, err
		}
		if id <= 0 || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || ex[date] != "NO_FEED" {
			return nil, errMissingReference
		}
		proof[date] = -id
		q[date] = v
		delete(ex, date)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(proof) != len(dates) {
		return nil, errMissingReference
	}
	return proof, nil
}
