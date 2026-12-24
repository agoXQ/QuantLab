package breadth

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/lib/pq"
)

type reader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Keep the membership projection in PostgreSQL. Joining all benchmarks to every
// constituent before copying would multiply the entire historical stock universe.
const membershipSQL = revisions + `, weights as (
 select trade_date,code,payload->>'con_code' member from published where dataset='index_weight'
 and code in ('000300.SH','000905.SH','000852.SH') and payload ? 'con_code'
 ), complete as (
 select trade_date,code from weights group by trade_date,code
 having count(distinct member)=case code when '000300.SH' then 300 when '000905.SH' then 500 else 1000 end)
` + industryInsert + ` union all
 select distinct $3,d,'index',code,member from weights join complete using(trade_date,code) join days on d=trade_date`

const benchmarkSQL = `insert into breadth.benchmark
 select $3,p.trade_date,p.ts_code,p.close from ` + sourceSchema + `.daily_price p
 where p.source='daoshare' and p.dataset='index_daily' and p.trade_date between $1 and $2
 and p.close>0 and p.ts_code in ('000001.SH','000300.SH','000905.SH','000852.SH')
 and exists(select 1 from ` + sourceSchema + `.batch b where b.source=p.source and b.dataset=p.dataset and b.trade_date=p.trade_date and status='complete')`

var schema = dailySchema

// Only dated stock master revisions may supply a historical universe.
const inputs = revisions + `, master as (
 select d,r.id from days join lateral(select id,withdrawn from latest where dataset='stock_basic' and trade_date<=d order by trade_date desc limit 1) r on not r.withdrawn
 ), stocks as (
 select distinct on (d,object_code) d,object_code c,coalesce(payload->>'name',object_code) nm
 from master join ` + revisionRows + ` on revision_id=id
 where object_code ~ '^(60[0-9]{4}|68[89][0-9]{3})[.]SH$|^(00|30)[0-9]{4}[.]SZ$|^(4|8|92)[0-9]{4,5}[.]BJ$'
 and payload->>'list_status' in ('L','P','D') and nullif(payload->>'list_date','')::date<=d
 and (nullif(payload->>'delist_date','')::date>d or (nullif(payload->>'delist_date','') is null and payload->>'list_status'<>'D'))
 order by d,object_code,ordinal desc)
 select c,d::text,nm,coalesce(p.close::text,''),coalesce(a.payload->>'adj_factor',''),
 p.close is null and exists(select 1 from ` + sourceSchema + `.stock_suspension h where h.source='daoshare' and h.ts_code=c and h.trade_date=d and h.suspend_type='S' and h.suspend_timing='')
 from stocks left join ` + sourceSchema + `.daily_price p on p.source='daoshare' and p.dataset='daily' and p.ts_code=c and p.trade_date=d
 left join published a on a.dataset='adj_factor' and a.trade_date=d and a.code=c
 order by c,d`

// One statement pins both hashes in Audit and rechecks both before commit.
// The untagged reader recognizes the native prefix. The writer additionally
// tracks changes to the sealed history and offset live revisions.
const frontier = `select ` + readerPrefix + `md5(concat_ws('/', 'breadth-v4',$1::date,
 (select max(id) from ` + sourceSchema + `.daily_revision where source='daoshare' and trade_date<=$1),
 (select max(last_attempt_at) from ` + sourceSchema + `.batch where source='daoshare' and trade_date<=$1)))`

