package forward

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	impl "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
)

type signals struct{}

func (signals) Execute(_ context.Context, r executor.Request) (*executor.Result, error) {
	if r.Formula != "XG:C>10;" {
		return nil, Invalid
	}
	return &executor.Result{Signals: []executor.Signal{{StockCode: "B", Action: "BUY"}}}, nil
}

func market(s *Service) {
	s.Matcher = impl.NewNextOpenEngine(impl.EngineConfig{})
	s.Executor = signals{}
	s.Ready = func(context.Context, time.Time) error { return nil }
	s.Bars = func(_ context.Context, d time.Time, _ int) (map[string][]marketdata.Bar, string, error) {
		return map[string][]marketdata.Bar{"B": {{TradeDate: midnight(d), Close: 11, Volume: 100}}}, "daily1", nil
	}
	s.Opening = func(_ context.Context, d time.Time, _ []string) (map[string]matching.BarSnapshot, string, error) {
		return map[string]matching.BarSnapshot{"B": {Open: 10, FillTime: d}}, "open1", nil
	}
}

func TestRestart(t *testing.T) {
	s, p := fixture(t)
	a := create(t, s, p)
	market(s)
	s.Resolver = nil
	now := s.Now().Add(time.Minute)
	s.Now = func() time.Time { return now }
	if e := s.Step(ctx); e != nil {
		t.Fatal(e)
	}
	now = time.Date(2026, 12, 21, 9, 30, 0, 0, zone)
	if e := s.Step(ctx); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("advanced during session", e)
	}
	now = now.Add(12 * time.Hour)
	old, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Step(ctx); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("duplicate claim", e)
	}
	if _, e = s.DB.Exec("update forward_accounts set lease_until=null"); e != nil {
		t.Fatal(e)
	}
	restart := Service{Runtime: s.Runtime, DB: s.DB, Resolver: s.Resolver, Now: s.Now, Days: s.Days}
	if e = restart.Step(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.process(ctx, old); e == nil {
		t.Fatal("stale lease")
	}
	var n int
	if e = s.DB.QueryRow("select count(*) from forward_fills").Scan(&n); e != nil || n != 1 {
		t.Fatal("fill", n, e)
	}
	for _, op := range []string{"orders", "daily", "detail", "list"} {
		if _, e = s.Call(ctx, 7, op, "", a); e != nil {
			t.Fatal(op, e)
		}
	}
	if e = s.Step(ctx); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("replayed settlement", e)
	}
	var count int
	if e = s.DB.QueryRow("select count(*) from forward_daily").Scan(&count); e != nil || count != 2 {
		t.Fatal("daily", count, e)
	}
}

func TestPostCloseAtomic(t *testing.T) {
	s, p := fixture(t)
	a := create(t, s, p)
	market(s)
	now := s.Now().Add(time.Minute)
	s.Now = func() time.Time { return now }
	if e := s.Step(ctx); e != nil {
		t.Fatal(e)
	}
	now = time.Date(2026, 12, 21, 21, 10, 0, 0, zone)
	bars := s.Bars
	s.Bars = func(context.Context, time.Time, int) (map[string][]marketdata.Bar, string, error) {
		return nil, "", Unavailable
	}
	if e := s.Step(ctx); !errors.Is(e, Unavailable) {
		t.Fatal("missing close must prevent fill", e)
	}
	var n int
	if e := s.DB.QueryRow("select count(*) from forward_fills").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	d, e := s.Call(ctx, 7, "detail", "", a)
	if e != nil || d["blocked_reason"] == nil || !strings.Contains(str(d, "as_of"), "12-18") {
		t.Fatal(d, e)
	}
	if _, e = s.DB.Exec("update forward_accounts set lease_until=null"); e != nil {
		t.Fatal(e)
	}
	s.Bars = bars
	if e = s.Step(ctx); e != nil {
		t.Fatal(e)
	}
	var filled, booked string
	if e = s.DB.QueryRow("select payload->>'filled_at',payload->>'booked_at' from forward_fills").Scan(&filled, &booked); e != nil || !strings.Contains(filled, "09:30") || !strings.Contains(booked, "21:10") {
		t.Fatal(filled, booked, e)
	}
}

