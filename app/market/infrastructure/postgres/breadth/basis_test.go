package breadth

import (
	"context"
	"testing"
)

func TestMembershipDate(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	v, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	_, e = db.Exec(`create table if not exists breadth.index_basis(version text,day date,pool text,source_day date,revision bigint,hash text,reason text,primary key(version,day,pool))`)
	check(t, e)
	_, e = db.Exec(`insert into breadth.index_basis values($1,'2025-01-04','000300.SH','2024-12-31',1,'fixture',''),($1,'2025-01-03','000300.SH',null,null,null,'无完整名单') on conflict do nothing`, v)
	check(t, e)
	t.Cleanup(func() { db.Exec("delete from breadth.index_basis where version=$1", v) })
	q := Query{Scope: "index", Code: "000300.SH", Date: "2025-01-04"}
	r, e := Read(ctx, db, q)
	check(t, e)
	points := r["series"].([]Result)
	if r["membership_date"] != "2024-12-31" || points[59]["membership_date"] != r["membership_date"] {
		t.Fatal("missing basis")
	}
	if x, ok := points[58]["membership_date"]; !ok || x != nil || points[58]["status"] != "missing" {
		t.Fatal("missing must be explicit")
	}
	if _, ok := points[57]["membership_date"]; ok {
		t.Fatal("fabricated legacy date")
	}
	q.Snapshot = r["snapshot"].(string)
	q.Metric = "above"
	q.Period = 5
	q.Page = 1
	detail, e := Read(ctx, db, q)
	check(t, e)
	if detail["membership_date"] != r["membership_date"] {
		t.Fatal("details")
	}
}
func TestReconcile(t *testing.T) {
	ctx := context.Background()
	db := seed(t)
	_, e := db.Exec(candidateSchema)
	check(t, e)
	v := "report-fixture"
	_, e = db.Exec(`insert into breadth.index_basis values($1,'2025-01-04','000300.SH','2024-12-31',1,'fixture',''),($1,'2025-01-04','000905.SH','2025-01-04',1,'fixture',''),($1,'2025-01-04','000852.SH',null,null,null,'missing') on conflict do nothing`, v)
	check(t, e)
	r, e := Reconcile(ctx, db, v)
	check(t, e)
	if len(r) != 1 || r[0].Same != 1 || r[0].Carried != 1 || r[0].Missing != 1 {
		t.Fatal("wrong day buckets", r)
	}
}
