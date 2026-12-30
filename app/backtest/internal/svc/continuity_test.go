package svc

import (
	"database/sql"
	"os"
	"testing"

	"github.com/lib/pq"
)

// Compare two isolated copies without moving quotes between databases.
// Internal absences are candidates for investigation, not inferred halts.
func TestWideContinuity(t *testing.T) {
	a, b := os.Getenv("QL38_WIDE"), os.Getenv("QL35_SAMPLE")
	if a == "" || b == "" {
		t.Skip("dedicated wide and source copies required")
	}
	db, e := sql.Open("postgres", a)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	archive, e := sql.Open("postgres", b)
	if e != nil {
		t.Fatal(e)
	}
	defer archive.Close()
	var days pq.StringArray
	if e = archive.QueryRow(`select array_agg(trade_date::text order by trade_date) from market_ingest.session where source='daoshare' and is_open and trade_date between '2024-01-01' and '2026-06-22'`).Scan(&days); e != nil || len(days) != 595 {
		t.Fatal(e, len(days))
	}
	var mismatches int
	if e = db.QueryRow(`select count(*) from (select unnest($1::date[]) d) a full join (select trade_date d from trading_calendar where is_open and trade_date between '2024-01-01' and '2026-06-22') b using(d) where a.d is null or b.d is null`, days).Scan(&mismatches); e != nil || mismatches != 0 {
		t.Fatal(e, mismatches)
	}
	rows, e := db.Query(`with cal as materialized(select trade_date,row_number() over(order by trade_date) n from trading_calendar where is_open),
 intervals as (select stock_code,n,lag(n) over(partition by stock_code order by trade_date) prev from market_bar join cal using(trade_date) where period='day' and data_version='2026.06.18.135738'),
 holes as (select stock_code,generate_series(prev+1,n-1) n from intervals where n>prev+1)
 select trade_date::text,array_agg(stock_code||case exchange when 'SZSE' then '.SZ' when 'SSE' then '.SH' when 'BSE' then '.BJ' else '.unknown' end order by stock_code)
 from holes join cal using(n) join security using(stock_code) group by 1 order by 1`)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	total := 0
	var dates []string
	gaps := map[string]pq.StringArray{}
	for rows.Next() {
		var day string
		var n pq.StringArray
		if e := rows.Scan(&day, &n); e != nil {
			t.Fatal(e)
		}
		total += len(n)
		dates = append(dates, day)
		gaps[day] = n
	}
	if rows.Err() != nil || total != 11021 {
		t.Fatal(rows.Err(), total)
	}
	available, e := archive.Query(`select trade_date::text,bool_or(dataset='daily' and status='complete'),bool_or(dataset='suspend_d' and status='complete') from market_ingest.batch where source='daoshare' and trade_date=any($1::date[]) and dataset in ('daily','suspend_d') group by 1`, pq.Array(dates))
	if e != nil {
		t.Fatal(e)
	}
	defer available.Close()
	matched := map[string]bool{}
	for available.Next() {
		var day string
		var daily, suspend bool
		if e = available.Scan(&day, &daily, &suspend); e != nil {
			t.Fatal(e)
		}
		matched[day] = daily && suspend
	}
	if available.Err() != nil {
		t.Fatal(available.Err())
	}
	var daysToCheck, symbols pq.StringArray
	count := 0
	for _, day := range dates {
		if matched[day] {
			count++
			for _, code := range gaps[day] {
				daysToCheck = append(daysToCheck, day)
				symbols = append(symbols, code)
			}
		}
		t.Logf("gap %s %d %v", day, len(gaps[day]), matched[day])
	}
	var suspended, quoted, unknown int
	err := archive.QueryRow(`with candidate as(
 select d,s, count(*)filter(where dataset='daily' and (payload->>'close')::numeric>0 and (payload->>'vol')::numeric>0) prices,
 count(*)filter(where dataset='suspend_d' and payload->>'suspend_type'='S' and coalesce(payload->>'suspend_timing','')='') halts
 from unnest($1::date[],$2::text[]) p(d,s)
 left join market_ingest.daily_revision r on r.trade_date=d and r.source='daoshare' and not r.withdrawn and r.dataset in ('daily','suspend_d')
 left join market_ingest.daily_revision_row o on o.revision_id=r.id and o.object_code=s
 group by d,s)
 select count(*)filter(where halts=1 and prices=0),count(*)filter(where halts=0 and prices=1),count(*)filter(where halts+prices<>1) from candidate`, daysToCheck, symbols).Scan(&suspended, &quoted, &unknown)
	if err != nil || suspended+quoted+unknown != len(symbols) {
		t.Fatal(err)
	}
	t.Logf("suspended=%d quoted=%d unresolved=%d", suspended, quoted, total-quoted-suspended)
	t.Logf("calendar=%d gaps=%d dates=%d with_both_sources=%d", len(days), total, len(dates), count)
}
