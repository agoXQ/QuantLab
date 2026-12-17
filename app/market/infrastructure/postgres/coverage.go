package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/lib/pq"
	"slices"
	"time"
)

// CheckResearchCoverage uses the same calendar and versioned day bars as
// the runner. Missing rows alone are never evidence of a suspension.
func CheckResearchCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*pb.CoverageResult, error) {
	report, err := CheckResearchCoverageWithDetails(ctx, db, q)
	if err != nil {
		return nil, err
	}
	return report.CoverageResult, nil
}

type GapExample struct {
	Symbol string `json:"symbol"`
	Date   string `json:"date"`
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type CoverageDetails struct {
	*pb.CoverageResult
	Examples []GapExample `json:"examples,omitempty"`
}

// CheckResearchCoverageWithDetails samples at most eight missing security-days
// from the same statement snapshot as the counts. No second market scan.
func CheckResearchCoverageWithDetails(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*CoverageDetails, error) {
	var sample []byte
	out := &CoverageDetails{CoverageResult: &pb.CoverageResult{Suggestion: "核对交易日历、历史行情与预热区间后重新预检"}}
	start, e := time.Parse(time.DateOnly, q.Start)
	end, err := time.Parse(time.DateOnly, q.End)
	if db == nil || e != nil || err != nil || start.After(end) || len(q.Codes) == 0 || q.DataVersion == "" || q.Warmup < 0 {
		out.Reason = "INVALID_COVERAGE"
		return out, nil
	}
	for _, dep := range q.Required {
		if !slices.Contains([]string{"price", "volume", "amount", "adjustment"}, dep) {
			out.Reason = "DEPENDENCY_UNVERIFIED"
			return out, nil
		}
	}
	var enoughHistory, calendarOK, tradable bool
	err = db.QueryRowContext(ctx, `
 WITH prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 bounds AS (SELECT coalesce(min(trade_date),$1::date) lo,count(*) n FROM prior),
 cal AS (SELECT trade_date FROM trading_calendar,bounds WHERE is_open AND trade_date BETWEEN lo AND $2::date),
 pool AS (SELECT c.code,s.listing_date,s.delisting_date,s.id FROM unnest($4::text[]) c(code) LEFT JOIN security s ON s.stock_code=c.code),
 sample AS (
 SELECT p.code,d.trade_date,p.id IS NOT NULL AND (d.trade_date<p.listing_date OR d.trade_date>=p.delisting_date) IS TRUE AS outside,
 CASE WHEN p.id IS NULL THEN 'security'
 WHEN b.stock_code IS NULL THEN 'bar'
 WHEN (b.open_price>0) IS NOT TRUE THEN 'open'
 WHEN (b.close_price>0) IS NOT TRUE THEN 'close'
 WHEN (b.low_price>0) IS NOT TRUE THEN 'low'
 WHEN (b.high_price>=b.low_price) IS NOT TRUE THEN 'high'
 WHEN (b.volume>=0) IS NOT TRUE THEN 'volume'
 WHEN $6 AND (b.adj_factor>0) IS NOT TRUE THEN 'adj_factor'
 WHEN $7 AND b.amount IS NULL THEN 'amount' END AS gap,
 b.volume=0 AS halted,b.amount IS NULL AS optional,
 md5(row(p.code,d.trade_date,p.listing_date,p.delisting_date,b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,b.adj_factor)::text) AS stamp
 FROM pool p CROSS JOIN cal d LEFT JOIN market_bar b ON b.stock_code=p.code AND b.trade_date=d.trade_date AND b.period='day' AND b.data_version=$5
 AND b.trade_date BETWEEN (SELECT lo FROM bounds) AND $2::date
 ), daily AS (
 SELECT trade_date,count(*) FILTER(WHERE outside) unlisted,count(*) FILTER(WHERE NOT outside AND gap IS NOT NULL) missing,
 count(*) FILTER(WHERE NOT outside AND gap IS NULL AND halted) suspended,
 count(*) FILTER(WHERE NOT outside AND gap IS NULL AND optional) opt,
 (array_agg(json_build_object('symbol',code,'date',to_char(trade_date,'YYYY-MM-DD'),'field',gap,
 'reason',CASE gap WHEN 'security' THEN 'UNKNOWN_SECURITY' WHEN 'bar' THEN 'MISSING_BAR'
 WHEN 'adj_factor' THEN 'INVALID_ADJUSTMENT' WHEN 'amount' THEN 'MISSING_AMOUNT' ELSE 'INVALID_FIELD' END)
 ORDER BY code) FILTER(WHERE NOT outside AND gap IS NOT NULL))[1:8] AS examples,
 md5(string_agg(stamp,'' ORDER BY code)) stamp FROM sample GROUP BY trade_date)
 SELECT to_char(lo,'YYYY-MM-DD'), n=$3, (SELECT count(*) FROM trading_calendar WHERE trade_date BETWEEN lo AND $2::date)=($2::date-lo+1),
 coalesce(bool_or(d.unlisted+d.suspended+d.missing<cardinality($4::text[])) FILTER(WHERE d.trade_date>=$1),false),
 count(d.trade_date) FILTER(WHERE d.trade_date >=$1),coalesce(sum(unlisted),0),coalesce(sum(missing),0),coalesce(sum(suspended),0),coalesce(sum(opt),0),
 md5(coalesce(string_agg(stamp,'' ORDER BY d.trade_date),'')),
 to_json((array_agg(to_json(examples) ORDER BY d.trade_date) FILTER(WHERE missing>0))[1:8])
 FROM bounds LEFT JOIN daily d ON true GROUP BY lo,n`, q.Start, q.End, q.Warmup, pq.Array(q.Codes), q.DataVersion, slices.Contains(q.Required, "adjustment"), slices.Contains(q.Required, "amount")).Scan(&out.WarmupStart, &enoughHistory, &calendarOK, &tradable, &out.Sessions, &out.Unlisted, &out.Missing, &out.Suspended, &out.OptionalMissing, &out.Fingerprint, &sample)
	if err != nil {
		return nil, err
	}
	if enoughHistory && !calendarOK && out.Sessions > 0 {
		calendarOK, err = verifySparseCalendar(ctx, db, out.WarmupStart, q.End)
		if err != nil {
			return nil, err
		}
	}
	switch {
	case !enoughHistory || !calendarOK || out.Sessions == 0:
		out.Reason = "CALENDAR_GAP"
	case out.Missing > 0:
		out.Reason = "PRICE_GAP"
		var days [][]GapExample
		if err := json.Unmarshal(sample, &days); err != nil {
			return nil, err
		}
		for _, day := range days {
			out.Examples = append(out.Examples, day[:min(len(day), 8-len(out.Examples))]...)
			if len(out.Examples) == 8 {
				break
			}
		}

	case !tradable:
		out.Reason = "NO_TRADABLE_SAMPLE"
	default:
		out.Ready = true
		out.Suggestion = ""
	}
	return out, nil
}

// Some installations materialize only open days. Require one authoritative
// boolean per calendar date and exact agreement on all open days. Never fill
// a missing session, infer weekends, or manufacture a price bar.
func verifySparseCalendar(ctx context.Context, db *sql.DB, start, end string) (bool, error) {
	var ok bool
	err := db.QueryRowContext(ctx, `SELECT to_regclass('market_ingest.daily_revision') IS NOT NULL
 AND to_regclass('market_ingest.daily_revision_row') IS NOT NULL`).Scan(&ok)
	if err != nil || !ok {
		return false, err
	}
	err = db.QueryRowContext(ctx, `
 WITH latest AS MATERIALIZED (
 SELECT DISTINCT ON(trade_date) trade_date,id,withdrawn
 FROM market_ingest.daily_revision
 WHERE source='daoshare' AND dataset='trade_cal' AND visible_at<=now()
 AND trade_date BETWEEN $1::date AND $2::date
 ORDER BY trade_date,visible_at DESC,id DESC
 ), evidence AS (
 SELECT l.trade_date,l.withdrawn,o.payload->'is_open' AS opened,c.is_open
 FROM latest l
 LEFT JOIN LATERAL (SELECT payload FROM market_ingest.daily_revision_row
 WHERE revision_id=l.id LIMIT 2) o ON true
 LEFT JOIN trading_calendar c ON c.trade_date=l.trade_date
 )
 SELECT count(DISTINCT trade_date)=$2::date-$1::date+1 AND count(*)=count(DISTINCT trade_date)
 AND coalesce(bool_and(withdrawn IS FALSE AND opened IS NOT DISTINCT FROM to_jsonb(coalesce(is_open,false))),false)
 FROM evidence`, start, end).Scan(&ok)
	return ok, err
}
