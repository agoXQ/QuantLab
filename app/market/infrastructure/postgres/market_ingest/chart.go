package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/lib/pq"
	"strconv"
	"strings"
)

var ErrChartVersion = errors.New("chart revision changed")
var chartFields = map[string][]string{
	"board":     strings.Fields("pre_close turnover_rate inner_volume outer_volume market_cap float_market_cap pe_ttm pb ps_ttm dv_ratio elg lg margin net_amount net_amount_rate"),
	"flow":      strings.Fields("elg lg md sm buy sell net_amount_rate sector_rate market_rate up down"),
	"valuation": strings.Fields("pe pb turnover"),
	"chips":     strings.Fields("c15 c50 c85 winner"),
	"margin":    strings.Fields("margin balance"),
	"relative":  strings.Fields("relative industry"),
	"breadth":   strings.Fields("ma5 ma20 ma60 n5 n20 n60 above5 above20 above60"),
	"events":    {},
}

func ChartGroupsValid(groups string) bool {
	if len(groups) > 128 {
		return false
	}
	for _, group := range strings.Split(groups, ",") {
		if _, ok := chartFields[group]; !ok {
			return false
		}
	}
	return true
}

// Read a single repeatable snapshot for every series in this window. The
// daily revision frontier is also checked on subsequent pages.
func (d Dashboard) ChartContext(ctx context.Context, code, start, end, before, version, groups string) (json.RawMessage, error) {
	tx, err := d.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id int64
	var breadth bool
	err = tx.QueryRowContext(ctx, "select coalesce(max(id),0),to_regclass('breadth.total') is not null and to_regclass('breadth.current') is not null and to_regclass('breadth.calendar') is not null from market_ingest.daily_revision where source='daoshare'").Scan(&id, &breadth)
	if err != nil {
		return nil, err
	}
	token := strconv.FormatInt(id, 10)
	if breadth && strings.Contains(groups, "breadth") {
		var v string
		if err = tx.QueryRowContext(ctx, "select coalesce((select version::text from breadth.current where id),'')").Scan(&v); err != nil {
			return nil, err
		}
		token += "." + v
	}
	if version != "" && version != token && !(strings.IndexByte(version, '.') < 0 && strings.HasPrefix(token, version+".")) {
		return nil, ErrChartVersion
	}
	if len(code) == 6 {
		err = tx.QueryRowContext(ctx, "select coalesce((select ts_code from unnest($1::text[]) codes(code) cross join lateral (select ts_code,trade_date from market_ingest.daily_price where source='daoshare' and dataset='daily' and ts_code=code and trade_date<=$2 order by trade_date desc limit 1) recent order by trade_date desc,ts_code desc limit 1),'')", pq.Array([]string{code + ".SH", code + ".SZ", code + ".BJ"}), end).Scan(&code)
		if err != nil {
			return nil, err
		}
	}
	wanted := map[string]bool{}
	fields := []string{}
	for _, g := range strings.Split(groups, ",") {
		wanted[g] = true
		fields = append(fields, chartFields[g]...)
	}
	if data, e := monthPage(ctx, tx, code, start, end, before, token, fields, wanted); data != nil || e != nil {
		return data, e
	}
	query := chartQuery(wanted, breadth)
	var result []byte
	err = tx.QueryRowContext(ctx, query, code, start, end, before, pq.Array(fields), wanted["events"], token, pq.Array([]string{"margin_detail", "cyq_perf", "limit_list_d", "top_list"})).Scan(&result)
	return result, err
}

