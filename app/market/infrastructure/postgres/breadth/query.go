package breadth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/lib/pq"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Query struct {
	Date, Scope, Code, Metric, Snapshot string
	Period, Page                        int
	Guest                               []string
	Owner                               int64
}

var ErrConflict = errors.New("snapshot changed")

type Result map[string]any

var ErrInvalid = errors.New("invalid breadth request")
var industry = regexp.MustCompile(`^[A-Za-z0-9.]{1,24}$`)
var stock = regexp.MustCompile(`^[0-9]{6}$`)
var indices = []string{"000001.SH", "000300.SH", "000905.SH", "000852.SH"}

func (q Query) Valid(detail bool) bool {
	if _, e := time.Parse(time.DateOnly, q.Date); e != nil {
		return false
	}
	if q.Scope != "watchlist" && len(q.Guest) > 0 {
		return false
	}
	switch q.Scope {
	case "all":
		if q.Code != "" {
			return false
		}
	case "industry":
		if !industry.MatchString(q.Code) {
			return false
		}
	case "index":
		if q.Code != indices[1] && q.Code != indices[2] && q.Code != indices[3] {
			return false
		}
	case "watchlist":
		if q.Code != "" || q.Owner != 0 && len(q.Guest) > 0 || len(q.Guest) > 10000 {
			return false
		}
		for _, s := range q.Guest {
			if !stock.MatchString(s) {
				return false
			}
		}
	default:
		return false
	}
	if !detail {
		return q.Metric == "" && q.Snapshot == "" && q.Page == 0 && q.Period == 0
	}
	return q.Page > 0 && q.Page < 100000 && q.Snapshot != "" && (q.Period == 20 || q.Period == 60 || q.Period == 250 || q.Period == 5 && q.Metric == "above") && (q.Metric == "above" || q.Metric == "high" || q.Metric == "low")
}

const rangeSQL = ` from breadth.feature f where f.version=$1 and f.day=$2::date and
 case when $3='all' then true when $3='watchlist' then left(f.code,6)=any($5::text[])
 else exists(select 1 from breadth.member m where m.version=$1 and m.day=f.day and m.kind=$3 and m.pool=$4 and m.code=f.code) end`

