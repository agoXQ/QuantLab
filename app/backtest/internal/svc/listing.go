package svc

import "context"

// listingCTE resolves the same exchange-qualified IPO date for a replay,
// a forward close and SECURITY references. Older databases may lack either
// import schema. Only fixed SQL fragments are used, never caller input.
func listingCTE(ctx context.Context, db snapshotReader) (string, error) {
	var basic, bao bool
	err := db.QueryRowContext(ctx, `SELECT to_regclass('market_ingest.security_reference') IS NOT NULL,
 to_regclass('bao_history_v1.listings') IS NOT NULL`).Scan(&basic, &bao)
	if err != nil {
		return "", err
	}
	stockDates := `SELECT NULL::text AS ts_code,NULL::date AS first,NULL::date AS last WHERE false`
	if basic {
		stockDates = `SELECT ts_code,min(list_date) AS first,max(list_date) AS last
 FROM market_ingest.security_reference
 WHERE source='daoshare' AND dataset='stock_basic' AND list_date IS NOT NULL GROUP BY ts_code`
	}
	ipoDates := `SELECT NULL::text AS symbol,NULL::date AS ipo WHERE false`
	if bao {
		ipoDates = `SELECT symbol,min(ipo) AS ipo FROM bao_history_v1.listings
 GROUP BY symbol HAVING min(ipo)=max(ipo)`
	}
	// Repeated identical rows are harmless. Conflicting primary dates block
	// execution even when a secondary source has a value.
	return `WITH qualified AS (
 SELECT stock_code,exchange,asset_type,listing_date,delisting_date,
 CASE exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ'
 WHEN 'SH' THEN 'SH' WHEN 'SZ' THEN 'SZ' WHEN 'BJ' THEN 'BJ' END AS suffix
 FROM security WHERE asset_type='STOCK'
 ), listed AS (
 SELECT q.stock_code,q.exchange,q.delisting_date,
 CASE WHEN r.first<>r.last THEN NULL ELSE coalesce(r.first,q.listing_date,h.ipo) END AS listing_date
 FROM qualified q
 LEFT JOIN (` + stockDates + `) r ON r.ts_code=q.stock_code||'.'||q.suffix
 LEFT JOIN (` + ipoDates + `) h ON h.symbol=lower(q.suffix)||'.'||q.stock_code
 ) `, nil
}