func TestLateAndCorrupt(t *testing.T) {
	s, p := fixture(t)
	market(s)
	a := create(t, s, p)
	now := s.Now().Add(72 * time.Hour)
	s.Now = func() time.Time { return now }
	if e := s.Step(ctx); e != nil {
		t.Fatal(e)
	}
	var n int
	if e := s.DB.QueryRow("select count(*) from forward_orders").Scan(&n); n != 0 || e != nil {
		t.Fatal("backfilled", n, e)
	}
	if _, e := s.DB.Exec("update forward_snapshots set digest='broken'"); e == nil {
		t.Fatal("snapshot was mutable")
	}
	// Simulate storage corruption only inside this test schema.
	if _, e := s.DB.Exec("alter table forward_snapshots disable trigger forward_snapshot_immutable; update forward_snapshots set digest='broken'"); e != nil {
		t.Fatal(e)
	}
	now = now.Add(time.Hour)
	if e := s.Step(ctx); !errors.Is(e, Unavailable) {
		t.Fatal(e)
	}
	d, e := s.Call(ctx, 7, "detail", "", a)
	if e != nil || d["blocked_reason"] == nil {
		t.Fatal(d, e)
	}
}

func TestRanks(t *testing.T) {
	s, _ := fixture(t)
	_, e := s.DB.Exec(`insert into forward_seasons(id,title,starts,ends,capital) values(1,'S','2026-12-21','2026-12-25',100000);
 insert into forward_accounts(owner_id,strategy_id,version_id,version_no,title,mode,status,capital,first_close) select i,i,i,'1','hidden','contest','active',100000,now() from generate_series(1,3)i;
 insert into forward_entries(season_id,account_id,owner_id,strategy_id,nickname,display_name) select 1,i,i,i,'user','strategy' from generate_series(1,3)i;
 insert into forward_daily select i,'2026-12-21',case when i=3 then 105000 else 110000 end,case when i=3 then 1.05 else 1.1 end,0,0 from generate_series(1,3)i;
 insert into forward_daily values(1,'2026-12-22',130000,1.3,20000,0)`)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.publish(ctx); e != nil {
		t.Fatal(e)
	}
	p := M{"season_id": "1", "entry_id": "1"}
	b, e := s.Call(ctx, 0, "board", "", p)
	if e != nil || b["date"] != "2026-12-21" || b["waiting"] != true {
		t.Fatal(b, e)
	}
	for i, r := range []float64{1, 1, 3} {
		if b["items"].([]any)[i].(M)["rank"] != r {
			t.Fatal(b)
		}
	}
	m, e := s.Call(ctx, 0, "entry", "", p)
	raw, _ := json.Marshal(m)
	if e != nil || strings.Contains(string(raw), "account_id") || len(m["curve"].([]any)) != 1 {
		t.Fatal(m, e)
	}
	if _, e = s.Call(ctx, 1, "stop", "bye", M{"account_id": "1"}); e != nil {
		t.Fatal(e)
	}
	b, e = s.Call(ctx, 0, "board", "", p)
	if e != nil || b["items"].([]any)[2].(M)["rank"] != nil {
		t.Fatal(b, e)
	}
}

func TestCloseBoundaryAndRecheck(t *testing.T) {
	s, p := fixture(t)
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal(e)
	}
	p["digest"] = v["digest"]
	at := s.Now().Add(time.Minute)
	s.Now = func() time.Time { return at }
	if _, e = s.Call(ctx, 7, "create", "old", p); !errors.Is(e, Conflict) {
		t.Fatal("crossed cutoff", e)
	}
	a := create(t, s, p)
	if a["first_close"] != "2026-12-21T15:00:00+08:00" {
		t.Fatal(a)
	}
}

func TestStoppedLease(t *testing.T) {
	s, p := fixture(t)
	market(s)
	a := create(t, s, p)
	at := s.Now().Add(time.Hour)
	s.Now = func() time.Time { return at }
	v, e := s.claim(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Call(ctx, 7, "stop", "s", a); e != nil {
		t.Fatal(e)
	}
	if e = s.process(ctx, v); e == nil {
		t.Fatal("stopped account advanced")
	}
	var n int
	if e = s.DB.QueryRow("select count(*) from forward_daily").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}

func TestMarkLoad(t *testing.T) {
	s, p := fixture(t)
	market(s)
	now := s.Now()
	s.Now = func() time.Time { return now }
	const size = 32
	// Keep the 32-account load across four independent authors.
	for i := 0; i < size; i++ {
		owner := int64(7 + i/8)
		s.Resolver.(*source).v.AuthorID = owner
		v, e := s.Call(ctx, owner, "preview", "", p)
		if e != nil {
			t.Fatal(e)
		}
		p["digest"] = v["digest"]
		if _, e = s.Call(ctx, owner, "create", time.Now().String(), p); e != nil {
			t.Fatal(e)
		}
	}
	now = now.Add(time.Minute)
	for i := 0; i < size; i++ {
		if e := s.Step(ctx); e != nil {
			t.Fatal(e)
		}
	}
	now = time.Date(2026, 12, 21, 21, 30, 0, 0, zone)
	start := time.Now()
	for i := 0; i < size; i++ {
		if e := s.Step(ctx); e != nil {
			t.Fatal(e)
		}
	}
	t.Log("settlements", size, time.Since(start))
	var n int
	if e := s.DB.QueryRow("select count(*) from forward_accounts where checkpoint#>>'{Port,Positions,B,market_price}'='11' and quote is null").Scan(&n); e != nil || n != size {
		t.Fatal(n, e)
	}
	if e := s.Step(ctx); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("duplicate event", e)
	}
}

