package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

// Recheck only unresolved observations and archive runs straddling the
// warmup boundary. Read the preceding sessions as proof, never as strategy data.
func extendHaltChains(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, start string, s *replaydata.Sessions) error {
	sha := haltArchive(ctx)
	var book replaydata.RetiredBook
	var codes, dates []string
	if sha != "" {
		var err error
		book, err = loadHaltBook(sha)
		if err != nil {
			return err
		}
		for _, c := range q.Codes {
			m := book[c]
			if m.Last != "" || m.Bars[start].Status != "dual" || s.Halts[c][start].ID != 0 {
				continue
			}
			for d, b := range m.Bars {
				if d >= start && d <= q.End && b.Status == "dual" && s.Halts[c][d].ID == 0 {
					codes = append(codes, c)
					dates = append(dates, d)
				}
			}
		}
	}
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rows, err := tx.QueryContext(ctx, haltChainSQL, pq.Array(q.Codes), start, q.End, q.DataVersion, pq.Array(codes), pq.Array(dates))
	if err != nil {
		return err
	}
	defer rows.Close()
	var current, level string
	var ok, archived bool
	proof := sha256.New()
	for rows.Next() {
		var code, anchor, day, factor, first string
		var price float64
		var observed, revision, factorRev, dailyRev int64
		var full, flat bool
		if err := rows.Scan(&code, &anchor, &day, &price, &first, &factor, &factorRev, &dailyRev, &revision, &full, &observed, &flat); err != nil {
			return err
		}
		if current != code+anchor {
			current = code + anchor
			ok = day == anchor && price > 0 && factor != "" && anchor >= first
			archived = false
			level = factor
			proof.Reset()
			fmt.Fprintf(proof, "%s/%s/%g/%s/%d", code, anchor, price, level, factorRev)
			continue
		}
		// Once broken, a chain cannot restart until the next real trade.
		ok = ok && full && factor == level
		if !ok {
			continue
		}
		h := s.Halts[code][day]
		switch {
		case h.ID > 0:
			ok = h.Close == price
		case observed > 0:
			ok = flat
			h = replaydata.Halt{ID: observed, Close: price}
		default:
			m := book[code]
			b := m.Bars[day]
			ok = m.Last == "" && (first == "" || m.First == first) && m.First <= anchor && b.Status == "dual" && b.Close == price
			h = replaydata.Halt{ID: revision, Close: price, Archive: true}
		}
		if !ok {
			continue
		}
		archived = archived || h.Archive
		fmt.Fprintf(proof, "/%s/%d/%d/%d/%d/%t", day, factorRev, dailyRev, revision, h.ID, h.Archive)
		if day < start || s.Halts[code][day].ID != 0 {
			continue
		}
		h.ChainProof = fmt.Sprintf("%x", proof.Sum(nil))
		if archived {
			s.HaltArchiveSHA = sha
		}
		recordHalt(s, code, day, h)
	}
	return rows.Err()
}

