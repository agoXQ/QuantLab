package forward

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
)

func TestPreparationOutsideTransaction(t *testing.T) {
	s, p := fixture(t)
	s.DB.SetMaxOpenConns(1)
	old := s.Days
	s.Days = func(c context.Context, d time.Time) ([]time.Time, error) {
		if n := s.DB.Stats().InUse; n != 0 {
			t.Errorf("account connection held during calendar read: %d", n)
		}
		return old(c, d)
	}
	create(t, s, p)
}
func TestPrepareReuse(t *testing.T) {
	s, p := fixture(t)
	n, days := 0, 0
	old := s.Days
	s.Days = func(c context.Context, d time.Time) ([]time.Time, error) { days++; return old(c, d) }
	s.Prepare = func(context.Context, *backtestjob.BacktestJob) error { n++; return nil }
	rev := "1"
	s.Revision = func(context.Context) (string, error) { return rev, nil }
	if _, e := s.Call(ctx, 7, "preview", "", p); e != nil {
		t.Fatal(e)
	}
	create(t, s, p)
	if n != 1 || days != 2 {
		t.Errorf("want one analysis and two calendar reads, got %d %d", n, days)
	}
	rev = "2"
	if _, e := s.Call(ctx, 7, "create", "new", p); !errors.Is(e, Conflict) || n != 2 {
		t.Fatal("revision not rechecked", e, n)
	}
	if _, e := s.Call(ctx, 9, "preview", "", p); e == nil {
		t.Fatal("authorization bypass")
	}
}
func TestStageLogging(t *testing.T) {
	s, p := fixture(t)
	var b bytes.Buffer
	old := log.Writer()
	log.SetOutput(&b)
	defer log.SetOutput(old)
	create(t, s, p)
	s.Days = func(context.Context, time.Time) ([]time.Time, error) { return nil, context.Canceled }
	_, _ = s.Call(ctx, 7, "create", "sensitive-key", p)
	for _, k := range []string{"stage=calendar", "stage=commit", "elapsed=", "result=canceled"} {
		if !strings.Contains(b.String(), k) {
			t.Error("missing", k)
		}
	}
	for _, k := range []string{"sensitive-key", "XG:", "capital=100000"} {
		if strings.Contains(b.String(), k) {
			t.Error("leaked", k)
		}
	}
}

func TestConcurrentCommandAndRollback(t *testing.T) {
	s, p := fixture(t)
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal(e)
	}
	p["digest"] = v["digest"]
	if _, e = s.DB.Exec("alter table forward_snapshots add constraint fail_snapshot check(false)"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Call(ctx, 7, "create", "key", p); e == nil {
		t.Fatal("expected constraint failure")
	}
	var n int
	if e = s.DB.QueryRow("select (select count(*) from forward_accounts)+(select count(*) from forward_requests)").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if _, e = s.DB.Exec("alter table forward_snapshots drop constraint fail_snapshot"); e != nil {
		t.Fatal(e)
	}
	ids := make(chan any, 8)
	for i := 0; i < 8; i++ {
		go func() {
			a, e := s.Call(ctx, 7, "create", "key", p)
			if e != nil {
				t.Error(e)
			}
			ids <- a["account_id"]
		}()
	}
	first := <-ids
	for i := 1; i < 8; i++ {
		if <-ids != first {
			t.Error("different account")
		}
	}
	if e = s.DB.QueryRow("select count(*) from forward_accounts").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	p["capital"] = "5000"
	if _, e = s.Call(ctx, 7, "create", "key", p); !errors.Is(e, Conflict) {
		t.Fatal(e)
	}
}
func TestSeasonChangedDuringPreparation(t *testing.T) {
	s, _ := fixture(t)
	if _, e := s.DB.Exec("insert into forward_seasons(id,title,starts,ends,capital) values(1,'test','2026-12-21','2026-12-25',100000)"); e != nil {
		t.Fatal(e)
	}
	p := M{"mode": "contest", "strategy_id": "1", "version_id": "2", "season_id": "1", "nickname": "n", "display_name": "d", "public_consent": true}
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal(e)
	}
	p["digest"] = v["digest"]
	old := s.Days
	s.Days = func(c context.Context, d time.Time) ([]time.Time, error) {
		if _, e := s.DB.ExecContext(c, "delete from forward_seasons where id=1;insert into forward_seasons(id,title,starts,ends,capital) values(1,'replacement','2026-12-21','2026-12-25',200000)"); e != nil {
			return nil, e
		}
		return old(c, d)
	}
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, e = s.Call(c, 7, "create", "season", p); !errors.Is(e, Conflict) {
		t.Fatal(e)
	}
}
func TestCacheBoundaries(t *testing.T) {
	var c preparationCache
	var out string
	c.put(ctx, "expired", "x", -time.Second)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	c.put(canceled, "canceled", "x", time.Minute)
	c.put(ctx, "large", strings.Repeat("x", 65537), time.Minute)
	for _, k := range []string{"expired", "canceled", "large"} {
		if c.get(k, &out) {
			t.Fatal(k)
		}
	}
	for i := 0; i < 300; i++ {
		c.put(ctx, string(rune(i)), strings.Repeat("x", 24000), time.Minute)
	}
	if c.bytes > 5<<20 || len(c.items) > 256 {
		t.Fatal(c.bytes, len(c.items))
	}
}

