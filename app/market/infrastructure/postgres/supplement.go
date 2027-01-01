package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

// CheckVerifiedCoverage is opt-in for newly frozen jobs only.
func CheckVerifiedCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*CoverageDetails, error) {
	return checkCoverage(ctx, db, q, true, false, false)
}

func supplement(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, start string, withOpening bool) (*replaydata.Sessions, error) {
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
			recordHalt(s, c, d, h)
		}
		if e = r.Err(); e != nil {
			return nil, e
		}
		if sha := haltArchive(ctx); withOpening && sha != "" {
			if err := addArchivedHalts(ctx, tx, q, start, s, sha); err != nil {
				return nil, err
			}
		}
		if withOpening && venueVersion(ctx) >= chainVersion && timeline(ctx) == nil {
			if err := extendHaltChains(ctx, tx, q, start, s); err != nil {
				return nil, err
			}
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

var loadHaltBook = replaydata.Retired

// Archives provide observations only. They never change membership or supply trades.
func haltArchive(ctx context.Context) string {
	if venueVersion(ctx) < sessionVersion || timeline(ctx) != nil {
		return ""
	}
	return os.Getenv("QL_RETIRED_SHA")
}

func sessionScope(ctx context.Context) string {
	return fmt.Sprintf("/venues-v%d/%s", venueVersion(ctx), haltArchive(ctx))
}

func recordHalt(s *replaydata.Sessions, c, d string, h replaydata.Halt) {
	if s.Halts == nil {
		s.Halts = map[string]map[string]replaydata.Halt{}
	}
	if s.Halts[c] == nil {
		s.Halts[c] = map[string]replaydata.Halt{}
	}
	s.Halts[c][d] = h
}

func addArchivedHalts(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, start string, s *replaydata.Sessions, sha string) error {
	book, err := loadHaltBook(sha)
	if err != nil {
		return err
	}
	var codes, days, first []string
	var prices []float64
	for _, code := range q.Codes {
		member, ok := book[code]
		if !ok || member.Last != "" {
			continue
		}
		for day, b := range member.Bars {
			if b.Status != "dual" || day < start || day > q.End || s.Halts[code][day].ID != 0 {
				continue
			}
			codes = append(codes, code)
			days = append(days, day)
			first = append(first, member.First)
			prices = append(prices, b.Close)
		}
	}
	if len(days) == 0 {
		return nil
	}
	// Select the latest revision before checking withdrawals. A second event
	// (including a same-day resumption) invalidates the entire security-day.
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, err := tx.QueryContext(ctx, `
 WITH versions AS MATERIALIZED (
 SELECT DISTINCT ON (dataset,trade_date) dataset,trade_date,id,withdrawn,revision_scope
 FROM market_ingest.daily_revision WHERE source='daoshare' AND dataset IN ('suspend_d','daily')
 AND visible_at<=now() AND trade_date BETWEEN $5 AND $6
 ORDER BY dataset,trade_date,visible_at DESC,id DESC),
 candidates AS MATERIALIZED (
 SELECT c.*,a.stock_code||case a.exchange when 'SSE' then '.SH' else '.SZ' end obj,
 (case a.exchange when 'SSE' then 'sh.' else 'sz.' end)||a.stock_code symbol
 FROM unnest($1::text[],$2::date[],$3::date[],$4::numeric[]) c(code,d,ipo,price)
 JOIN security a ON a.stock_code=c.code AND a.asset_type='STOCK' AND a.exchange IN ('SSE','SZSE')
 JOIN trading_calendar t ON t.trade_date=c.d AND t.is_open
 WHERE (a.listing_date IS NULL OR a.listing_date=c.ipo) AND (a.delisting_date IS NULL OR c.d<a.delisting_date))
 SELECT c.code,to_char(c.d,'YYYY-MM-DD'),v.id,c.price,to_char(p.prev,'YYYY-MM-DD'),
 coalesce(b.close_price=c.price AND b.volume>0,false)
 FROM candidates c
 JOIN versions v ON v.trade_date=c.d AND v.dataset='suspend_d' AND NOT v.withdrawn AND v.revision_scope='full' AND v.id>0
 LEFT JOIN versions dv ON dv.trade_date=c.d AND dv.dataset='daily' AND NOT dv.withdrawn
 JOIN LATERAL (SELECT count(*) n,bool_and(payload->>'ts_code'=c.obj AND payload->>'trade_date'=to_char(c.d,'YYYYMMDD')
 AND payload->>'suspend_type'='S' AND coalesce(payload->>'suspend_timing','')='') ok
 FROM market_ingest.daily_revision_row WHERE revision_id=v.id AND object_code=c.obj) e ON e.n=1 AND e.ok
 JOIN LATERAL (SELECT max(trade_date) prev FROM trading_calendar WHERE is_open AND trade_date<c.d) p ON p.prev IS NOT NULL
 LEFT JOIN market_bar b ON b.stock_code=c.code AND b.period='day' AND b.trade_date=p.prev AND b.data_version=$7
 -- Keep the lookup inside the indexed security-day, even when the planner
 -- underestimates the number of matched suspensions.
 LEFT JOIN LATERAL (SELECT id,trading,verdict,bar FROM bao_history_v1.latest
 WHERE symbol=c.symbol AND trade_date=c.d LIMIT 1) h ON true
 LEFT JOIN bao_history_v1.listings l ON l.symbol=c.symbol
 WHERE (l.ipo IS NULL OR l.ipo=c.ipo)
 AND (h.id IS NULL OR (NOT h.trading AND h.verdict='HALT_OBSERVED' AND (h.bar->>3)::numeric=c.price))
 AND NOT EXISTS(SELECT FROM market_bar m WHERE m.stock_code=c.code AND m.period='day' AND m.trade_date=c.d)
 AND NOT EXISTS(SELECT FROM market_ingest.daily_revision_row x WHERE x.object_code=c.obj
 AND x.revision_id=dv.id)
 ORDER BY c.code,c.d`, pq.Array(codes), pq.Array(days), pq.Array(first), pq.Array(prices), start, q.End, q.DataVersion)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var code, day, prev string
		var anchored bool
		h := replaydata.Halt{Archive: true}
		if err := rows.Scan(&code, &day, &h.ID, &h.Close, &prev, &anchored); err != nil {
			return err
		}
		// Only an actual prior close or a confirmed halt on the immediately
		// preceding open day can carry the valuation forward.
		if !anchored && s.Halts[code][prev].Close != h.Close {
			continue
		}
		recordHalt(s, code, day, h)
		s.HaltArchiveSHA = sha
	}
	return rows.Err()
}