func Read(ctx context.Context, db *sql.DB, q Query) (Result, error) {
	if !q.Valid(q.Metric != "") {
		return nil, ErrInvalid
	}
	tx, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var v, asOf string
	e = tx.QueryRowContext(ctx, "select version,as_of::text from breadth.current where id").Scan(&v, &asOf)
	if e == sql.ErrNoRows {
		if q.Metric != "" {
			return nil, ErrConflict
		}
		return Result{"date": q.Date, "scope": q.Scope, "as_of": "", "snapshot": "", "status": "missing", "reason": "市场宽度尚未完成首次计算", "series": []Result{}, "benchmarks": Result{}, "summary": []Result{}}, nil
	}
	if e != nil {
		return nil, e
	}
	previousClose := q.Date > asOf
	if previousClose {
		q.Date = asOf
	}
	if q.Scope == "industry" {
		var known bool
		e = tx.QueryRowContext(ctx, `select exists(select 1 from `+sourceSchema+`.sector_daily s
 left join lateral(select idx_type from `+sourceSchema+`.sector_label where source=s.source and ts_code=s.ts_code and trade_date<=s.trade_date order by trade_date desc limit 1) l on true
 where s.source='daoshare' and s.trade_date=$1 and s.ts_code=$2 and coalesce(l.idx_type,s.category)='行业板块')`, q.Date, q.Code).Scan(&known)
		if e != nil {
			return nil, e
		}
		if !known {
			return nil, ErrInvalid
		}
	}
	if q.Scope == "watchlist" && q.Owner > 0 {
		e = tx.QueryRowContext(ctx, "select array_agg(stock_code order by stock_code) from market_research.watch_stock where owner_id=$1", q.Owner).Scan(pq.Array(&q.Guest))
		if e != nil {
			return nil, e
		}
	}
	sort.Strings(q.Guest)
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(v, q.Date, q.Scope, q.Code, q.Owner, q.Guest))))
	args := []any{storageVersion(v), q.Date, q.Scope, q.Code, pq.Array(q.Guest)}
	if q.Metric != "" {
		if key != q.Snapshot {
			return nil, ErrConflict
		}
		result, e := page(ctx, tx, q, key, args)
		if e == nil && q.Scope == "index" {
			e = attachBasis(ctx, tx, args, result)
		}
		return result, e
	}
	out := Result{"snapshot": key, "date": q.Date, "scope": q.Scope, "as_of": asOf, "status": "missing", "reason": "该日数据未就绪", "summary": []Result{}}
	if q.Scope == "watchlist" && len(q.Guest) == 0 {
		out["status"] = "empty"
		out["reason"] = "请先添加自选股"
	}
	result, e := overview(ctx, tx, args, out)
	if e != nil {
		return nil, e
	}
	if q.Scope == "index" {
		if e = attachBasis(ctx, tx, args, result); e != nil {
			return nil, e
		}
	}
	if result["status"] == "ready" || result["status"] == "partial" {
		var now string
		if e = tx.QueryRowContext(ctx, frontier, asOf).Scan(&now); e != nil {
			return nil, e
		}
		if previousClose {
			result["status"] = "stale"
			result["reason"] = "当日宽度尚未更新，展示 " + asOf + " 的收盘统计"
		} else if v != now && !strings.HasPrefix(v, now+"-v3-") && !(storageVersion(v) == dailyRows && strings.HasPrefix(v, now+"-")) {
			result["status"] = "stale"
			result["reason"] = "上游数据已更新，当前为上次构建的快照，行情截至 " + asOf
		}
	}
	return result, nil
}
func page(ctx context.Context, tx *sql.Tx, q Query, key string, args []any) (Result, error) {
	j := map[int]int{5: 1, 20: 2, 60: 3, 250: 4}[q.Period]
	k := map[string]int{"above": 0, "high": 1, "low": 2}[q.Metric]
	where := rangeSQL + ` and flags[$6]>=0 and (flags[$6]::int & $7)>0`
	args = append(args, j, 1<<k)
	var total int
	if e := tx.QueryRowContext(ctx, "select count(*)"+where, args...).Scan(&total); e != nil {
		return nil, e
	}
	r, e := tx.QueryContext(ctx, "select code,name,price,refs[$8]::numeric"+where+" order by code limit 20 offset $9", append(args, 3*(j-1)+k+1, (q.Page-1)*20)...)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	items := []Result{}
	for r.Next() {
		var code, name string
		var price, ref float64
		if e = r.Scan(&code, &name, &price, &ref); e != nil {
			return nil, e
		}
		items = append(items, Result{"code": code, "name": name, "close": price, "reference": ref})
	}
	return Result{"items": items, "page": q.Page, "page_size": 20, "snapshot": key, "total": total}, r.Err()
}

type counts struct {
	eligible, above, high, low int
	excluded                   [4]int
}

