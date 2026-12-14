package breadth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Gap struct {
	Day, Dataset, Code, End string
	Pages                   int
}
type Plan struct {
	From, DisplayFrom, To, Source, Digest string
	Issuance                              map[string]map[string]string `json:",omitempty"`
	History                               map[string]string            `json:",omitempty"`
	MasterRevision                        int64                        `json:",omitempty"`
	Points, Limit, Estimate, Extra        int
	Days                                  []Day
	Gaps                                  []Gap
}

func digest(x any) string {
	data, err := json.Marshal(x)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func (p *Plan) need(day, set, code string, n int) {
	p.Gaps = append(p.Gaps, Gap{Day: day, Dataset: set, Code: code, Pages: n})
	p.Estimate += n
}

// Audit pins one repeatable-read source view. A day with no suspension
// events is only complete when the provider acknowledged an empty result.
func Audit(ctx context.Context, db *sql.DB, to string, points, limit int) (Plan, error) {
	return AuditWindow(ctx, db, to, points, limit, 0)
}
func AuditWindow(ctx context.Context, db *sql.DB, to string, points, limit, extra int) (Plan, error) {
	if extra < 0 || extra > 10000 {
		return Plan{}, ErrInvalid
	}
	p := Plan{To: to, Points: points, Limit: limit, Extra: extra}
	if _, err := time.Parse(time.DateOnly, to); err != nil || points < 1 || points > 60 || limit < 1 || limit > 7800 {
		return Plan{}, ErrInvalid
	}
	tx, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return Plan{}, e
	}
	defer tx.Rollback()
	// Expand in calendar order to include the actual trading bars skipped
	// during confirmed full-day halts. An intraday halt with a price is a bar.
	for {
		if p.Extra > 10000 {
			return Plan{}, ErrInvalid
		}
		var complete bool
		var needed int
		e = tx.QueryRowContext(ctx, `with dates as (
 select trade_date,row_number() over(order by trade_date desc) as pos from `+sourceSchema+`.session
 where source='daoshare' and is_open and trade_date<=$1 order by trade_date desc limit $2),
 shortages as (
 select count(distinct h.trade_date) as n from dates d
 join `+sourceSchema+`.stock_suspension h on h.trade_date=d.trade_date and h.source='daoshare' and h.suspend_type='S' and h.suspend_timing=''
 join `+sourceSchema+`.batch b on b.source=h.source and b.dataset='suspend_d' and b.trade_date=h.trade_date and b.status='complete'
 where d.pos>=$3 and not exists(select 1 from `+sourceSchema+`.daily_price p where p.source=h.source and p.dataset='daily' and p.trade_date=d.trade_date and p.ts_code=h.ts_code and p.close>0)
 group by h.ts_code)
 select coalesce(min(trade_date)::text,''),count(*)=$2 and max(trade_date)=$1 and
 (select count(*) from `+sourceSchema+`.session where source='daoshare' and trade_date between (select min(trade_date) from dates) and $1)=$1::date-min(trade_date)+1,
 coalesce((select max(n) from shortages),0) from dates`, to, points+249+p.Extra, points).Scan(&p.From, &complete, &needed)
		if e != nil {
			return Plan{}, e
		}
		if !complete {
			return Plan{}, errors.New("incomplete trading calendar or warmup")
		}
		if needed <= p.Extra {
			break
		}
		p.Extra = needed
	}
	var revision int64
	if e = tx.QueryRowContext(ctx, `with latest as (
 select distinct on(dataset,trade_date) id,withdrawn,row_count,fingerprint
 from `+sourceSchema+`.daily_revision where source='daoshare' and trade_date between $1 and $2
 and dataset in ('daily','stock_basic','adj_factor','suspend_d','index_daily','index_weight','dc_member')
 order by dataset,trade_date,id desc)
 select coalesce(max(id),0) from latest where not withdrawn and row_count>0 and fingerprint<>''`, p.From, to).Scan(&revision); e != nil {
		return Plan{}, e
	}
	if revision == 0 {
		return Plan{}, errors.New("no published source revision")
	}
	if e = tx.QueryRowContext(ctx, frontier, to).Scan(&p.Source); e != nil {
		return Plan{}, e
	}
	p.Days, e = Coverage(ctx, tx, p.From, to)
	if e != nil {
		return Plan{}, e
	}
	if len(p.Days) != points+249+p.Extra {
		return Plan{}, errors.New("calendar changed")
	}
	p.DisplayFrom = p.Days[249+p.Extra].Date
	p.Issuance, e = issuanceEvidence(ctx, tx, p.From, to)
	if e != nil {
		return Plan{}, e
	}
	p.History, e = historyIndex(ctx, tx, p.From, to, p.Issuance)
	if e != nil {
		return Plan{}, e
	}
	rows, e := tx.QueryContext(ctx, revisions+` , missing as (select r.trade_date,count(*) n from `+sourceSchema+`.daily_price r
 left join published a on a.dataset='adj_factor' and a.trade_date=r.trade_date and a.code=r.ts_code and (a.payload->>'adj_factor')::numeric>0
 where r.source='daoshare' and r.dataset='daily' and r.trade_date between $1 and $2 and a.code is null group by r.trade_date)
 select d::text,
 exists(select 1 from latest where dataset='stock_basic' and trade_date=d and not withdrawn and row_count>0),
 exists(select 1 from `+sourceSchema+`.batch where source='daoshare' and dataset='suspend_d' and trade_date=d and status='complete'),
 exists(select 1 from `+sourceSchema+`.batch where source='daoshare' and dataset='dc_member' and trade_date=d and status='complete'),
 coalesce(m.n,0) from days left join missing m on m.trade_date=d order by d`, p.From, to)
	if e != nil {
		return Plan{}, e
	}
	defer rows.Close()
	for i := 0; rows.Next(); i++ {
		var day string
		var master, suspend, sectors bool
		var unmatched int
		if e = rows.Scan(&day, &master, &suspend, &sectors, &unmatched); e != nil {
			return Plan{}, e
		}
		a := p.Days[i]
		n := max(a.Expected, a.Prices)/pageSize + 1
		if !a.Ready {
			p.need(day, "daily", "", n)
		}
		if !master && p.History[day] == "" {
			p.need(day, "bak_basic", "", n)
		}
		if unmatched > 0 || a.Factors == 0 {
			p.need(day, "adj_factor", "", n)
		}
		if !suspend {
			p.need(day, "suspend_d", "", 1)
		}
		if day < p.DisplayFrom {
			continue
		}
		if !sectors || a.Industries == 0 {
			p.need(day, "dc_member", "", 1)
		}
		for _, code := range indices {
			if !strings.Contains(","+a.Benchmarks+",", ","+code+",") {
				p.need(day, "index_daily", code, 1)
			}

		}
	}
	if e = rows.Err(); e != nil {
		return Plan{}, e
	}
	if e = monthlyPlan(ctx, tx, &p); e != nil {
		return Plan{}, e
	}
	for _, g := range p.Gaps {
		if g.Dataset == "bak_basic" {
			if e = tx.QueryRowContext(ctx, "select coalesce(("+newestMaster+"),0)").Scan(&p.MasterRevision); e != nil {
				return Plan{}, e
			}
			break
		}
	}
	p.Digest = digest(p)
	return p, nil
}
