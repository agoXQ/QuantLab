package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/lib/pq"
)

type Dashboard struct{ DB *sql.DB }

func (d Dashboard) query(ctx context.Context, query string, args ...any) (json.RawMessage, error) {
	var out []byte
	err := d.DB.QueryRowContext(ctx, query, args...).Scan(&out)
	return out, err
}

const snapshotDate = `
WITH selected AS (
	SELECT coalesce(nullif($1,'')::date,(SELECT max(trade_date)
		FROM market_ingest.market_overview WHERE source='daoshare')) AS day
)`

const quoteColumns = `p.ts_code AS code, coalesce(r.name,p.ts_code) AS name,
	p.open,p.high,p.low,p.close,p.pre_close,p.pct_chg,p.vol*100 AS volume,p.amount*1000 AS amount,
	m.turnover_rate,m.pe_ttm,m.pb,m.ps_ttm,m.dv_ratio,
	m.total_mv*10000 AS market_cap,m.circ_mv*10000 AS float_market_cap`

const quoteJoins = `
	LEFT JOIN LATERAL (SELECT name FROM market_ingest.security_reference
		WHERE source=p.source AND dataset='stock_basic' AND ts_code=p.ts_code AND (list_date IS NULL OR list_date<=p.trade_date)
		ORDER BY list_date DESC NULLS LAST, refreshed_at DESC, list_status LIMIT 1) r ON true
	LEFT JOIN market_ingest.stock_daily_metric m
		ON m.source=p.source AND m.trade_date=p.trade_date AND m.ts_code=p.ts_code`

func (d Dashboard) Overview(ctx context.Context, date string) (json.RawMessage, error) {
	return d.query(ctx, snapshotDate+`
		SELECT jsonb_build_object(
			'date', s.day, 'source','daoshare', 'updated_at', b.last_success_at,
			'status', CASE WHEN o.trade_date IS NULL THEN 'missing' WHEN b.status<>'complete' THEN 'stale' ELSE 'ready' END,
			'breadth', CASE WHEN o.trade_date IS NOT NULL THEN to_jsonb(o)-'source'-'trade_date' END,
			'previous_date',prev.trade_date,
			'amount_change_pct',100*(o.amount_yuan/nullif(prev.amount_yuan,0)-1),
			'indices',coalesce((SELECT jsonb_agg(to_jsonb(i) ORDER BY i.code) FROM (
				SELECT ts_code AS code,close,pct_chg FROM market_ingest.daily_price
				WHERE source='daoshare' AND dataset='index_daily' AND ts_code NOT IN ('000905.SH','000852.SH') AND trade_date=s.day) i),'[]'),
			'active',coalesce((SELECT jsonb_agg(to_jsonb(a) ORDER BY a.amount DESC NULLS LAST,a.code) FROM (
				SELECT `+quoteColumns+` FROM market_ingest.daily_price p `+quoteJoins+`
				WHERE p.source='daoshare' AND p.dataset='daily' AND p.trade_date=s.day
				ORDER BY p.amount DESC NULLS LAST,p.ts_code LIMIT 8) a),'[]'))
		FROM selected s
		LEFT JOIN market_ingest.market_overview o ON o.source='daoshare' AND o.trade_date=s.day
		LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='daily' AND b.trade_date=s.day
		LEFT JOIN LATERAL (SELECT trade_date,amount_yuan FROM market_ingest.market_overview
			WHERE source='daoshare' AND trade_date<s.day ORDER BY trade_date DESC LIMIT 1) prev ON true`, date)
}

