package forward

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
)

type source struct {
	v *strategysync.StrategySnapshot
}

func (r *source) Resolve(context.Context, int64, int64) (*strategysync.StrategySnapshot, error) {
	return r.v, nil
}

var ctx = context.Background()

func fixture(t *testing.T) (*Service, M) {
	d := os.Getenv("FORWARD_TEST_DSN")
	if d == "" {
		t.Skip("requires isolated FORWARD_TEST_DSN")
	}
	admin, err := sql.Open("postgres", d)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if _, err = admin.Exec("create schema " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec("drop schema " + schema + " cascade"); admin.Close() })
	sep := "?"
	if strings.Contains(d, "?") {
		sep = "&"
	}
	d += sep + "search_path=" + schema
	db, e := sql.Open("postgres", d)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	if e = db.Ping(); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(migrations.Forward); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 18, 14, 59, 0, 0, time.FixedZone("CN", 28800))
	s := &Service{DB: db, Resolver: &source{&strategysync.StrategySnapshot{StrategyID: 1, VersionID: 2, AuthorID: 7, VersionNo: "v1", FormulaText: "XG:C>10;"}}, Now: func() time.Time { return now }, Days: func(_ context.Context, d time.Time) ([]time.Time, error) {
		var days []time.Time
		for len(days) < 5 {
			if d.Weekday() != 0 && d.Weekday() != 6 {
				days = append(days, d)
			}
			d = d.AddDate(0, 0, 1)
		}
		return days, nil
	}}
	return s, M{"strategy_id": "1", "version_id": "2", "start_date": "2026-12-18", "capital": "100000"}
}

func TestLock(t *testing.T) {
	s, p := fixture(t)
	for _, d := range []string{"2026-12-17", "2026-12-18", "2026-12-19"} {
		p["start_date"] = d
		v, e := s.Call(ctx, 7, "preview", "", p)
		if d == "2026-12-17" {
			if e == nil {
				t.Fatal("past")
			}
			continue
		}
		if e != nil || v["first_close"] != map[string]string{"2026-12-18": "2026-12-18T15:00:00+08:00", "2026-12-19": "2026-12-21T15:00:00+08:00"}[d] {
			t.Fatalf("wrong close: %v %v", v, e)
		}
		p["digest"] = v["digest"]
	}
	if _, e := s.Call(ctx, 9, "create", "bad", p); e == nil {
		t.Fatal("other user")
	}
	key := time.Now().String()
	a, e := s.Call(ctx, 7, "create", key, p)
	if e != nil {
		t.Fatal(e)
	}
	s.Resolver.(*source).v = nil
	b, e := s.Call(ctx, 7, "create", key, p)
	if e != nil || b["account_id"] != a["account_id"] {
		t.Fatal("retry", b, e)
	}
	v, e := s.Call(ctx, 7, "detail", "", a)
	if e != nil || v["version_no"] != "v1" {
		t.Fatal(v, e)
	}
}

func create(t *testing.T, s *Service, p M) M {
	t.Helper()
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal(e)
	}
	p["digest"] = v["digest"]
	a, e := s.Call(ctx, 7, "create", time.Now().String(), p)
	if e != nil {
		t.Fatal(e)
	}
	return a
}

func TestClosingMark(t *testing.T) {
	p := portfolio.New(1, 90000)
	p.Positions["A"] = &portfolio.Position{StockCode: "A", Quantity: 1000, CostPrice: 10, MarketPrice: 11}
	v := mark(p, time.Now())
	if v["equity"] != "101000.00" || p.Positions["A"].MarketPrice != 11 {
		t.Fatal("closing mark", v)
	}
}

func TestStop(t *testing.T) {
	s, p := fixture(t)
	a := create(t, s, p)
	if _, e := s.Call(ctx, 8, "stop", "s", a); e == nil {
		t.Fatal("other user")
	}
	if _, e := s.Call(ctx, 7, "stop", "s", a); e != nil {
		t.Fatal("stop", e)
	}
	v, e := s.Call(ctx, 7, "detail", "", a)
	if e != nil || v["status"] != "stopped" {
		t.Fatal(v, e)
	}
}

func TestPublicAccess(t *testing.T) {
	s, p := fixture(t)
	a := create(t, s, p)
	if _, e := s.Call(ctx, 8, "detail", "", a); e == nil {
		t.Fatal("cross user")
	}
	if _, e := s.Call(ctx, 0, "seasons", "", nil); e != nil {
		t.Fatal("public seasons", e)
	}
}

func TestSeason(t *testing.T) {
	s, _ := fixture(t)
	p := M{"mode": "contest", "strategy_id": "1", "version_id": "2", "season_id": "1", "nickname": "a", "display_name": "b", "public_consent": true}
	if _, e := s.DB.Exec("insert into forward_seasons(id,title,starts,ends,capital) values(1,'S','2026-12-21','2026-12-25',100000)"); e != nil {
		t.Fatal(e)
	}
	a := create(t, s, p)
	if _, e := s.Call(ctx, 7, "create", "again", p); e == nil {
		t.Fatal("duplicate")
	}
	if _, e := s.Call(ctx, 7, "stop", "exit", a); e != nil {
		t.Fatal(e)
	}
}

func TestCommonDay(t *testing.T) {
	s, _ := fixture(t)
	if _, e := s.Call(ctx, 0, "board", "", M{"season_id": "4"}); e == Invalid {
		t.Fatal("board must accept guest")
	}
}

func (*source) ForwardAvailable(context.Context, int64) (bool, error) { return true, nil }

func TestFrozenFilterFormats(t *testing.T) {
	for _, v := range []string{"null", "[1]", "{\"Version\":1}", "{\"Version\":2}", "{\"Version\":3}"} {
		b := []byte(`{"Engine":"` + engine + `","Plan":` + v + "}")
		_, err := thaw(b, hash(b))
		if (err == nil) != (v == "null" || v == "{\"Version\":1}") {
			t.Errorf("invalid legacy handling %s", v)
		}
	}
	b := []byte(`{"Engine":"` + engine + `","First":"2026-12-18T15:00:00+08:00","Plan":{"Version":2},"Config":{"dependency_digest":"abc","filter_mode":"run_start_v1","filter_start":"2026-12-18"}}`)
	if _, err := thaw(b, hash(b)); err == nil {
		t.Error("v2 plan must never use the legacy worker's daily-v1 marker")
	}
	b = []byte(strings.Replace(string(b), engine, "daily-filter-v2", 1))
	if _, err := thaw(b, hash(b)); err != nil {
		t.Error("cannot recover frozen run", err)
	}
}
