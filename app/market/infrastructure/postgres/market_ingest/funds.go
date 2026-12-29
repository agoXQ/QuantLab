package marketingest

import (
	"context"
	"encoding/json"
)

func (d Dashboard) Funds(ctx context.Context, date string) (json.RawMessage, error) {
	// Scope equality lets PostgreSQL use the existing (source, scope, trade_date) index prefix.
	return d.query(ctx, `
 WITH selected AS (
  SELECT coalesce(nullif($1,'')::date, (
   SELECT max(trade_date) FROM market_ingest.money_flow WHERE source='daoshare' AND scope='moneyflow_mkt_dc'
  )) AS day
 ), recent AS (
  SELECT c.trade_date,f.net_amount FROM selected s JOIN market_ingest.session c
   ON c.source='daoshare' AND c.is_open AND c.trade_date<=s.day
  LEFT JOIN market_ingest.money_flow f
   ON f.source=c.source AND f.trade_date=c.trade_date AND f.scope='moneyflow_mkt_dc'
  ORDER BY c.trade_date DESC LIMIT 20
 ), scopes(scope, category) AS (
  VALUES ('moneyflow_ind_dc','行业'),('moneyflow_ind_dc','概念'),('moneyflow_ind_dc','地域'),('moneyflow_dc','')
 ), ranks AS (
  SELECT scope,coalesce(category,'') AS category,code,coalesce(nullif(name,''),code) AS name,pct_change AS pct_chg,
   net_amount,net_amount_rate,
   row_number() OVER (PARTITION BY scope,coalesce(category,''),net_amount>0 ORDER BY abs(net_amount) DESC,code) AS rank
  FROM selected s JOIN market_ingest.money_flow f ON f.source='daoshare' AND f.trade_date=s.day
  WHERE f.scope IN ('moneyflow_ind_dc','moneyflow_dc') AND f.net_amount<>0
 ), groups AS (
  SELECT g.scope,g.category,coalesce(b.status,'missing') AS status,b.last_success_at AS updated_at,
   coalesce(jsonb_agg(to_jsonb(r)-'scope'-'category'-'rank' ORDER BY r.rank) FILTER (WHERE r.net_amount>0),'[]') AS inflow,
   coalesce(jsonb_agg(to_jsonb(r)-'scope'-'category'-'rank' ORDER BY r.rank) FILTER (WHERE r.net_amount<0),'[]') AS outflow
  FROM scopes g CROSS JOIN selected s
  LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset=g.scope AND b.trade_date=s.day
  LEFT JOIN ranks r ON r.scope=g.scope AND r.category=g.category AND r.rank<=12
  GROUP BY g.scope,g.category,b.status,b.last_success_at
 )
 SELECT jsonb_build_object('date',s.day,'source','daoshare','updated_at',b.last_success_at,
  'status',coalesce(b.status,'missing'),
  'market', (SELECT to_jsonb(f)-'source'-'scope'-'code'-'name'-'category'-'trade_date'-'pct_change'
    FROM market_ingest.money_flow f WHERE f.source='daoshare' AND f.scope='moneyflow_mkt_dc' AND f.trade_date=s.day),
  'trend',coalesce((SELECT jsonb_agg(to_jsonb(r) ORDER BY trade_date) FROM recent r),'[]'),
  'groups',(SELECT jsonb_agg(to_jsonb(g) ORDER BY scope,category) FROM groups g))
 FROM selected s LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='moneyflow_mkt_dc' AND b.trade_date=s.day`, date)
}

// FundRankings uses the same category and sign partitions as Funds. Count the
// entire partition even when a refresh has moved the requested page past its end.
func (d Dashboard) FundRankings(ctx context.Context, date, category string, inflow bool, page int32) (json.RawMessage, error) {
	const pageSize = 10
	scope := "moneyflow_ind_dc"
	if category == "" {
		scope = "moneyflow_dc"
	}
	return d.query(ctx, `
 WITH matching AS (
  SELECT code, coalesce(nullif(name,''),code) AS name, pct_change AS pct_chg,
         net_amount, net_amount_rate
  FROM market_ingest.money_flow
  WHERE source='daoshare' AND scope=$2 AND trade_date=$1::date AND coalesce(category,'')=$3
    AND net_amount<>0 AND (net_amount>0)=$4
 ), ranked_page AS (
  SELECT * FROM matching ORDER BY abs(net_amount) DESC, code LIMIT $5 OFFSET $6
 )
 SELECT jsonb_build_object(
  'date',$1::date,'page',$7::integer,'page_size',$5::integer,'total',counts.total,
  'status',coalesce(b.status,'missing'),'updated_at',b.last_success_at,
  'items',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY abs(p.net_amount) DESC,p.code)
                    FROM ranked_page p),'[]'))
 FROM (SELECT count(*) AS total FROM matching) counts
 LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset=$2 AND b.trade_date=$1::date`,
		date, scope, category, inflow, pageSize, (int64(page)-1)*pageSize, page)
}