func (d Dashboard) Turnover(ctx context.Context, date string, page int32) (json.RawMessage, error) {
	const pageSize = 20
	return d.query(ctx, snapshotDate+`, ranked_page AS (
  SELECT p.* FROM selected s JOIN market_ingest.daily_price p
    ON p.source='daoshare' AND p.dataset='daily' AND p.trade_date=s.day
  ORDER BY p.amount DESC NULLS LAST,p.ts_code LIMIT $2 OFFSET $3
 )
 SELECT jsonb_build_object('date',s.day,'source','daoshare','updated_at',b.last_success_at,
  'status',CASE WHEN o.trade_date IS NULL THEN 'missing' WHEN b.status IS DISTINCT FROM 'complete' THEN 'stale' ELSE 'ready' END,
  'total',coalesce(o.stock_count,0),'page_size',$2::integer,
  'items',coalesce((SELECT jsonb_agg(to_jsonb(q) ORDER BY q.amount DESC NULLS LAST,q.code)
   FROM (SELECT `+quoteColumns+` FROM ranked_page p `+quoteJoins+`) q),'[]'))
 FROM selected s
 LEFT JOIN market_ingest.market_overview o ON o.source='daoshare' AND o.trade_date=s.day
 LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='daily' AND b.trade_date=s.day`, date, pageSize, (page-1)*pageSize)
}

func (d Dashboard) Quotes(ctx context.Context, date string, codes []string) (json.RawMessage, error) {
	return d.query(ctx, snapshotDate+`, quotes AS (
		SELECT DISTINCT ON (requested.ordinality) requested.ordinality AS ordinal,`+quoteColumns+`,
			f.net_amount,f.net_amount_rate,td.inner_volume,td.outer_volume
		FROM selected s CROSS JOIN unnest($2::text[]) WITH ORDINALITY requested(code, ordinality)
		JOIN market_ingest.daily_price p ON p.source='daoshare' AND p.dataset='daily' AND p.trade_date=s.day
			AND (p.ts_code=requested.code OR split_part(p.ts_code,'.',1)=requested.code)
		`+quoteJoins+`
		LEFT JOIN market_ingest.money_flow f ON f.source=p.source AND f.scope='moneyflow_dc'
			AND f.trade_date=p.trade_date AND f.code=p.ts_code
		LEFT JOIN market_ingest.stock_trade_direction td
			ON td.source=p.source AND td.trade_date=p.trade_date AND td.ts_code=p.ts_code
		ORDER BY requested.ordinality,p.ts_code
	)
	SELECT jsonb_build_object('date',s.day,'source','daoshare','items',
		coalesce((SELECT jsonb_agg(to_jsonb(q)-'ordinal' ORDER BY q.ordinal) FROM quotes q),'[]'))
	FROM selected s`, date, pq.Array(codes))
}

const sectorColumns = `p.ts_code AS code, coalesce(l.name,p.ts_code) AS name,
	coalesce(l.idx_type,p.category) AS category,p.close,p.pct_change AS pct_chg,p.amount, f.net_amount,
	CASE WHEN l.trade_date=p.trade_date THEN l.up_num END AS up_count,
	CASE WHEN l.trade_date=p.trade_date THEN l.down_num END AS down_count`

const sectorLabel = `
	LEFT JOIN LATERAL (SELECT trade_date,name,idx_type,up_num,down_num FROM market_ingest.sector_label
		WHERE source=p.source AND ts_code=p.ts_code AND trade_date<=p.trade_date
		ORDER BY trade_date DESC LIMIT 1) l ON true
 LEFT JOIN market_ingest.money_flow f ON f.source=p.source AND f.scope='moneyflow_ind_dc'
  AND f.trade_date=p.trade_date AND f.code=p.ts_code`

func (d Dashboard) Sectors(ctx context.Context, date string) (json.RawMessage, error) {
	return d.query(ctx, `
	WITH selected AS (
		SELECT coalesce(nullif($1,'')::date, (
			SELECT max(trade_date) FROM market_ingest.sector_daily
			WHERE source='daoshare'
		)) AS day
	)
	SELECT jsonb_build_object('date',s.day,'source','daoshare','updated_at',b.last_success_at,
		'status',coalesce(b.status,'missing'),
		'items',coalesce((SELECT jsonb_agg(to_jsonb(q) ORDER BY q.pct_chg DESC NULLS LAST,q.code)
			FROM (SELECT `+sectorColumns+` FROM market_ingest.sector_daily p `+sectorLabel+`
			WHERE p.source='daoshare' AND p.trade_date=s.day) q),'[]'))
	FROM selected s LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='dc_daily' AND b.trade_date=s.day`, date)
}

