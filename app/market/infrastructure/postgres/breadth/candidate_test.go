package breadth

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"testing"
	"time"
)

func TestCandidate(t *testing.T) {
	ctx := context.Background()
	db := seed(t)
	const day = "2025-01-04"
	_, e := db.Exec("update market_ingest.batch set last_attempt_at=clock_timestamp() where trade_date=$1 and dataset='daily'", day)
	check(t, e)
	old, e := Build(ctx, db, day)
	check(t, e)
	p, e := Audit(ctx, db, day, 1, 1200)
	check(t, e)
	x := sampleEvidence(p)
	x.Stocks = x.Stocks[:25]
	x.Indices = nil
	x.Revision = fmt.Sprint(time.Now().UnixNano())
	h, e := SaveEvidence(ctx, db, p, x, digest(x))
	if e != nil {
		t.Fatal("independent stock evidence rejected", e)
	}
	if _, e = Prepare(ctx, db, p, h, old); e == nil {
		t.Fatal("missing staged data accepted")
	}
	mock := func(_ context.Context, api string, params map[string]any, _ string) (*tushare.Response, error) {
		d := tushare.ResponseData{Items: [][]any{}}
		switch api {
		case "index_daily":
			d.Fields = []string{"ts_code", "trade_date", "close"}
			d.Items = [][]any{{params["ts_code"], params["trade_date"], 123.0}}
		case "index_weight":
			d.Fields = []string{"index_code", "trade_date", "con_code", "weight"}
		case "suspend_d":
			d.Fields = []string{"ts_code", "trade_date", "suspend_type", "suspend_timing"}
		default:
			t.Fatal(api)
		}
		return &tushare.Response{Data: d}, nil
	}
	_, e = Fetch(ctx, db, p, p.Digest, p.Gaps, mock)
	check(t, e)
	v, e := Prepare(ctx, db, p, h, old)
	check(t, e)
	again, e := Prepare(ctx, db, p, h, old)
	check(t, e)
	if again != v || v == old {
		t.Fatal("non-idempotent")
	}
	current := func() string {
		var s string
		check(t, db.QueryRow("select version from breadth.current").Scan(&s))
		return s
	}
	if current() != old || Switch(ctx, db, v, "bad", false) == nil {
		t.Fatal("unguarded activation")
	}
	check(t, Switch(ctx, db, v, old, false))
	if current() != v {
		t.Fatal("not activated")
	}
	defer func() {
		if current() == v {
			check(t, Switch(ctx, db, v, old, true))
		}
	}()
	var n int
	check(t, db.QueryRow("select count(*) from breadth.calendar where version=$1", v).Scan(&n))
	var prior int
	check(t, db.QueryRow("select count(*) from breadth.calendar where version=$1", old).Scan(&prior))
	if n != prior || prior < 310 {
		t.Fatal("truncated history", n)
	}
	check(t, db.QueryRow("select count(*) from breadth.benchmark where version=$1 and day=$2", v, day).Scan(&n))
	if n != 4 {
		t.Fatal("missing benchmarks", n)
	}
	// A correction replaces only the reviewed date in the candidate.
	x.Revision += ".2"
	x.Stocks[0].Name = "corrected"
	h2, e := SaveEvidence(ctx, db, p, x, digest(x))
	check(t, e)
	revised, e := Prepare(ctx, db, p, h2, v)
	check(t, e)
	if revised == v || current() != v {
		t.Fatal("revision leaked into active version")
	}
	var name string
	check(t, db.QueryRow("select name from breadth.feature where version=$1 and day=$2 and code='000001.SZ'", revised, day).Scan(&name))
	if name != "corrected" {
		t.Fatal("correction missing", name)
	}
	check(t, Switch(ctx, db, revised, v, false))
	check(t, Switch(ctx, db, revised, v, true))
	check(t, Switch(ctx, db, v, old, true))
	if current() != old {
		t.Fatal("rollback")
	}
	_, e = db.Exec("update market_ingest.batch set last_attempt_at=clock_timestamp() where trade_date=$1 and dataset='daily'", day)
	check(t, e)
	if Switch(ctx, db, v, old, false) == nil {
		t.Fatal("stale activation")
	}
}
