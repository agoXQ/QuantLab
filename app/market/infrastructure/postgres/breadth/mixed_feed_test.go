//go:build breadthfeed

package breadth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMixedSchedule(t *testing.T) {
	db := mixedDB(t)
	ctx := context.Background()
	db.SetMaxOpenConns(1)
	_, e := db.Exec("begin")
	check(t, e)
	defer db.Exec("rollback")
	run := func(sql string) { t.Helper(); _, e := db.Exec(sql); check(t, e) }
	status := func(done bool, missing string) {
		t.Helper()
		got, m, _, e := Readiness(ctx, db, recoveryDay)
		check(t, e)
		if got != done || m != missing {
			t.Errorf("want %v/%s got %v/%s", done, missing, got, m)
		}
	}
	status(true, "")
	run("savepoint original")
	run("insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint,withdrawn) values('daoshare','adj_factor','2026-12-10',1,now(),0,'withdrawn',true)")
	// This pre-cutover revision changes only the ordinary reader's digest.
	status(false, "")
	run("rollback to original")
	status(true, "")
	run("update market_ingest.batch set last_attempt_at=clock_timestamp()+interval '1 day' where trade_date='2026-12-24' and dataset='daily'")
	status(false, "")
	run("delete from market_ingest.daily_price where dataset='index_daily' and trade_date='2026-12-24' and ts_code in ('000852.SH','000905.SH')")
	status(false, "index_daily")
	run("update breadth.current set as_of='2026-12-25'")
	status(true, "")
}

func TestMixedPrivilegesAndZone(t *testing.T) {
	db := mixedDB(t)
	tx, e := db.Begin()
	check(t, e)
	defer tx.Rollback()
	var native, composite string
	check(t, tx.QueryRow("select breadth_feed.reader_frontier($1)", recoveryDay).Scan(&native))
	_, e = tx.Exec("set local role rehearsal_worker; set local timezone='Asia/Shanghai'")
	check(t, e)
	check(t, tx.QueryRow(frontier, recoveryDay).Scan(&composite))
	if !strings.HasPrefix(composite, native+"-feed-") {
		t.Fatalf("UTC prefix changed: %s", composite)
	}
	var permitted bool
	check(t, tx.QueryRow(`select has_table_privilege(current_user,c.oid,'select') from pg_class c join pg_namespace n on c.relnamespace=n.oid where n.nspname='market_ingest' and c.relname='batch'`).Scan(&permitted))
	if permitted {
		t.Fatal("worker can read shared batch directly")
	}
	check(t, tx.QueryRow(`select exists(select 1 from pg_proc p join pg_namespace n on p.pronamespace=n.oid cross join lateral aclexplode(p.proacl) a where n.nspname='breadth_feed' and p.proname='reader_frontier' and a.grantee=0)`).Scan(&permitted))
	if permitted {
		t.Fatal("public execution allowed")
	}
}

// Only on the small synthetic database. A withdrawal in the live table for
// a sealed day is invisible to the feed. The raw half must still veto commit.
func TestMixedConcurrentWithdrawal(t *testing.T) {
	db := mixedDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var old string
	check(t, db.QueryRowContext(ctx, "select version from breadth.current where id").Scan(&old))
	var n int
	check(t, db.QueryRowContext(ctx, "select count(*) from breadth.feature where day=$1", recoveryDay).Scan(&n))
	if n != 25 {
		t.Skip("concurrency fixture uses 25 symbols")
	}
	tx, e := db.BeginTx(ctx, nil)
	check(t, e)
	defer tx.Rollback()
	_, e = tx.ExecContext(ctx, "lock table breadth.feature in share mode")
	check(t, e)
	insert := func() {
		var id int64
		check(t, db.QueryRowContext(ctx, `insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint,withdrawn)
 values('daoshare','adj_factor','2026-12-10',1,now(),0,'d6-concurrency',true) returning id`).Scan(&id))
		t.Cleanup(func() {
			_, e := db.Exec("delete from market_ingest.daily_revision where id=$1 and fingerprint='d6-concurrency'", id)
			check(t, e)
		})
	}
	insert()
	result := make(chan error, 1)
	go func() { _, err := Daily(ctx, db, "breadth_rehearsal", recoveryDay); result <- err }()
	for {
		var waiting bool
		check(t, db.QueryRowContext(ctx, "select exists(select from pg_locks where relation='breadth.feature'::regclass and not granted)").Scan(&waiting))
		if waiting {
			break
		}
		select {
		case err := <-result:
			t.Fatalf("unexpected early completion %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	insert()
	check(t, tx.Rollback())
	if err := <-result; !errors.Is(err, ErrConflict) {
		t.Fatalf("missed withdrawal %v", err)
	}
	var got string
	check(t, db.QueryRow("select version from breadth.current where id").Scan(&got))
	if got != old {
		t.Fatal("pointer changed after conflict")
	}
}