func (d Dashboard) Sector(ctx context.Context, date, code string) (json.RawMessage, error) {
	return d.query(ctx, `
	WITH selected AS (
		SELECT coalesce(nullif($1,'')::date, (
			SELECT max(trade_date) FROM market_ingest.sector_daily
			WHERE source='daoshare' AND ts_code=$2
		)) AS day
	)
	SELECT jsonb_build_object('date',s.day,'source','daoshare',
		'sector',(SELECT to_jsonb(q) FROM (SELECT `+sectorColumns+`
			FROM market_ingest.sector_daily p `+sectorLabel+`
			WHERE p.source='daoshare' AND p.trade_date=s.day AND p.ts_code=$2) q),
		'member_status',CASE WHEN NOT EXISTS (SELECT 1 FROM market_ingest.sector_member m
			WHERE m.source='daoshare' AND m.trade_date=s.day AND m.ts_code=$2) THEN 'missing'
			ELSE coalesce(b.status,'missing') END,
		'history',coalesce((SELECT jsonb_agg(to_jsonb(t) ORDER BY t.trade_date) FROM (
			SELECT trade_date,close,pct_change AS pct_chg FROM market_ingest.sector_daily
			WHERE source='daoshare' AND ts_code=$2 AND trade_date<=s.day ORDER BY trade_date DESC LIMIT 60) t),'[]'),
		'members',coalesce((SELECT jsonb_agg(to_jsonb(q) ORDER BY q.pct_chg DESC NULLS LAST,q.code)
			FROM (SELECT m.con_code AS code,coalesce(m.name,m.con_code) AS name,p.close,p.pct_chg,p.amount*1000 AS amount,f.net_amount
				FROM market_ingest.sector_member m LEFT JOIN market_ingest.daily_price p
				ON p.source=m.source AND p.dataset='daily' AND p.trade_date=m.trade_date AND p.ts_code=m.con_code
    LEFT JOIN market_ingest.money_flow f ON f.source=m.source AND f.scope='moneyflow_dc' AND f.trade_date=m.trade_date AND f.code=m.con_code
				WHERE m.source='daoshare' AND m.trade_date=s.day AND m.ts_code=$2) q),'[]'))
	FROM selected s LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='dc_member' AND b.trade_date=s.day`, date, code)
}

func (d Dashboard) ETFs(ctx context.Context, date, index string) (json.RawMessage, error) {
	// Pick a day with a listed ETF before applying the optional index filter.
	return d.query(ctx, `
	WITH selected AS (
		SELECT coalesce(nullif($1,'')::date, (
			SELECT p.trade_date FROM market_ingest.daily_price p
			WHERE p.source='daoshare' AND p.dataset='fund_daily'
				AND EXISTS (SELECT 1 FROM market_ingest.security_reference r
					WHERE r.source=p.source AND r.dataset='etf_basic' AND r.ts_code=p.ts_code
						AND (r.list_date IS NULL OR r.list_date<=p.trade_date))
			ORDER BY p.trade_date DESC LIMIT 1
		)) AS day
	), catalogue AS (
		SELECT DISTINCT ON (r.ts_code) r.ts_code,r.name,r.index_code,r.index_name
		FROM market_ingest.security_reference r CROSS JOIN selected s WHERE source='daoshare' AND dataset='etf_basic'
			AND (r.list_date IS NULL OR r.list_date<=s.day)
		ORDER BY r.ts_code,r.list_date DESC NULLS LAST,r.refreshed_at DESC,(r.list_status='L') DESC,r.list_status
	), etfs AS (
		SELECT p.ts_code AS code,coalesce(r.name,p.ts_code) AS name,r.index_code,r.index_name,
			p.close,p.pct_chg,p.amount*1000 AS amount,e.total_share*10000 AS shares,
			e.total_size*10000 AS size,e.nav,(e.total_share-prev.total_share)*10000 AS shares_change
		FROM selected s JOIN market_ingest.daily_price p ON p.source='daoshare' AND p.dataset='fund_daily' AND p.trade_date=s.day
		JOIN catalogue r ON r.ts_code=p.ts_code
		LEFT JOIN market_ingest.etf_daily_share e ON e.source=p.source AND e.trade_date=p.trade_date AND e.ts_code=p.ts_code
		LEFT JOIN market_ingest.etf_daily_share prev ON prev.source=p.source AND prev.ts_code=p.ts_code
			AND prev.trade_date=(SELECT max(trade_date) FROM market_ingest.market_overview
				WHERE source='daoshare' AND trade_date<s.day)
	)
	SELECT jsonb_build_object('date',s.day,'source','daoshare','updated_at',b.last_success_at,
		'status',coalesce(b.status,'missing'),'shares_status',coalesce(e.status,'missing'),
		'indices',coalesce((SELECT jsonb_agg(to_jsonb(i) ORDER BY i.name,i.code) FROM (
			SELECT index_code AS code,min(coalesce(nullif(index_name,''),index_code)) AS name
			FROM etfs WHERE nullif(index_code,'') IS NOT NULL GROUP BY index_code) i),'[]'),
		'items',coalesce((SELECT jsonb_agg(to_jsonb(x) ORDER BY x.amount DESC NULLS LAST,x.code)
			FROM etfs x WHERE $2='' OR x.index_code=$2),'[]'))
	FROM selected s LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='fund_daily' AND b.trade_date=s.day
		LEFT JOIN market_ingest.batch e ON e.source='daoshare' AND e.dataset='etf_share_size' AND e.trade_date=s.day`, date, index)
}

