package breadth

import (
	"context"
	"strings"
	"testing"
)

func TestPlan(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	p, e := Audit(ctx, db, "2025-01-04", 60, 1200)
	check(t, e)
	if len(p.Days) != 309 || p.From != "2024-03-02" || len(p.Digest) != 64 || p.Source == "" || p.Estimate < 300 {
		t.Fatalf("wrong audit: %s days=%d requests=%d", p.From, len(p.Days), p.Estimate)
	}
	again, e := Audit(ctx, db, p.To, 60, 1200)
	check(t, e)
	if again.Digest != p.Digest {
		t.Fatal("non-deterministic")
	}
	for _, bad := range []int{0, 61} {
		if _, e = Audit(ctx, db, p.To, bad, 100); e == nil {
			t.Error("invalid window")
		}
	}
	if _, e = Audit(ctx, db, "2024-03-03", 60, 100); e == nil || !strings.Contains(e.Error(), "calendar") {
		t.Fatal("incomplete calendar accepted", e)
	}
	if _, e = Audit(ctx, db, "2024-01-02", 1, 100); e == nil {
		t.Fatal("missing revision accepted")
	}
}

func TestUnpublishedPlan(t *testing.T) {
	db := fixture(t)
	_, e := db.Exec(`insert into market_ingest.session select 'daoshare',date '2000-01-01'+i,true from generate_series(0,249)i on conflict do nothing`)
	check(t, e)
	t.Cleanup(func() {
		_, e := db.Exec("delete from market_ingest.session where source='daoshare' and trade_date between '2000-01-01' and '2000-09-06'")
		check(t, e)
	})
	var id int64
	check(t, db.QueryRow(`insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint,withdrawn) values('daoshare','stock_basic','2000-09-06',1,now(),0,'withdrawn',true) returning id`).Scan(&id))
	t.Cleanup(func() { _, e := db.Exec("delete from market_ingest.daily_revision where id=$1", id); check(t, e) })
	if _, e = Audit(context.Background(), db, "2000-09-06", 1, 100); e == nil || !strings.Contains(e.Error(), "revision") {
		t.Fatal("withdrawn revision accepted", e)
	}
}
