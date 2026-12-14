package breadth

import (
	"context"
)

type Day struct {
	Date                                             string
	Expected, Prices, Suspended, Factors, Industries int
	Ready                                            bool
	Benchmarks, Indices                              string
}

// Only the latest revision is authoritative, including withdrawals.
const revisions = `with latest as (
 select distinct on (dataset,trade_date) id,dataset,trade_date,withdrawn,row_count
 from ` + sourceSchema + `.daily_revision where source='daoshare' and trade_date<=$2::date
 and dataset in ('index_weight','adj_factor','stock_basic')
 order by dataset,trade_date,id desc),
 published as (select l.dataset,l.trade_date,r.object_code code,r.payload from latest l
 join ` + sourceSchema + `.daily_revision_row r on r.revision_id=l.id where not l.withdrawn and l.trade_date between $1 and $2),
 days as (select trade_date d from ` + sourceSchema + `.session where source='daoshare' and is_open and trade_date between $1::date and $2::date) `

func Coverage(ctx context.Context, db reader, from, to string) ([]Day, error) {
	r, e := db.QueryContext(ctx, revisions+`
 select d::text,coalesce(b.row_count,0),coalesce(p.n,0),s.n,coalesce(f.n,0),i.n,
 coalesce(b.status='complete' and b.row_count=p.n and p.n>0,false),coalesce(p.codes,''),coalesce(w.codes,'')
 from days left join `+sourceSchema+`.batch b on b.source='daoshare' and b.trade_date=d and b.dataset='daily'
 left join (select trade_date,count(*) filter(where dataset='daily' and close>0) n,
 string_agg(ts_code,',' order by ts_code) filter(where dataset='index_daily' and close>0 and ts_code in ('000001.SH','000300.SH','000905.SH','000852.SH')) codes
 from `+sourceSchema+`.daily_price where source='daoshare' and trade_date between $1 and $2 and dataset in ('daily','index_daily') group by trade_date) p on p.trade_date=d
 cross join lateral (select count(distinct ts_code) n from `+sourceSchema+`.stock_suspension where source='daoshare' and trade_date=d and suspend_type='S' and suspend_timing='') s
 cross join lateral (select count(distinct ts_code) n from `+sourceSchema+`.sector_member where source='daoshare' and trade_date=d) i
 left join (select trade_date,count(*) n from published where dataset='adj_factor' and (payload->>'adj_factor')::numeric>0 group by trade_date) f on f.trade_date=d
 left join (select trade_date,string_agg(distinct code,',') codes from published where dataset='index_weight' group by trade_date) w on w.trade_date=d
 order by d`, from, to)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	out := []Day{}
	for r.Next() {
		var a Day
		if e = r.Scan(&a.Date, &a.Expected, &a.Prices, &a.Suspended, &a.Factors, &a.Industries, &a.Ready, &a.Benchmarks, &a.Indices); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, r.Err()
}