func Build(ctx context.Context, db *sql.DB, to string) (string, error) {
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, schema); e != nil {
		return "", e
	}
	var v, prev, last string
	if e = tx.QueryRowContext(ctx, frontier, to).Scan(&v); e != nil {
		return "", e
	}
	e = tx.QueryRowContext(ctx, "select version,as_of::text from breadth.current where id for update").Scan(&prev, &last)
	if e != nil && e != sql.ErrNoRows {
		return "", e
	}
	if last > to {
		return "", errors.New("older than current publication")
	}
	if prev == v {
		return v, nil
	}
	const from = "1990-01-01"
	days, e := Coverage(ctx, tx, from, to)
	if e != nil {
		return "", e
	}
	if len(days) == 0 || days[len(days)-1].Date != to || !days[len(days)-1].Ready {
		return "", errors.New("incomplete daily batch")
	}
	ready := map[string]bool{}
	for _, d := range days {
		ready[d.Date] = d.Ready
		if _, e = tx.ExecContext(ctx, "insert into breadth.calendar values($1,$2,$3)", v, d.Date, d.Ready); e != nil {
			return "", e
		}
	}
	for _, stmt := range []string{membershipSQL, benchmarkSQL} {
		if _, e = tx.ExecContext(ctx, stmt, from, to, v); e != nil {
			return "", e
		}
	}
	if e = features(ctx, tx, v, to, ready); e != nil {
		return "", e
	}
	if _, e = tx.ExecContext(ctx, rollup, v); e != nil {
		return "", e
	}
	var current string
	if db.Stats().MaxOpenConnections == 1 {
		return "", errors.New("publication requires a second connection to verify source revisions")
	}
	if e = db.QueryRowContext(ctx, frontier, to).Scan(&current); e != nil {
		return "", e
	}
	if current != v {
		return "", errors.New("source changed during build")
	}
	_, e = tx.ExecContext(ctx, "insert into breadth.current values(true,$1,$2) on conflict(id) do update set version=excluded.version,as_of=excluded.as_of", v, to)
	if e != nil {
		return "", e
	}
	return v, tx.Commit()
}
func features(ctx context.Context, tx *sql.Tx, v, to string, ready map[string]bool) error {
	if _, e := tx.ExecContext(ctx, "declare bars no scroll cursor for "+inputs, "1990-01-01", to); e != nil {
		return e
	}
	var w domain.Window
	var prev, previousDay string
	previous := map[string]string{}
	ordered := make([]string, 0, len(ready))
	for d := range ready {
		ordered = append(ordered, d)
	}
	sort.Strings(ordered)
	for i := 1; i < len(ordered); i++ {
		previous[ordered[i]] = ordered[i-1]
	}
	valid := 0
	for {
		rows, e := tx.QueryContext(ctx, "fetch 5000 from bars")
		if e != nil {
			return e
		}
		var batch [][]any
		for rows.Next() {
			var code, d, name, price, factor string
			var halt bool
			if e = rows.Scan(&code, &d, &name, &price, &factor, &halt); e != nil {
				rows.Close()
				return e
			}
			if prev != code || previous[d] != previousDay {
				w = domain.Window{}
				prev = code
			}
			previousDay = d
			if !ready[d] {
				price = ""
				halt = false
			}
			flags, refs := encodeFeatures(w.Add(price, factor, halt))
			if flags[0] >= 0 && d == to {
				valid++
			}
			var p any
			if price != "" {
				p = price
			}
			batch = append(batch, []any{v, d, code, name, p, pq.Array(flags), pq.Array(refs)})
		}
		if e = rows.Err(); e != nil {
			return e
		}
		if len(batch) == 0 {
			break
		}
		st, e := tx.PrepareContext(ctx, pq.CopyInSchema("breadth", "feature", "version", "day", "code", "name", "price", "flags", "refs"))
		if e != nil {
			return e
		}
		for _, args := range batch {
			if _, e = st.ExecContext(ctx, args...); e != nil {
				return e
			}
		}
		if _, e = st.ExecContext(ctx); e != nil {
			return e
		}
		if e = st.Close(); e != nil {
			return e
		}
	}
	if valid == 0 {
		return errors.New("no valid MA5 samples at publication date")
	}
	return nil
}

// Materialize only the common whole-market rollup. Private lists stay request-local.
const rollupBase = `insert into breadth.total
 select version,day,j,count(*) filter(where x>=0),count(*) filter(where x>=0 and (x&1)>0),
 count(*) filter(where x>=0 and (x&2)>0),count(*) filter(where x>=0 and (x&4)>0),
 count(*) filter(where x=-1),count(*) filter(where x=-2),count(*) filter(where x=-3),count(*) filter(where x=-4)
 from breadth.feature cross join lateral unnest(flags) with ordinality a(x,j)
 where version=$1`
const rollup = rollupBase + " group by version,day,j"
const dailyRollup = rollupBase + " and day>=$2 group by version,day,j"

func encodeFeatures(fs []domain.Feature) ([]int64, []string) {
	flags := make([]int64, 4)
	refs := []string{}
	for j, f := range fs {
		switch f.Reason {
		case "halt":
			flags[j] = -1
		case "short":
			flags[j] = -2
		case "gap":
			flags[j] = -3
		case "factor":
			flags[j] = -4
		default:

			if f.Above {
				flags[j] |= 1
			}
			if f.High {
				flags[j] |= 2
			}
			if f.Low {
				flags[j] |= 4
			}
		}
		refs = append(refs, f.Mean, f.Max, f.Min)
	}
	return flags, refs
}

const industryInsert = ` insert into breadth.member
 select $3,d,'industry',m.ts_code,m.con_code from days
 join ` + sourceSchema + `.sector_daily s on s.source='daoshare' and s.trade_date=d
 left join lateral(select idx_type from ` + sourceSchema + `.sector_label where source=s.source and ts_code=s.ts_code and trade_date<=d order by trade_date desc limit 1) l on true
 join ` + sourceSchema + `.sector_member m on m.source=s.source and m.trade_date=d and m.ts_code=s.ts_code
 join ` + sourceSchema + `.batch b on b.source=s.source and b.trade_date=d and b.dataset='dc_member' and b.status='complete'
 where coalesce(l.idx_type,s.category)='行业板块'
`
