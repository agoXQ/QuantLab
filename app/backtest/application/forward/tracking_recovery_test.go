package forward

import (
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTrackingRecovery(t *testing.T) {
	s, _ := fixture(t)
	setCalendar(t, s, nil)
	if e := s.Schedule(ctx); e != nil {
		t.Fatal(e)
	}
	// Revise only the next month. Already valid events must remain bookable.
	gap := "2027-01-04"
	setCalendar(t, s, &gap)
	if e := s.Schedule(ctx); e != nil {
		t.Fatal(e)
	}
	items := mustCall(t, s, "seasons", "", nil)["items"].([]any)
	if len(items) != 2 || items[0].(M)["can_register"] != false || items[1].(M)["can_register"] != true {
		t.Fatal("calendar gap advertised as bookable", items)
	}
	gap = ""
	if e := s.Schedule(ctx); e != nil {
		t.Fatal(e)
	}
	if !mustCall(t, s, "seasons", "", nil)["items"].([]any)[0].(M)["can_register"].(bool) {
		t.Fatal("not resumed")
	}
}
func TestTrackingUpgradeLoad(t *testing.T) {
	s, _ := fixture(t)
	// Exercise upgrade in a second, isolated pre-feature schema.
	s.DB.SetMaxOpenConns(1)
	var previous string
	if e := s.DB.QueryRow("select current_schema()").Scan(&previous); e != nil {
		t.Fatal(e)
	}
	old := previous + "_old"
	execSQL(t, s, "create schema "+old+"; set search_path to "+old)
	defer execSQL(t, s, "drop schema "+old+" cascade")
	base, _, ok := strings.Cut(migrations.Forward, "ALTER TABLE forward_accounts ADD COLUMN IF NOT EXISTS removed_at")
	if !ok {
		t.Fatal("expected incremental migration")
	}
	execSQL(t, s, base)
	seedAccounts(t, s, 11)
	execSQL(t, s, `insert into forward_accounts(owner_id,strategy_id,version_id,version_no,title,mode,status,capital,first_close)
 select 7,1,2,'v1','archived','private','stopped',100000,now() from generate_series(1,10000);
 insert into forward_daily select id,'2026-12-01'::date+i,100000,1,0,0 from forward_accounts cross join generate_series(0,2)i;`)
	execSQL(t, s, migrations.Schema())
	execSQL(t, s, migrations.Schema())
	execSQL(t, s, "update forward_accounts set removed_at=now() where id=10011;analyze forward_accounts;analyze forward_daily")
	v := mustCall(t, s, "list", "", M{"group": "stopped"})
	if v["counts"].(M)["tracking"] != 11 || v["counts"].(M)["stopped"] != 9999 || v["items"].([]any)[0].(M)["account_id"] != "10010" {
		t.Fatal("upgrade lost accounts")
	}
	var times []time.Duration
	for range 25 {
		start := time.Now()
		page := mustCall(t, s, "list", "", M{"group": "stopped"})
		times = append(times, time.Since(start))
		if len(page["items"].([]any)) != 20 || page["next_cursor"] != "9991" {
			t.Fatal("unbounded or unstable page")
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	t.Logf("10000 histories 30033 settlements page=20 p50=%s p95=%s", times[12], times[23])
}
func TestTrackingAdmissionRace(t *testing.T) {
	s, p := fixture(t)
	seedAccounts(t, s, 9)
	p["digest"] = mustCall(t, s, "preview", "", p)["digest"]
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			_, e := s.Call(ctx, 7, "create", fmt.Sprint(i), p)
			if e != nil && (ProblemFor(e) == nil || ProblemFor(e).Code != 46014) {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	if len(mustCall(t, s, "list", "", nil)["items"].([]any)) != 10 {
		t.Fatal("quota race")
	}
}