type countingSource struct {
	*source
	reads int
	owner int64
}

func (c *countingSource) ForwardOwner(context.Context, int64) (int64, string, error) {
	return c.owner, c.v.Title, nil
}
func (c *countingSource) Resolve(x context.Context, sid, vid int64) (*strategysync.StrategySnapshot, error) {
	c.reads++
	return c.source.Resolve(x, sid, vid)
}
func TestCachedOwnershipAndCalendar(t *testing.T) {
	s, p := fixture(t)
	r := &countingSource{s.Resolver.(*source), 0, 7}
	s.Resolver = r
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil || again["digest"] != v["digest"] || r.reads != 1 {
		t.Fatal(e, r.reads)
	}
	r.owner = 8
	if _, e = s.Call(ctx, 7, "preview", "", p); e == nil {
		t.Fatal("stale ownership")
	}
	r.owner = 7
	p["digest"] = v["digest"]
	old := s.Days
	s.Days = func(c context.Context, d time.Time) ([]time.Time, error) { return old(c, d.AddDate(0, 0, 3)) }
	if _, e = s.Call(ctx, 7, "create", "calendar", p); !errors.Is(e, Conflict) || r.reads != 2 {
		t.Fatal("stale calendar", e, r.reads)
	}
}

func TestAnalysisKeyTracksInputs(t *testing.T) {
	s, p := fixture(t)
	r := s.Resolver.(*source)
	calls := 0
	s.Prepare = func(_ context.Context, j *backtestjob.BacktestJob) error {
		calls++
		j.Config.Adjustment = "none"
		j.Config.RequiresAmount = true
		j.Config.LookbackBars = 80
		return nil
	}
	preview := func() M {
		t.Helper()
		v, e := s.Call(ctx, 7, "preview", "", p)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	a := preview()
	if preview()["digest"] != a["digest"] || calls != 1 {
		t.Fatal("cold and warm differ")
	}
	r.v.BuyRule = "C>20"
	if preview()["digest"] == a["digest"] || calls != 2 {
		t.Fatal("stale rule")
	}
	r.v.VersionID = 3
	p["version_id"] = "3"
	preview()
	if calls != 3 {
		t.Fatal("stale version")
	}
	s.AnalysisVersion = "next"
	preview()
	if calls != 4 {
		t.Fatal("stale analyzer")
	}
}
func TestUnpublishedDaysNotCached(t *testing.T) {
	s, p := fixture(t)
	n := 0
	s.PublishedDays = func(c context.Context, d time.Time) ([]time.Time, bool, error) {
		n++
		days, e := s.Days(c, d)
		return days, false, e
	}
	for i := 0; i < 2; i++ {
		if _, e := s.Call(ctx, 7, "preview", "", p); e != nil {
			t.Fatal(e)
		}
	}
	if n != 2 {
		t.Fatal("derived calendar was cached")
	}
}