func TestEndMustTrade(t *testing.T) {
	s, _ := fixture(t)
	_, e := s.DB.Exec("insert into forward_seasons(id,title,starts,ends,capital) values(1,'weekend','2026-12-21','2026-12-26',100000)")
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Call(ctx, 7, "preview", "", M{"mode": "contest", "strategy_id": "1", "version_id": "2", "season_id": "1", "nickname": "a", "display_name": "b"})
	if e == nil {
		t.Fatal("season without final close accepted")
	}
}

func TestSeasonGuards(t *testing.T) {
	s, _ := fixture(t)
	if _, e := s.DB.Exec("insert into forward_seasons(id,title,starts,ends,capital) values(1,'test','2026-12-21','2026-12-25',100000)"); e != nil {
		t.Fatal(e)
	}
	p := M{"mode": "contest", "strategy_id": "1", "version_id": "2", "season_id": "1", "nickname": "n", "display_name": "d"}
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal(e)
	}
	p["digest"] = v["digest"]
	if _, e = s.Call(ctx, 7, "create", "1", p); e == nil {
		t.Fatal("no public consent")
	}
	p["public_consent"] = true
	p["account_id"] = "5"
	if _, e = s.Call(ctx, 7, "create", "2", p); e == nil {
		t.Fatal("imported private account")
	}
	delete(p, "account_id")
	s.Now = func() time.Time { return time.Date(2026, 12, 21, 9, 30, 0, 0, zone) }
	if _, e = s.Call(ctx, 7, "create", "3", p); !errors.Is(e, Conflict) {
		t.Fatal("late admission", e)
	}
	var n int
	if e = s.DB.QueryRow("select count(*) from forward_accounts").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}

func TestFillPrecision(t *testing.T) {
	s, p := fixture(t)
	create(t, s, p)
	market(s)
	s.Opening = func(_ context.Context, d time.Time, _ []string) (map[string]matching.BarSnapshot, string, error) {
		return map[string]matching.BarSnapshot{"B": {Open: 11.75, FillTime: d}}, "daily", nil
	}
	now := s.Now().Add(time.Minute)
	s.Now = func() time.Time { return now }
	if e := s.Step(ctx); e != nil {
		t.Fatal(e)
	}
	now = time.Date(2026, 12, 21, 21, 0, 0, 0, zone)
	if e := s.Step(ctx); e != nil {
		t.Fatal(e)
	}
	var ok bool
	if e := s.DB.QueryRow(`select (payload->>'price')::numeric=11.76175 and
 abs((checkpoint#>>'{Port,Cash}')::numeric+(payload->>'price')::numeric*(payload->>'qty')::int+(payload->>'fee')::numeric-capital)<0.00001 from forward_fills f join forward_accounts a on a.id=f.account_id`).Scan(&ok); e != nil || !ok {
		t.Fatal("displayed fill does not reconcile", e)
	}
}

func TestCalendarCorrectionBeforeProcessing(t *testing.T) {
	s, p := fixture(t)
	create(t, s, p)
	market(s)
	now := s.Now().Add(time.Minute)
	s.Now = func() time.Time { return now }
	s.PublishedDays = func(ctx context.Context, d time.Time) ([]time.Time, bool, error) {
		days, err := s.Days(ctx, d.AddDate(0, 0, 1))
		return days, true, err
	}
	if err := s.Step(ctx); err != nil {
		t.Fatal(err)
	}
	var rev, n int
	var due time.Time
	if err := s.DB.QueryRow("select revision,due,(select count(*) from forward_events) from forward_accounts").Scan(&rev, &due, &n); err != nil || rev != 0 || n != 0 || date(due) != "2026-12-21" {
		t.Fatal(err, rev, n, due)
	}
	s.PublishedDays = nil
	now = due
	if err := s.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("select count(*) from forward_events where day='2026-12-21'").Scan(&n); err != nil || n != 1 {
		t.Fatal("rescheduled day", err, n)
	}
}
