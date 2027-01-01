package forward

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"reflect"
	"testing"
)

func execSQL(t *testing.T, s *Service, q string, args ...any) {
	t.Helper()
	if _, err := s.DB.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}
func mustCall(t *testing.T, s *Service, op, key string, p M) M {
	t.Helper()
	v, err := s.Call(ctx, 7, op, key, p)
	if err != nil {
		t.Fatal(op, err)
	}
	return v
}
func seedAccounts(t *testing.T, s *Service, n int) {
	execSQL(t, s, "insert into forward_accounts(owner_id,strategy_id,version_id,version_no,title,mode,status,capital,first_close) select 7,1,2,'v1','test','private','active',100000,now() from generate_series(1,$1)i", n)
}
func TestTrackingMigration(t *testing.T) {
	s, _ := fixture(t)
	seedAccounts(t, s, 11)
	execSQL(t, s, migrations.Forward)
	var ok bool
	if e := s.DB.QueryRow("select count(*)=11 and to_regclass('forward_owner_locks') is not null from forward_accounts").Scan(&ok); e != nil || !ok {
		t.Fatal("must retain 11 and install owner lock", e)
	}
	if _, e := s.DB.Exec("update forward_accounts set removed_at=now()"); e == nil {
		t.Fatal("hid live accounts")
	}
	execSQL(t, s, "update forward_accounts set status='stopped',removed_at=now() where id=1")
}
func TestTrackingSummary(t *testing.T) {
	s, p := fixture(t)
	a := create(t, s, p)
	create(t, s, p)
	create(t, s, p)
	execSQL(t, s, "update forward_accounts set blocked='missing' where id=1; update forward_accounts set status='stopped' where id=3; insert into forward_daily values (1,'2026-12-18',102000,1.02,2000,0),(1,'2026-12-21',101000,1.01,-1000,0.0098039216),(3,'2026-12-18',100000,1,0,0)")
	v := mustCall(t, s, "list", "", M{"group": "tracking", "limit": "1"})
	if v["next_cursor"] != "2" || !reflect.DeepEqual(v["counts"], M{"tracking": 2, "stopped": 1}) || v["items"].([]any)[0].(M)["settlement"] != nil {
		t.Fatal("wrong first page", v)
	}
	v = mustCall(t, s, "list", "", M{"group": "tracking", "cursor": "2"})
	row := v["items"].([]any)[0].(M)
	want := M{"date": "2026-12-21", "equity": "101000.00", "daily_pnl": "-1000.00", "return_rate": "0.0100000000", "max_drawdown": "0.0098039216"}
	if row["blocked_reason"] != "missing" || !reflect.DeepEqual(row["settlement"], want) || !reflect.DeepEqual(mustCall(t, s, "detail", "", a)["settlement"], want) {
		t.Fatal(row)
	}
	if mustCall(t, s, "list", "", M{"group": "stopped"})["items"].([]any)[0].(M)["settlement"].(M)["return_rate"] != "0.0000000000" {
		t.Fatal("zero")
	}
	for _, p := range []M{{"group": "invalid"}, {"group": "tracking", "limit": "101"}, {"group": "stopped", "cursor": "bad"}} {
		if _, e := s.Call(ctx, 7, "list", "", p); e == nil {
			t.Fatal("invalid page accepted")
		}
	}
}

type trackingSource struct{ source }