// Every open day must survive the left joins. Missing proof breaks the run.
// Select the latest revision before checking withdrawals and completeness.
const haltChainSQL = `
WITH targets AS MATERIALIZED (
 SELECT * FROM unnest($5::text[],$6::date[]) u(code,d)
 UNION ALL
 SELECT substr(symbol,4),trade_date FROM bao_history_v1.latest
 WHERE verdict='HALT_OBSERVED' AND gap AND NOT trading AND NOT is_index
 AND trade_date BETWEEN $2 AND $3 AND substr(symbol,4)=any($1::text[])
 AND evidence->>'previous_close' IS NULL
), spans AS MATERIALIZED (
 SELECT t.code,b.trade_date anchor,b.close_price price,max(t.d) last
 FROM targets t
 JOIN LATERAL (SELECT trade_date,close_price,volume FROM market_bar
 WHERE stock_code=t.code AND period='day' AND data_version=$4 AND trade_date<t.d
 ORDER BY trade_date DESC LIMIT 1) b ON b.volume>0 AND b.close_price>0
 GROUP BY t.code,b.trade_date,b.close_price
), sessions AS MATERIALIZED (
 SELECT p.*,d.trade_date dt,a.listing_date,a.delisting_date,
 p.code||case a.exchange when 'SSE' then '.SH' else '.SZ' end obj,
 (case a.exchange when 'SSE' then 'sh.' else 'sz.' end)||p.code symbol
 FROM spans p JOIN security a ON a.stock_code=p.code AND a.exchange IN ('SSE','SZSE') AND to_jsonb(a)->>'asset_type'='STOCK'
 JOIN trading_calendar d ON d.is_open AND d.trade_date BETWEEN p.anchor AND p.last
), versions AS MATERIALIZED (
 SELECT DISTINCT ON (dataset,trade_date) dataset,trade_date,id,withdrawn,coalesce(to_jsonb(r)->>'revision_scope','full') scope
 FROM market_ingest.daily_revision r WHERE source='daoshare' AND dataset IN ('daily','adj_factor','suspend_d')
 AND visible_at<=now() AND trade_date IN (SELECT dt FROM sessions)
 ORDER BY dataset,trade_date,visible_at DESC,id DESC
)
SELECT c.code,to_char(anchor,'YYYY-MM-DD'),to_char(dt,'YYYY-MM-DD'),price,
 coalesce(to_char(coalesce(c.listing_date,l.ipo),'YYYY-MM-DD'),''),
 coalesce(f.factor,''),coalesce(a.id,0),coalesce(v.id,0),coalesce(s.id,0),
 coalesce(e.full_day AND v.id>0 AND s.id>0 AND (c.delisting_date IS NULL OR dt<c.delisting_date)
 AND NOT EXISTS(SELECT FROM market_bar WHERE stock_code=c.code AND period='day' AND trade_date=dt)
 AND NOT EXISTS(SELECT FROM market_ingest.daily_revision_row WHERE revision_id=v.id AND object_code=c.obj),false),
 coalesce(h.id,0),
 coalesce(h.verdict='HALT_OBSERVED' AND NOT h.is_index AND h.gap AND NOT h.trading
 AND h.evidence->>'source'='baostock' AND h.evidence->>'adjustflag'='3' AND h.evidence->>'previous_close' IS NULL
 AND h.evidence#>>'{reference,suspend_d,suspend_type}'='S' AND coalesce(h.evidence#>>'{reference,suspend_d,suspend_timing}','')=''
 AND h.evidence#>>'{reference,revision_ids,suspend_d}'=s.id::text
 AND jsonb_array_length(h.bar)=6 AND (h.bar->>0)::numeric=price AND (h.bar->>1)::numeric=price
 AND (h.bar->>2)::numeric=price AND (h.bar->>3)::numeric=price
 AND coalesce((h.bar->>4)::numeric,0)=0 AND coalesce((h.bar->>5)::numeric,0)=0,false)
FROM sessions c
LEFT JOIN bao_history_v1.listings l ON l.symbol=c.symbol
LEFT JOIN versions a ON a.trade_date=dt AND a.dataset='adj_factor' AND NOT a.withdrawn AND a.scope='full'
LEFT JOIN versions s ON s.trade_date=dt AND s.dataset='suspend_d' AND NOT s.withdrawn AND s.scope='full'
LEFT JOIN versions v ON v.trade_date=dt AND v.dataset='daily' AND NOT v.withdrawn AND v.scope='full'
LEFT JOIN LATERAL (SELECT min(trim_scale((payload->>'adj_factor')::numeric)::text) factor
 FROM market_ingest.daily_revision_row WHERE revision_id=a.id AND object_code=c.obj
 HAVING count(*)=1 AND bool_and(payload->>'ts_code'=c.obj AND payload->>'trade_date'=to_char(dt,'YYYYMMDD')
 AND (payload->>'adj_factor')::numeric>0)) f ON true
LEFT JOIN LATERAL (SELECT count(*)=1 AND bool_and(payload->>'ts_code'=c.obj AND payload->>'trade_date'=to_char(dt,'YYYYMMDD')
 AND payload->>'suspend_type'='S' AND coalesce(payload->>'suspend_timing','')='') full_day
 FROM market_ingest.daily_revision_row WHERE revision_id=s.id AND object_code=c.obj) e ON true
LEFT JOIN LATERAL (SELECT * FROM bao_history_v1.latest WHERE symbol=c.symbol AND trade_date=dt LIMIT 1) h ON true
ORDER BY c.code,anchor,dt`
