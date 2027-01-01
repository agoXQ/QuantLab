package forward

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func setCalendar(t *testing.T, s *Service, gap *string) {
	t.Helper()
	s.CalendarRange = func(_ context.Context, start, end time.Time) (map[string]bool, error) {
		m := map[string]bool{}
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			if gap == nil || date(d) != *gap {
				m[date(d)] = d.Weekday() != 0 && d.Weekday() != 6
			}
		}
		return m, nil
	}
}
func TestMonthlyScheduling(t *testing.T) {
	for _, c := range []struct{ now, first string }{{"2026-12-21 09:30", "2026-12-23"}, {"2026-12-21 09:31", "2026-12-24"}, {"2026-12-29 09:30", "2027-01-01"}} {
		s, _ := fixture(t)
		at, _ := time.ParseInLocation("2006-01-02 15:04", c.now, zone)
		s.Now = func() time.Time { return at }
		runner := s
		gap := "2026-12-31"
		setCalendar(t, s, &gap)
		if runner.Schedule(ctx) == nil {
			t.Fatal("gap accepted")
		}
		if v := mustCall(t, s, "seasons", "", nil); v["schedule_state"] != "pending" || len(v["items"].([]any)) != 0 {
			t.Fatal(v)
		}
		gap = ""
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				if err := runner.Schedule(ctx); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		v := mustCall(t, s, "seasons", "", nil)
		items := v["items"].([]any)
		if len(items) != 2 || items[1].(M)["start_date"] != c.first || items[0].(M)["can_register"] != true || items[1].(M)["capital"] != "1000000.00" {
			t.Fatal(v)
		}
		at, _ = time.ParseInLocation(time.DateOnly, items[0].(M)["start_date"].(string), zone)
		at = at.Add(570 * time.Minute)
		if err := runner.Schedule(ctx); err != nil {
			t.Fatal(err)
		}
		if len(mustCall(t, s, "seasons", "", nil)["items"].([]any)) != 3 {
			t.Fatal("missing next season")
		}
	}
}
func TestSeasonClosure(t *testing.T) {
	s, _ := fixture(t)
	execSQL(t, s, "insert into forward_seasons(title,starts,ends,capital) select 'S','2026-12-21','2026-12-25',1000000 from generate_series(1,3)")
	for i := 1; i <= 2; i++ {
		p := M{"mode": "contest", "season_id": []string{"2", "3"}[i-1], "strategy_id": "1", "version_id": "2", "nickname": "n", "display_name": "d", "public_consent": true}
		a := create(t, s, p)
		if i == 1 {
			mustCall(t, s, "stop", "s", a)
		}
	}
	s.Now = func() time.Time { return time.Date(2026, 12, 25, 15, 0, 0, 0, zone) }
	if e := s.publish(ctx); e != nil {
		t.Fatal(e)
	}
	for id, reason := range map[string]string{"1": "empty", "2": "all_withdrawn"} {
		b := mustCall(t, s, "board", "", M{"season_id": id})
		if b["close_reason"] != reason || b["date"] != nil || b["waiting"] != false {
			t.Error(b)
		}
	}
	v := mustCall(t, s, "seasons", "", nil)
	for _, r := range v["items"].([]any) {
		if r.(M)["season_id"] == "3" && r.(M)["phase"] != "settling" {
			t.Error(r)
		}
	}
	execSQL(t, s, "insert into forward_daily values(2,'2026-12-25',1000000,1,0,0);update forward_accounts set status='finished' where id=2")
	if e := s.publish(ctx); e != nil {
		t.Fatal(e)
	}
	b := mustCall(t, s, "board", "", M{"season_id": "3"})
	if b["close_reason"] != "completed" {
		t.Fatal(b)
	}
	mustCall(t, s, "remove", "r", M{"account_id": "2"})
	if !reflect.DeepEqual(b, mustCall(t, s, "board", "", M{"season_id": "3"})) {
		t.Fatal("changed final board")
	}
}
func TestAdminSeason(t *testing.T) {
	s, _ := fixture(t)
	p := M{"title": " Challenge ", "start_date": "2026-12-21", "end_date": "2026-12-25"}
	if _, e := s.Call(ctx, 7, "admin_seasons", "", nil); e == nil || errors.Is(e, Invalid) {
		t.Error("missing explicit denial", e)
	}
	execSQL(t, s, "insert into forward_contest_admins values(7,true)")
	setCalendar(t, s, nil)
	for _, x := range []M{{"title": " "}, {"start_date": "2026-12-25"}, {"end_date": "2026-12-26"}, {"capital": "2"}, {"start_date": "2026-12-19"}} {
		q := M{}
		for k, v := range p {
			q[k] = v
		}
		for k, v := range x {
			q[k] = v
		}
		if _, e := s.Call(ctx, 7, "preview_season", "", q); e == nil {
			t.Fatal(q)
		}
	}
	p["digest"] = mustCall(t, s, "preview_season", "", p)["digest"]
	execSQL(t, s, "update forward_contest_admins set enabled=false")
	if _, e := s.Call(ctx, 7, "create_season", "k", p); e == nil {
		t.Fatal("revoked admin")
	}
	execSQL(t, s, "update forward_contest_admins set enabled=true")
	if len(mustCall(t, s, "admin_seasons", "", nil)["items"].([]any)) != 0 {
		t.Fatal("preview wrote")
	}
	a := mustCall(t, s, "create_season", "k", p)
	if a["kind"] != "manual" || a["capital"] != "1000000.00" || a["created_by"] != "7" {
		t.Fatal(a)
	}
	if _, e := s.Call(ctx, 7, "create_season", "other", p); !errors.Is(e, Conflict) {
		t.Fatal(e)
	}
	if e := s.Schedule(ctx); e != nil {
		t.Fatal(e)
	}
	if len(mustCall(t, s, "seasons", "", nil)["items"].([]any)) != 3 {
		t.Fatal("manual blocked monthly")
	}
	s.Now = func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, zone) }
	if mustCall(t, s, "create_season", "k", p)["season_id"] != a["season_id"] || mustCall(t, s, "season_request", "k", nil)["committed"] != true {
		t.Fatal("retry")
	}
}