func (r trackingSource) Resolve(_ context.Context, id, v int64) (*strategysync.StrategySnapshot, error) {
	x := *r.v
	x.StrategyID = id
	x.VersionID = v
	return &x, nil
}
func TestTrackingLastSlot(t *testing.T) {
	s, p := fixture(t)
	seedAccounts(t, s, 9)
	execSQL(t, s, "update forward_accounts set blocked='missing' where id=1;insert into forward_seasons(title,starts,ends,capital) values('S','2026-12-21','2026-12-25',1000000)")
	s.Resolver = &trackingSource{*s.Resolver.(*source)}
	ps := []M{p, {"mode": "contest", "season_id": "1", "strategy_id": "3", "version_id": "4", "nickname": "n", "display_name": "d", "public_consent": true}}
	for _, x := range ps {
		x["digest"] = mustCall(t, s, "preview", "", x)["digest"]
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for i, x := range ps {
		go func() {
			<-start
			k := fmt.Sprint(i)
			v, e := s.Call(ctx, 7, "create", k, x)
			if e == nil {
				r, err := s.Call(ctx, 7, "create", k, x)
				if err != nil || r["account_id"] != v["account_id"] {
					e = fmt.Errorf("replay failed %v", err)
				}
			}
			results <- e
		}()
	}
	close(start)
	n := 0
	for range 2 {
		if e := <-results; e == nil {
			n++
		} else if p := ProblemFor(e); p == nil || p.Code != 46014 {
			t.Fatal(e)
		}
	}
	if n != 1 {
		t.Fatal("successful creates", n)
	}
	var ok bool
	if e := s.DB.QueryRow("select count(*)=10 and (select count(*) from forward_snapshots)=1 and (select count(*) from forward_entries)=count(*) filter(where mode='contest') from forward_accounts").Scan(&ok); e != nil || !ok {
		t.Fatal("partial admission", e)
	}
	seedAccounts(t, s, 1)
	for i := 1; i <= 2; i++ {
		if _, e := s.Call(ctx, 7, "create", "over", p); e == nil {
			t.Fatal("over quota")
		}
		mustCall(t, s, "stop", fmt.Sprint(i), M{"account_id": fmt.Sprint(i)})
	}
	mustCall(t, s, "create", "over", p)
}
func TestTrackingRemove(t *testing.T) {
	s, p := fixture(t)
	p["digest"] = mustCall(t, s, "preview", "", p)["digest"]
	a := mustCall(t, s, "create", "create", p)
	create(t, s, p)
	if _, err := s.Call(ctx, 7, "remove", "r", a); !errors.Is(err, Conflict) {
		t.Error("live account needs conflict", err)
	}
	mustCall(t, s, "stop", "s", a)
	if _, err := s.Call(ctx, 8, "remove", "r", a); !errors.Is(err, sql.ErrNoRows) {
		t.Error("foreign record", err)
	}
	for range 2 {
		if mustCall(t, s, "remove", "r", a)["removed"] != true {
			t.Fatal("missing confirmation")
		}
	}
	for _, op := range []string{"detail", "orders", "daily", "stop", "create"} {
		v, k := a, "s"
		if op == "create" {
			v, k = p, "create"
		}
		if _, err := s.Call(ctx, 7, op, k, v); !errors.Is(err, sql.ErrNoRows) {
			t.Error("private data after removal", op, err)
		}
	}
	if len(mustCall(t, s, "list", "", nil)["items"].([]any)) != 1 {
		t.Fatal("legacy list")
	}
}
func TestTrackingPublicProjection(t *testing.T) {
	s, _ := fixture(t)
	execSQL(t, s, "insert into forward_seasons(title,starts,ends,capital) values('S','2026-12-21','2026-12-25',1000000)")
	p := M{"mode": "contest", "season_id": "1", "strategy_id": "1", "version_id": "2", "nickname": "n", "display_name": "d", "public_consent": true}
	if mustCall(t, s, "preview", "", p)["season_title"] != "S" {
		t.Error("missing preview season")
	}
	a := create(t, s, p)
	execSQL(t, s, "insert into forward_daily values(1,'2026-12-21',1000000,1,0,0)")
	if e := s.publish(ctx); e != nil {
		t.Fatal(e)
	}
	mustCall(t, s, "stop", "exit", a)
	b := mustCall(t, s, "board", "", p)
	mustCall(t, s, "remove", "clear", a)
	if !reflect.DeepEqual(b, mustCall(t, s, "board", "", p)) {
		t.Fatal("public board changed")
	}
	if _, e := s.Call(ctx, 7, "create", "again", p); e == nil {
		t.Fatal("reentered")
	}
}
