package postgres

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/lib/pq"
	"slices"
	"time"
)

// CheckResearchCoverage uses the same calendar and versioned day bars as
// the runner. Missing rows alone are never evidence of a suspension.
func CheckResearchCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*pb.CoverageResult, error) {
	out := &pb.CoverageResult{Suggestion: "核对交易日历、历史行情与预热区间后重新预检"}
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
	var calendarOK, tradable bool
	err = db.QueryRowContext(ctx, `
 WITH prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 bounds AS (SELECT coalesce(min(trade_date),$1::date) lo,count(*) n FROM prior),
 cal AS (SELECT trade_date FROM trading_calendar,bounds WHERE is_open AND trade_date BETWEEN lo AND $2::date),
 pool AS (SELECT c.code,s.listing_date,s.delisting_date,s.id FROM unnest($4::text[]) c(code) LEFT JOIN security s ON s.stock_code=c.code),
 sample AS (
 SELECT p.code,d.trade_date,p.id IS NOT NULL AND (d.trade_date<p.listing_date OR d.trade_date>=p.delisting_date) IS TRUE AS outside,
 p.id IS NULL OR b.stock_code IS NULL OR NOT coalesce(b.open_price>0 AND b.close_price>0 AND b.low_price>0 AND b.high_price>=b.low_price AND b.volume>=0 AND (NOT $6 OR b.adj_factor>0) AND (NOT $7 OR b.amount IS NOT NULL),false) AS gap,
 b.volume=0 AS halted,b.amount IS NULL AS optional,
 md5(row(p.code,d.trade_date,p.listing_date,p.delisting_date,b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,b.adj_factor)::text) AS stamp
 FROM pool p CROSS JOIN cal d LEFT JOIN market_bar b ON b.stock_code=p.code AND b.trade_date=d.trade_date AND b.period='day' AND b.data_version=$5
 AND b.trade_date BETWEEN (SELECT lo FROM bounds) AND $2::date
 ), daily AS (
 SELECT trade_date,count(*) FILTER(WHERE outside) unlisted,count(*) FILTER(WHERE NOT outside AND gap) missing,
 count(*) FILTER(WHERE NOT outside AND NOT gap AND halted) suspended,
 count(*) FILTER(WHERE NOT outside AND NOT gap AND optional) opt,
 md5(string_agg(stamp,'' ORDER BY code)) stamp FROM sample GROUP BY trade_date)
 SELECT to_char(lo,'YYYY-MM-DD'), n=$3 AND (SELECT count(*) FROM trading_calendar WHERE trade_date BETWEEN lo AND $2::date)=($2::date-lo+1),
 coalesce(bool_or(d.unlisted+d.suspended+d.missing<cardinality($4::text[])) FILTER(WHERE d.trade_date>=$1),false),
 count(d.trade_date) FILTER(WHERE d.trade_date >=$1),coalesce(sum(unlisted),0),coalesce(sum(missing),0),coalesce(sum(suspended),0),coalesce(sum(opt),0),
 md5(coalesce(string_agg(stamp,'' ORDER BY d.trade_date),''))
 FROM bounds LEFT JOIN daily d ON true GROUP BY lo,n`, q.Start, q.End, q.Warmup, pq.Array(q.Codes), q.DataVersion, slices.Contains(q.Required, "adjustment"), slices.Contains(q.Required, "amount")).Scan(&out.WarmupStart, &calendarOK, &tradable, &out.Sessions, &out.Unlisted, &out.Missing, &out.Suspended, &out.OptionalMissing, &out.Fingerprint)
	if err != nil {
		return nil, err
	}
	switch {
	case !calendarOK || out.Sessions == 0:
		out.Reason = "CALENDAR_GAP"
	case out.Missing > 0:
		out.Reason = "PRICE_GAP"
	case !tradable:
		out.Reason = "NO_TRADABLE_SAMPLE"
	default:
		out.Ready = true
		out.Suggestion = ""
	}
	return out, nil
}