func (d Dashboard) History(ctx context.Context, code, start, end string, limit int32, etf bool) (json.RawMessage, error) {
	dataset := "daily"
	if etf {
		dataset = "fund_daily"
	}
	return d.query(ctx, `
	WITH symbol AS (
		SELECT CASE WHEN position('.' in $1::text)>0 THEN $1 ELSE (
			SELECT ts_code FROM market_ingest.security_reference
			WHERE source='daoshare' AND dataset='stock_basic' AND split_part(ts_code,'.',1)=$1
			GROUP BY ts_code ORDER BY max(list_date) DESC NULLS LAST,ts_code LIMIT 1) END AS code
	), bars AS (
		SELECT p.trade_date,p.ts_code AS code,p.open,p.high,p.low,p.close,p.pre_close,p.pct_chg,
			p.vol*100 AS volume,p.amount*1000 AS amount,e.total_share*10000 AS shares,e.nav
		FROM symbol s JOIN market_ingest.daily_price p ON p.source='daoshare' AND p.dataset=$5 AND p.ts_code=s.code
		LEFT JOIN market_ingest.etf_daily_share e ON $5='fund_daily' AND e.source=p.source AND e.trade_date=p.trade_date AND e.ts_code=p.ts_code
		WHERE (nullif($2,'') IS NULL OR p.trade_date>=nullif($2,'')::date)
			AND (nullif($3,'') IS NULL OR p.trade_date<=nullif($3,'')::date)
		ORDER BY p.trade_date DESC LIMIT $4
	)
	SELECT jsonb_build_object('source','daoshare','version',(select coalesce(max(id),0)::text from market_ingest.daily_revision where source='daoshare'),'instrument',(
		SELECT jsonb_build_object('code',r.ts_code,'name',coalesce(r.name,r.ts_code),'index_name',r.index_name)
		FROM symbol s JOIN market_ingest.security_reference r ON r.ts_code=s.code AND r.source='daoshare'
			AND r.dataset=CASE WHEN $5='fund_daily' THEN 'etf_basic' ELSE 'stock_basic' END
		WHERE nullif($3,'') IS NULL OR r.list_date IS NULL OR r.list_date<=nullif($3,'')::date
		ORDER BY r.list_date DESC NULLS LAST,r.refreshed_at DESC,(r.list_status='L') DESC,r.list_status
		LIMIT 1),'items',coalesce(
		(SELECT jsonb_agg(to_jsonb(b) ORDER BY b.trade_date) FROM bars b),'[]'))`, code, start, end, limit, dataset)
}