func chartQuery(wanted map[string]bool, breadth bool) string {
	// Keep the readiness flags independent of the requested detail groups.
	details := []string{}
	columns, joins := "", ""
	if wanted["chips"] {
		details = append(details, "'cyq_perf'")
	}
	if wanted["margin"] || wanted["board"] {
		details = append(details, "'margin_detail'")
	}
	if wanted["events"] {
		details = append(details, "'top_list'", "'limit_list_d'")
	}
	raw := "null::jsonb events,"
	if len(details) > 0 {
		raw = chartAggregates
		columns += ",raw.c15,raw.c50,raw.c85,raw.winner,raw.margin,raw.balance"
	}
	if wanted["board"] || wanted["valuation"] {
		columns += ",turnover_rate,turnover_rate_f turnover,pe_ttm pe,pe_ttm,pb,ps_ttm,dv_ratio,total_mv*10000 market_cap,circ_mv*10000 float_market_cap"
		joins += ` left join market_ingest.stock_daily_metric m on m.trade_date=day and m.source='daoshare' and m.ts_code=$1`
	}
	if wanted["board"] || wanted["flow"] {
		columns += ",inner_volume,outer_volume,outer_volume buy,inner_volume sell,f.super_large_net elg,f.large_net lg,f.medium_net md,f.small_net sm,f.net_amount,f.net_amount_rate"
		joins += ` left join market_ingest.stock_trade_direction td on td.trade_date=day and td.source='daoshare' and td.ts_code=$1
 left join market_ingest.money_flow f on f.trade_date=day and f.source='daoshare' and f.code=$1 and f.scope='moneyflow_dc'`
	}
	if wanted["flow"] {
		// Bound the symbol first. Joining all industry labels to members before
		// this filter caused 240 x 495 random index probes on a cold database.
		columns += ",sector_rate,up,down,mkt.net_amount_rate market_rate"
		joins += ` left join market_ingest.money_flow mkt on mkt.trade_date=day and mkt.source='daoshare' and mkt.scope='moneyflow_mkt_dc' and mkt.code='' and mkt.trade_date between (select min(day) from days) and (select max(day) from days)
 left join (
 with memberships as materialized (
   select c.trade_date,c.ts_code
   from market_ingest.sector_member c
   where c.source='daoshare' and c.con_code=$1
     and c.trade_date between (select min(day) from days) and (select max(day) from days)
     and c.trade_date in (select day from days)
 ), industry as (
   select m.trade_date,max(m.ts_code) ts_code,max(l.up_num) up,max(l.down_num) down
   from memberships m
   join market_ingest.sector_label l on l.source='daoshare' and l.trade_date=m.trade_date
     and l.ts_code=m.ts_code and l.idx_type='行业板块'
   group by m.trade_date having count(*)=1
 )
 select i.trade_date member_day,i.up,i.down,s.net_amount_rate sector_rate
 from industry i
 left join market_ingest.money_flow s on s.trade_date=i.trade_date and s.code=i.ts_code
   and s.source='daoshare' and s.scope='moneyflow_ind_dc'
 ) sector on sector.member_day=p.day`
	}
	if breadth && wanted["breadth"] {
		columns += ",b.*"
		joins += breadthJoin
	}
	if wanted["relative"] {
		columns += ",rel.*"
		joins += relativeJoin
	}
	detailJoin := ""
	if len(details) > 0 {
		detailJoin = " left join market_ingest.daily_revision_row on revision_id=case when dataset in (" + strings.Join(details, ",") + ") then id end and object_code=$1"
	}
	return chartDays + raw + `
 bool_or(dataset='top_list') top_ready,bool_or(dataset='limit_list_d') limit_ready
 from rev` + detailJoin + `
 where not withdrawn group by trade_date
 ),points as (
 select day trade_date,p.close as bar_close,pre_close,raw.events,raw.top_ready,raw.limit_ready` + columns + `
 from days p left join raw on raw.trade_date=day
 ` + joins + chartResult
}

const chartAggregates = `max((payload->>'cost_15pct')::numeric) c15,max((payload->>'cost_50pct')::numeric) c50,
 max((payload->>'cost_85pct')::numeric) c85,max((payload->>'winner_rate')::numeric) winner,
 max((payload->>'rzmre')::numeric-(payload->>'rzche')::numeric) margin,max((payload->>'rzye')::numeric) balance,
 jsonb_agg((payload-'ts_code'-'trade_date')||jsonb_build_object('kind',case when dataset='top_list' then 'top' else 'limit' end) order by dataset,ordinal)
 filter(where dataset in ('limit_list_d','top_list') and payload is not null) events,
`
const chartDays = `
with days as materialized (
 select trade_date as day,pre_close,close from market_ingest.daily_price
 where source='daoshare' and dataset='daily' and ts_code=$1 and trade_date between $2::date and $3::date
 and (nullif($4,'') is null or trade_date<nullif($4,'')::date)
 order by trade_date desc limit 251
),rev as materialized (
 select distinct on (dataset,trade_date) dataset,trade_date,id,withdrawn
 from market_ingest.daily_revision where source='daoshare' and trade_date in(select day from days)
 and dataset =any($8::text[])
 order by dataset,trade_date,visible_at desc,id desc
),raw as (
select trade_date,`

