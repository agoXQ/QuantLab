package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
	"math"
	"slices"
)

// CheckVerifiedCoverage is opt-in for newly frozen jobs only.
func CheckVerifiedCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*CoverageDetails, error) {
	return checkCoverage(ctx, db, q, true, false, false)
}

func supplement(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, start string) (*replaydata.Sessions, error) {
	if q.DataVersion != "tushare-daily-raw-v1" {
		return nil, nil
	}
	var ready bool
	replaymetrics.Add(ctx, "supplement_queries", 1)
	if err := tx.QueryRowContext(ctx, "select to_regclass('bao_history_v1.listings') is not null and to_regclass('bao_history_v1.latest') is not null").Scan(&ready); err != nil || !ready {
		return nil, err
	}
	s := &replaydata.Sessions{}
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, err := tx.QueryContext(ctx, `
 SELECT a.stock_code,to_char(l.ipo,'YYYY-MM-DD') FROM security a JOIN bao_history_v1.listings l
 ON l.symbol=(case a.exchange when 'SSE' then 'sh.' when 'SZSE' then 'sz.' end)||a.stock_code
 WHERE a.stock_code=any($1) and a.listing_date is null AND l.ipo>$2::date`, pq.Array(q.Codes), start)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c, d string
		if err = rows.Scan(&c, &d); err != nil {
			return nil, err
		}
		if s.Listing == nil {
			s.Listing = map[string]string{}
		}
		s.Listing[c] = d
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if !slices.Contains(q.Required, "adjustment") {
		replaymetrics.Add(ctx, "supplement_queries", 1)
		r, e := tx.QueryContext(ctx, `
 SELECT a.stock_code,to_char(h.trade_date,'YYYY-MM-DD'),h.id,(h.bar->>3)::float8
 FROM bao_history_v1.latest h JOIN security a ON h.symbol=(case a.exchange when 'SSE' then 'sh.' when 'SZSE' then 'sz.' end)||a.stock_code
 JOIN trading_calendar d ON d.trade_date=h.trade_date AND d.is_open
 WHERE NOT h.is_index AND h.verdict='HALT_MATCH' AND h.gap AND h.trading=false
 AND h.evidence->>'source'='baostock' AND h.evidence->>'adjustflag'='3'
 AND h.evidence#>>'{reference,suspend_d,suspend_type}'='S'
 AND coalesce(h.evidence#>>'{reference,suspend_d,suspend_timing}','')=''
 AND (h.evidence#>>'{reference,revision_ids,suspend_d}')::bigint=(
 SELECT CASE WHEN NOT r.withdrawn THEN r.id END FROM market_ingest.daily_revision r
 WHERE r.source='daoshare' AND r.dataset='suspend_d' AND r.trade_date=h.trade_date
 AND r.visible_at<=now() ORDER BY r.visible_at DESC,r.id DESC LIMIT 1)
 AND (h.evidence->>'previous_close')::numeric=(h.bar->>3)::numeric
 AND h.trade_date BETWEEN $2::date AND $3::date AND a.stock_code=any($1)
 AND NOT EXISTS(SELECT 1 FROM market_bar b WHERE b.stock_code=a.stock_code AND b.period='day' AND b.trade_date=h.trade_date)
 AND NOT EXISTS(SELECT 1 FROM market_bar b WHERE b.stock_code=a.stock_code AND b.period='day'
 AND b.trade_date=(select max(trade_date) from trading_calendar where is_open and trade_date<h.trade_date)
 AND b.close_price IS DISTINCT FROM (h.bar->>3)::numeric)`, pq.Array(q.Codes), start, q.End)
		if e != nil {
			return nil, e
		}
		defer r.Close()
		for r.Next() {
			var c, d string
			var h replaydata.Halt
			if e = r.Scan(&c, &d, &h.ID, &h.Close); e != nil {
				return nil, e
			}
			if h.Close <= 0 || math.IsNaN(h.Close) || math.IsInf(h.Close, 0) || h.ID <= 0 {
				return nil, fmt.Errorf("invalid halt observation")
			}
			if d < s.Listing[c] {
				continue
			}
			if s.Halts == nil {
				s.Halts = map[string]map[string]replaydata.Halt{}
			}
			if s.Halts[c] == nil {
				s.Halts[c] = map[string]replaydata.Halt{}
			}
			s.Halts[c][d] = h
		}
		if e = r.Err(); e != nil {
			return nil, e
		}
	}
	if len(s.Halts)+len(s.Listing) == 0 {
		return nil, nil
	}
	return s, nil
}
func sessionDigest(c *CoverageDetails) error {
	if c.SessionsProof == nil {
		return nil
	}
	raw, err := json.Marshal(c.SessionsProof)
	if err != nil {
		return err
	}
	c.Fingerprint = fmt.Sprintf("%x", sha256.Sum256(append([]byte(c.Fingerprint), raw...)))
	return nil
}
