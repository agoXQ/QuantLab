package breadth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func TestNativeDuplicate(t *testing.T) {
	db, worker := directFixture(t)
	ctx := context.Background()
	var revision int64
	check(t, db.QueryRow("select max(id) from market_ingest.daily_revision where dataset='stock_basic' and trade_date=$1", lastDay).Scan(&revision))
	_, e := db.Exec("insert into market_ingest.daily_revision_row select revision_id,26,object_code,payload from market_ingest.daily_revision_row where revision_id=$1 and ordinal=1", revision)
	check(t, e)
	t.Cleanup(func() {
		_, e := db.Exec("delete from market_ingest.daily_revision_row where revision_id=$1 and ordinal=26", revision)
		check(t, e)
		_, e = db.Exec("update market_ingest.daily_revision set row_count=25 where id=$1", revision)
		check(t, e)
	})
	_, e = db.Exec("update market_ingest.daily_revision set row_count=26 where id=$1", revision)
	check(t, e)
	_, e = db.Exec("update market_ingest.batch set last_attempt_at=clock_timestamp() where dataset='daily' and trade_date=$1", lastDay)
	check(t, e)
	v, e := Daily(ctx, worker, "breadth_test", lastDay)
	if e != nil {
		t.Fatal("native duplicate rejected", e)
	}
	var count int
	check(t, db.QueryRow("select count(*) from breadth.feature where version=$1 and day=$2", storageVersion(v), lastDay).Scan(&count))
	if count != 25 {
		t.Fatal("double-counted", count)
	}
	_, e = db.Exec(`update market_ingest.daily_revision_row set payload=payload||'{"list_status":"P"}' where revision_id=$1 and ordinal=26`, revision)
	check(t, e)
	_, e = db.Exec("update market_ingest.batch set last_attempt_at=clock_timestamp() where dataset='daily' and trade_date=$1", lastDay)
	check(t, e)
	if _, e = Daily(ctx, worker, "breadth_test", lastDay); !errors.Is(e, domain.ErrEvidence) || !strings.Contains(e.Error(), "000001.SZ") {
		t.Fatal("missing conflict diagnostic", e)
	}
	var current string
	check(t, db.QueryRow("select version from breadth.current where id").Scan(&current))
	if current != v {
		t.Fatal("lost last valid publication")
	}
}

func TestIssuance(t *testing.T) {
	db, worker := directFixture(t)
	ctx := context.Background()
	const day = "2025-01-03"
	var installed bool
	check(t, db.QueryRow("select to_regclass('breadth.issuance_evidence') is not null").Scan(&installed))
	if !installed {
		t.Fatal("missing day-specific issuance evidence")
	}
	var original int64
	check(t, db.QueryRow("update market_ingest.daily_revision set trade_date='2023-01-03' where dataset='stock_basic' and trade_date=$1 returning id", day).Scan(&original))
	t.Cleanup(func() {
		_, e := db.Exec(`delete from breadth.issuance_evidence where code='301639.SZ';
 delete from breadth.history_master where day='2025-01-03';
 delete from market_ingest.stock_suspension where ts_code='301639.SZ' and trade_date='2025-01-03';
 delete from market_ingest.daily_price where ts_code='301639.SZ' and trade_date='2025-01-03'`)
		check(t, e)
		_, e = db.Exec("update market_ingest.daily_revision set trade_date='2025-01-03' where id=$1", original)
		check(t, e)
	})
	plan := func() Plan { p, e := Audit(ctx, db, lastDay, 60, 20); check(t, e); return p }
	calls := 0
	mock := func(_ context.Context, api string, params map[string]any, f string) (*tushare.Response, error) {
		calls++
		if api != "bak_basic" || params["trade_date"] != "20250103" {
			t.Fatal(api, params)
		}
		d := tushare.ResponseData{Fields: strings.Split(f, ",")}
		for i := 1; i <= 25; i++ {
			d.Items = append(d.Items, []any{fmt.Sprintf("%06d.SZ", i), "20250103", "旧名", nil})
		}
		d.Items = append(d.Items, []any{"301639.SZ", "20250103", "发行中", nil})
		return &tushare.Response{Data: d}, nil
	}
	p := plan()
	if _, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, mock); !errors.Is(e, domain.ErrEvidence) {
		t.Fatal("name alone accepted", e)
	}
	exec := func(q string) { _, e := db.Exec(q); check(t, e) }
	exec("insert into breadth.issuance_evidence(day,code,source_ref) values('2025-01-03','301639.SZ','local-review-A')")
	if _, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, mock); !errors.Is(e, ErrConflict) || calls != 1 {
		t.Fatal("stale plan", e, calls)
	}
	p = plan()
	n, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, mock)
	if n != 1 || e != nil {
		t.Fatal("verified issuance rejected", e)
	}
	v, e := Daily(ctx, worker, "breadth_test", lastDay)
	check(t, e)
	if plan().History[day] == "" {
		t.Fatal("missing verified day")
	}
	reject := func() {
		if _, e := Daily(ctx, worker, "breadth_test", lastDay); e == nil {
			t.Fatal("published despite contradictory or missing proof")
		}
		var current string
		check(t, db.QueryRow("select version from breadth.current where id").Scan(&current))
		if current != v {
			t.Fatal("previous version lost")
		}
	}
	exec("insert into market_ingest.stock_suspension values('daoshare','2025-01-03','301639.SZ','S','')")
	reject()
	exec("delete from market_ingest.stock_suspension where trade_date='2025-01-03' and ts_code='301639.SZ'")
	exec("insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)values('daoshare','daily','2025-01-03','301639.SZ',10)")
	reject()
	exec("delete from market_ingest.daily_price where trade_date='2025-01-03' and ts_code='301639.SZ'")
	exec("update breadth.issuance_evidence set day='2025-01-02' where code='301639.SZ'")
	reject()
	other := plan()
	if _, e := ImportHistory(ctx, db, "breadth_test", other, other.Digest, mock); !errors.Is(e, domain.ErrEvidence) {
		t.Fatal("proof leaked across days", e)
	}
	exec("delete from breadth.issuance_evidence where code='301639.SZ'")
	reject()
	p = plan()
	if _, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, mock); !errors.Is(e, domain.ErrEvidence) {
		t.Fatal("revoked evidence reused", e)
	}
	exec("insert into breadth.issuance_evidence(day,code,source_ref) values('2025-01-03','301639.SZ','local-review-B')")
	p = plan()
	if n, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, mock); n != 1 || e != nil {
		t.Fatal("proof replacement failed", e)
	}
	next, e := Daily(ctx, worker, "breadth_test", lastDay)
	if e != nil || next == v {
		t.Fatalf("proof change must create a fresh snapshot: %v", e)
	}
	var actual int
	check(t, db.QueryRow("select count(*) from breadth.feature where version=$1 and day=$2", storageVersion(next), day).Scan(&actual))
	if actual != 25 {
		t.Fatalf("issuance affected active count: %d", actual)
	}
}