// As in breadth.storageVersion, daily snapshots share a physical key.
// The caller still receives the unique logical version for pagination.
const breadthJoin = `
 cross join lateral (
 select max(n) filter(where j=1) n5,max(n) filter(where j=2) n20,max(n) filter(where j=3) n60,
 max(above) filter(where j=1) above5,max(above) filter(where j=2) above20,max(above) filter(where j=3) above60,
 max(above*100.0/nullif(n,0)) filter(where j=1) ma5,max(above*100.0/nullif(n,0)) filter(where j=2) ma20,max(above*100.0/nullif(n,0)) filter(where j=3) ma60
 from breadth.total t join breadth.current cur on cur.id and t.version=case when right(cur.version,9)='-daily-v4' then 'breadth-daily-v4' else cur.version end
 join breadth.calendar cal on cal.version=t.version and cal.day=t.day and cal.ready where t.day=p.day
 ) b`
const relativeJoin = `
 cross join lateral (
 with base as (select trade_date d from market_ingest.session where source='daoshare' and is_open and trade_date<=p.day order by trade_date desc offset 20 limit 1),
 membership as (
 select max(payload->>'l1_code') code from market_ingest.daily_revision_row
 where object_code=$1 and revision_id=(select case when not withdrawn and revision_scope='full' then id end from market_ingest.daily_revision where source='daoshare' and dataset='index_member_all' and trade_date<=p.day and visible_at<(p.day+1)::timestamp at time zone 'Asia/Shanghai' order by visible_at desc,id desc limit 1)
 and (payload->>'in_date')::date<=p.day and coalesce(nullif(payload->>'out_date','')::date,'infinity'::date)>p.day having count(distinct payload->>'l1_code')=1),
 prices as (
 select dp.close stock,ix.close bench,
 (select (o.payload->>'adj_factor')::numeric from market_ingest.daily_revision_row o where o.object_code=$1 and o.revision_id=(
 select case when not withdrawn and revision_scope='full' then id end from market_ingest.daily_revision
 where source='daoshare' and dataset='adj_factor' and trade_date=x.d and visible_at<(p.day+1)::timestamp at time zone 'Asia/Shanghai'
 order by visible_at desc,id desc limit 1)) factor,
 (select (o.payload->>'close')::numeric from market_ingest.daily_revision_row o where o.object_code=membership.code and o.revision_id=(
 select case when not withdrawn and revision_scope='full' then id end from market_ingest.daily_revision
 where source='daoshare' and dataset='sw_daily' and trade_date=x.d and visible_at<(p.day+1)::timestamp at time zone 'Asia/Shanghai'
 order by visible_at desc,id desc limit 1)) sw,x.d
 from (select d from base union all select p.day) x left join membership on true
 join market_ingest.daily_price dp on dp.source='daoshare' and dp.dataset='daily' and dp.ts_code=$1 and dp.trade_date=x.d
 left join market_ingest.daily_price ix on ix.source='daoshare' and ix.dataset='index_daily' and ix.ts_code='000300.SH' and ix.trade_date=x.d)
 select max(100*(a.stock*a.factor/nullif(z.stock*z.factor,0)-a.bench/nullif(z.bench,0))) relative,
 max(100*(a.stock*a.factor/nullif(z.stock*z.factor,0)-a.sw/nullif(z.sw,0))) industry
 from prices a join prices z on z.d<a.d where a.d=p.day
 ) rel`
const chartResult = `
 order by day desc limit 250
), projected as (
 select trade_date,bar_close,coalesce((select jsonb_object_agg(key,value) from jsonb_each(jsonb_strip_nulls(to_jsonb(p))) where key=any($5::text[])),'{}') vals,
 case when $6 then coalesce(events,'[]') else '[]' end ev,top_ready,limit_ready from points p
)
select jsonb_build_object('version',$7::text,'next',case when (select count(*) from days)>250 then min(trade_date) end,
 'units',jsonb_build_object('amount','元','volume','股','rate','%'),
 'rows',coalesce(jsonb_agg(jsonb_build_object('trade_date',trade_date,'bar_close',bar_close,'values',vals,'events',ev,'top_ready',top_ready,'limit_ready',limit_ready,
 'status',case when vals='{}' and ev='[]' then 'missing' else 'ok' end) order by trade_date),'[]')) from projected`
