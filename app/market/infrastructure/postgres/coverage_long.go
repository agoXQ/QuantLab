package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/lib/pq"
)

// For large multi-year ranges keep the legacy day-based plan: an ordered
// security scan over millions of date-clustered rows causes random I/O.
// Merge two bits per sorted code across days: missing and tradable.
func scanLongCoverage(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, out *CoverageDetails) error {
	var codes []string
	var sample []byte
	var flags string
	err := tx.QueryRowContext(ctx, `
 WITH prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 bounds AS (SELECT coalesce(min(trade_date),$1::date) lo,count(*) n FROM prior),
 cal AS (SELECT trade_date FROM trading_calendar,bounds WHERE is_open AND trade_date BETWEEN lo AND $2::date),
 pool AS NOT MATERIALIZED (SELECT c.code,s.listing_date,s.delisting_date,s.id FROM unnest($4::text[]) c(code) LEFT JOIN security s ON s.stock_code=c.code),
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
 string_agg(CASE WHEN outside THEN '00' WHEN gap IS NOT NULL THEN '10' WHEN NOT halted AND trade_date>=$1::date THEN '01' ELSE '00' END,'' ORDER BY code)::varbit flags,
 md5(string_agg(stamp,'' ORDER BY code)) stamp FROM sample GROUP BY trade_date)
 SELECT array(SELECT code FROM pool ORDER BY code), (bit_or(flags))::text,
 sum(unlisted),sum(missing),sum(suspended),sum(opt),
 md5(string_agg(stamp,'' ORDER BY trade_date)),
 to_json((array_agg(to_json(examples) ORDER BY trade_date) FILTER(WHERE missing>0))[1:8])
 FROM daily`, q.Start, q.End, q.Warmup, pq.Array(q.Codes), q.DataVersion, slices.Contains(q.Required, "adjustment"), slices.Contains(q.Required, "amount")).Scan(pq.Array(&codes), &flags, &out.Unlisted, &out.Missing, &out.Suspended, &out.OptionalMissing, &out.Fingerprint, &sample)
	if err != nil {
		return err
	}
	if len(flags) != 2*len(codes) {
		return fmt.Errorf("coverage code count mismatch")
	}
	for i, code := range codes {
		if flags[i*2] == '1' {
			out.MissingCodes = append(out.MissingCodes, code)
		}
		if flags[i*2+1] == '1' {
			out.TradableCodes = append(out.TradableCodes, code)
		}
	}
	out.MissingCodes = slices.Compact(out.MissingCodes)
	out.TradableCodes = slices.Compact(out.TradableCodes)
	if out.Missing > 0 {
		var days [][]GapExample
		if err := json.Unmarshal(sample, &days); err != nil {
			return err
		}
		for _, day := range days {
			out.Examples = append(out.Examples, day[:min(len(day), 8-len(out.Examples))]...)
		}
	}
	return nil
}