func (c counts) summary(n int, prev counts) Result {
	a := Result{"period": n, "eligible": c.eligible, "excluded": Result{"halt": c.excluded[0], "short": c.excluded[1], "gap": c.excluded[2], "factor": c.excluded[3]}, "above": nil, "pct": nil, "delta_pp": nil, "reason": ""}
	if c.eligible == 0 {
		a["reason"] = "无有效样本"
		return a
	}
	a["above"] = c.above
	a["pct"] = domain.Delta(c.above, c.eligible, 0, 1)
	if prev.eligible > 0 {
		a["delta_pp"] = domain.Delta(c.above, c.eligible, prev.above, prev.eligible)
	}
	if n > 5 {
		a["high"] = c.high
		a["low"] = c.low
	}
	return a
}
func overview(ctx context.Context, tx *sql.Tx, args []any, out Result) (Result, error) {
	const dates = `with dates as (select day,ready from breadth.calendar where version=$1 and day<=$2::date order by day desc limit 60)`
	r, e := tx.QueryContext(ctx, dates+` select d.day::text,d.ready,b.code,b.price from dates d left join breadth.benchmark b on b.day=d.day and b.version=$1 order by d.day`, args[:2]...)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	days := []string{}
	ready := map[string]bool{}
	bench := map[string]map[string]float64{}
	for r.Next() {
		var d string
		var ok bool
		var code sql.NullString
		var price sql.NullFloat64
		if e = r.Scan(&d, &ok, &code, &price); e != nil {
			return nil, e
		}
		if _, has := ready[d]; !has {
			days = append(days, d)
			ready[d] = ok
			bench[d] = map[string]float64{}
		}
		if code.Valid {
			bench[d][code.String] = price.Float64
		}
	}
	if e = r.Err(); e != nil {
		return nil, e
	}
	// Aggregate compact bit fields. Only the selected date needs extremes and exclusions.
	const aggregate = ` select f.day::text,j,count(*) filter(where x>=0),count(*) filter(where x>=0 and (x&1)>0),
 count(*) filter(where x>=0 and (x&2)>0),count(*) filter(where x>=0 and (x&4)>0),
 count(*) filter(where x=-1),count(*) filter(where x=-2),count(*) filter(where x=-3),count(*) filter(where x=-4)
 `
	const expand = ` cross join lateral unnest(f.flags) with ordinality a(x,j) `
	var query string
	switch args[2] {
	case "watchlist":
		query = dates + aggregate + " from dates d join breadth.feature f on d.ready and f.version=$1 and f.day=d.day " + expand + " where left(f.code,6)=any($3::text[])"
		args = []any{args[0], args[1], args[4]}
	case "all":
		query = dates + ` select t.day::text,t.j,t.n,t.above,t.hi,t.lo,t.halt,t.short,t.gap,t.factor from dates d join breadth.total t on t.day=d.day and d.ready and t.version=$1`
		args = args[:2]
	default:
		// A newly built version has no useful planner statistics yet.
		// Drive lookups from the small pool and expand only matched features.
		query = dates + aggregate + ` from dates d
 join breadth.member m on d.ready and m.version=$1 and m.day=d.day and m.kind=$3 and m.pool=$4
 cross join lateral (select day,flags from breadth.feature
 where version=$1 and day=m.day and code=m.code limit 1) f ` + expand
		args = args[:4]
	}
	if len(args) > 2 {
		query += " group by f.day,j"
	}
	rows, e := tx.QueryContext(ctx, query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	values := map[string][4]counts{}
	for rows.Next() {
		var d string
		var j int
		var c counts
		if e = rows.Scan(&d, &j, &c.eligible, &c.above, &c.high, &c.low, &c.excluded[0], &c.excluded[1], &c.excluded[2], &c.excluded[3]); e != nil {
			return nil, e
		}
		a := values[d]
		a[j-1] = c
		values[d] = a
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	var prev [4]counts
	points := []Result{}
	for _, d := range days {
		a, has := values[d]
		state, reason := "ready", ""
		if !ready[d] {
			state, reason = "missing", "当日行情不完整"
		} else if !has {
			state, reason = "missing", "缺少当日成分或有效股票"
		}
		list := []Result{}
		for j, n := range domain.Periods {
			list = append(list, a[j].summary(n, prev[j]))
			if has && a[j].eligible == 0 {
				state, reason = "partial", "部分周期无有效样本"
			}
		}
		points = append(points, Result{"date": d, "status": state, "reason": reason, "summary": list})
		if d == out["date"] && out["status"] != "empty" {
			out["summary"] = list
			out["status"] = state
			out["reason"] = reason
		}
		prev = a
	}
	out["series"] = points
	out["benchmarks"] = bench
	return out, nil
}

// Older publications have no basis rows. Omit the field for these versions,
// but expose a known missing roster as explicit JSON null.
func attachBasis(ctx context.Context, tx *sql.Tx, args []any, out Result) error {
	var available bool
	if e := tx.QueryRowContext(ctx, "select to_regclass('breadth.index_basis') is not null").Scan(&available); e != nil || !available {
		return e
	}
	rows, e := tx.QueryContext(ctx, `select day::text,source_day::text,reason from breadth.index_basis where version=$1 and day<=$2 and pool=$3 order by day desc limit 60`, args[0], args[1], args[3])
	if e != nil {
		return e
	}
	defer rows.Close()
	byDay := map[any]Result{}
	points, _ := out["series"].([]Result)
	for _, p := range points {
		byDay[p["date"]] = p
	}
	for rows.Next() {
		var day, reason string
		var source sql.NullString
		if e = rows.Scan(&day, &source, &reason); e != nil {
			return e
		}
		apply := func(r Result) {
			if source.Valid {
				r["membership_date"] = source.String
				return
			}
			r["membership_date"] = nil
			r["status"] = "missing"
			r["reason"] = reason
		}
		if p := byDay[day]; p != nil {
			apply(p)
		}
		if day == args[1] {
			apply(out)
		}
	}
	return rows.Err()
}
