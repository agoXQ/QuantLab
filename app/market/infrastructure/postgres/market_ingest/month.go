package marketingest

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"github.com/lib/pq"
	"os"
	"strings"
	"time"
)

//go:embed month.sql
var monthDDL string

//go:embed month_build.sql
var buildMonth string

// Revisions are immutable. Include every dependency even for empty event days.
const selection = `select distinct on(dataset,trade_date) dataset,trade_date,id,withdrawn,revision_scope,max(id) over(partition by dataset,trade_date) newest
 from market_ingest.daily_revision where source='daoshare' and dataset in
 ('daily','daily_basic','bak_daily','moneyflow_dc','moneyflow_mkt_dc','moneyflow_ind_dc','dc_member','dc_index','cyq_perf','margin_detail','top_list','limit_list_d')
`
const orderHead = ` order by dataset,trade_date,visible_at desc,id desc`
const heads = selection + ` and trade_date >= $1::date and trade_date < $1::date+interval '1 month'` + orderHead
const vector = `select array_agg(id order by id),bool_and(id=newest and revision_scope='full' and
 (not withdrawn or dataset in ('cyq_perf','margin_detail','top_list','limit_list_d'))) is true from (` + heads + `) r`

// RefreshChartMonth publishes atomically. Each statement sees fresh commits
// so the final compare-and-swap detects changes during the bulk insert.
func RefreshChartMonth(ctx context.Context, db *sql.DB, day time.Time) (bool, error) {
	month := day.Format("2006-01")
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	var locked bool
	if e = tx.QueryRowContext(ctx, "select pg_try_advisory_xact_lock(734819211,$1::date-date '2000-01-01')", month+"-01").Scan(&locked); e != nil {
		return false, e
	}
	if !locked {
		return false, fmt.Errorf("chart month %s busy", month)
	}
	if _, e = tx.ExecContext(ctx, "set local role ql_chart_refresh;set local jit=off;set local work_mem='16MB';set local max_parallel_workers_per_gather=0"); e != nil {
		return false, e
	}
	date := month + "-01"
	var stamp pq.Int64Array
	var valid bool
	if e = tx.QueryRowContext(ctx, vector, date).Scan(&stamp, &valid); e != nil {
		return false, e
	}
	if !valid {
		return false, fmt.Errorf("unsupported revisions %s", month)
	}
	var old int64
	var same bool
	e = tx.QueryRowContext(ctx, `select batch,format_version=1 and revisions=$2 and point_count>0 and checksum<>'' from market_ingest.chart_manifest where source='daoshare' and month=$1`, date, stamp).Scan(&old, &same)
	if e != nil && e != sql.ErrNoRows {
		return false, e
	}
	if same {
		return false, nil
	}
	var count, n int64
	var sum string
	if e = tx.QueryRowContext(ctx, buildMonth, date, old+1).Scan(&count, &n, &sum); e != nil {
		return false, e
	}
	if n == 0 || count != n || sum == "" {
		return false, fmt.Errorf("chart month %s points %d/%d", month, n, count)
	}
	result, e := tx.ExecContext(ctx, `insert into market_ingest.chart_manifest as m(source,month,batch,format_version,revisions,point_count,checksum,published_at)
 select 'daoshare',$1::date,$2,1,$3,$4,$5,clock_timestamp() where ($3::bigint[]=(select array_agg(id order by id) from (`+heads+`) r))
 on conflict(source,month) do update set batch=excluded.batch,format_version=1,revisions=excluded.revisions,point_count=excluded.point_count,checksum=excluded.checksum,published_at=excluded.published_at where m.batch=excluded.batch-1`, date, old+1, stamp, n, sum)
	if e != nil {
		return false, e
	}
	if k, err := result.RowsAffected(); err != nil || k != 1 {
		return false, ErrChartVersion
	}
	if _, e = tx.ExecContext(ctx, "delete from market_ingest.chart_month where source='daoshare' and month=$1 and batch=$2", date, old); e != nil {
		return false, e
	}
	if e = tx.Commit(); e != nil {
		return false, e
	}
	return true, nil
}

// Use the same snapshot, cursor and result projection as chartQuery. A failed
// optional read must leave the transaction usable for the full-page fallback.
func monthPage(ctx context.Context, tx *sql.Tx, code, start, end, before, token string, fields []string, wanted map[string]bool) ([]byte, error) {
	mode := os.Getenv("CHART_MONTH_READ")
	if mode != "1" && mode != "verify" {
		return nil, nil
	}
	for g := range wanted {
		switch g {
		case "board", "chips", "valuation", "margin", "flow":
		default:
			return nil, nil
		}
	}
	if _, e := tx.ExecContext(ctx, "savepoint month_read"); e != nil {
		return nil, e
	}
	var data []byte
	_, err := tx.ExecContext(ctx, "set local role ql_chart_reader")
	if err == nil {
		err = tx.QueryRowContext(ctx, monthQuery, code, start, end, before, pq.Array(fields), false, token).Scan(&data)
	}
	if mode == "verify" && err != nil {
		return nil, fmt.Errorf("monthly verification: %w", err)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		if _, e := tx.ExecContext(ctx, "rollback to month_read"); e != nil {
			return nil, e
		}
		return nil, nil
	}
	return data, nil
}

var monthQuery = `
with bounds as (
 select date_trunc('month',$2::date::timestamp)::date lo,
 date_trunc('month',least($3::date,nullif($4,'')::date-1)::timestamp)::date hi
), revisions as (
 select date_trunc('month',trade_date::timestamp)::date m,array_agg(id order by id) ids
 from (` + selection + ` and trade_date >= (select lo from bounds) and trade_date < (select hi from bounds)+interval '1 month'` + orderHead + `) h
 group by 1 having bool_and(newest=id and revision_scope='full')
), batches as materialized (
 select case when md5(c.points::text)=c.checksum then c.points end data
 from bounds cross join lateral generate_series(hi::timestamp,lo::timestamp,interval '-1 month') months(d)
 left join revisions r on r.m=d::date
 left join market_ingest.chart_manifest f on f.source='daoshare' and f.month=r.m
 and f.point_count>0 and f.checksum<>'' and f.format_version=1 and f.revisions=r.ids
 left join market_ingest.chart_month c on c.source=f.source and c.month=f.month and c.batch=f.batch and c.symbol=$1
), days as materialized (
 select (p->>'trade_date')::date as day,p from batches cross join lateral jsonb_array_elements(data) p
 where (p->>'trade_date')::date between $2::date and $3::date
 and (nullif($4,'') is null or (p->>'trade_date')::date<nullif($4,'')::date)
 order by day desc limit 251
),points as (
 select day trade_date,p->'bar_close' bar_close,null::jsonb events,p->'top_ready' top_ready,p->'limit_ready' limit_ready,p payload from days
` + strings.Replace(chartResult, "jsonb_strip_nulls(to_jsonb(p))", "p.payload", 1) + `
 having (select count(*)>0 and bool_and(data is not null) from batches)`
