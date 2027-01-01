package svc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	fw "github.com/agoXQ/QuantLab/app/backtest/domain/forwardwindow"
)

func (f *windowFixture) inspect(ctx context.Context, n int, roles forward.Protected) (forward.WindowReport, int, error) {
	j := &job.BacktestJob{Execution: &job.ExecutionPlan{Version: 1}, Config: job.Config{LookbackBars: n}}
	calls := 0
	_, r, e := f.s.FiniteInputs(ctx, j, f.now, roles, func(b historyBars, _ executor.StrategyExecutor) error {
		calls++
		if len(b) != len(j.Universe) {
			return fmt.Errorf("inconsistent universe %v", j.Universe)
		}
		return nil
	})
	return r, calls, e
}
func TestFiniteIdentity(t *testing.T) {
	windowAccount(t, "C>10", func(f *windowFixture) {
		f.exec(ipoRows + ipoCatalog)
		for _, tc := range []struct {
			q     string
			valid bool
		}{
			{"", true},
			{"update market_ingest.daily_revision set visible_at='2027-01-01 00:00+08' where id=31513", false},
			{"insert into market_ingest.daily_revision values(31514,'daoshare','stock_basic','2026-12-31','2026-12-31 21:00+08',true,'full')", false},
			{"insert into market_ingest.daily_revision_row select * from market_ingest.daily_revision_row where object_code='301698.SZ'", false},
			{"update security set exchange='SSE' where stock_code='301698'", false},
			{"update security set listing_date='2026-12-30' where stock_code='301698'", false},
			{"insert into market_ingest.daily_revision_row values(31513,'301698.SH','{\"list_status\":\"L\",\"list_date\":\"2026-12-31\"}')", false},
		} {
			if tc.q != "" {
				f.exec(tc.q)
			}
			r, calls, err := f.inspect(t.Context(), 3, forward.Protected{})
			if tc.valid {
				if err != nil || calls != 1 || r.New != 2 || r.Catalog != 31513 {
					t.Fatal(r, calls, err)
				}
			} else if err == nil || calls != 0 {
				t.Fatal(tc.q, r, calls, err)
			}
			f.exec("delete from market_ingest.daily_revision where id>=31513;delete from market_ingest.daily_revision_row where revision_id>=31513;update security set exchange=null,listing_date=null where stock_code='301698';" + ipoCatalog)
		}
		r, calls, err := f.inspect(t.Context(), 1, forward.Protected{})
		if err != nil || calls != 1 || r.Eligible != 3 || r.New != 0 {
			t.Fatal(r, calls, err)
		}
	})
}

func TestFiniteSharedCache(t *testing.T) {
	windowAccount(t, "C>10", func(f *windowFixture) {
		f.exec(gapRows)
		ctx := t.Context()
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				roles := forward.Protected{}
				if i%2 == 1 {
					roles["600003"] = fw.PendingAtOpen
				}
				r, calls, e := f.inspect(ctx, 5, roles)
				if i%2 == 1 {
					if e == nil || calls != 0 || r.Blocked != 1 {
						t.Errorf("pending %+v %v", r, e)
					}
				} else if e != nil || calls != 1 || r.Gaps != 2 || len(r.Items) != 2 || !slices.Equal(r.Items[0].Dates, []string{"2026-12-29", "2026-12-30"}) || !slices.Equal(r.Items[1].Dates, []string{"2026-12-31"}) {
					t.Errorf("ordinary %+v %v", r, e)
				}
			}()
		}
		wg.Wait()
		if _, n, err := f.inspect(ctx, 5, nil); n != 0 || err == nil {
			t.Fatal("unknown positions")
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if r, n, err := f.inspect(canceled, 5, forward.Protected{}); n != 0 || err == nil || r.Result != "incomplete" {
			t.Fatal("canceled", r, n, err)
		}
	})
}

func TestFiniteRejectsInvalidInputs(t *testing.T) {
	for name, q := range map[string]string{
		"whole day":      "delete from market_ingest.daily_price where trade_date='2026-12-30'",
		"duplicate":      "insert into market_ingest.daily_price select * from market_ingest.daily_price where trade_date='2026-12-30'",
		"unusable":       "delete from market_ingest.daily_price where trade_date='2026-12-31';insert into market_ingest.stock_suspension values('daoshare','600001.SH','2026-12-31','S','全天')",
		"halt conflict":  "insert into market_ingest.stock_suspension values('daoshare','600001.SH','2026-12-31','S','全天')",
		"both calendars": "delete from market_ingest.session where trade_date='2026-12-30';delete from trading_calendar where trade_date='2026-12-30'",
		"calendar":       "delete from market_ingest.session where trade_date='2026-12-30'",
		"invalid":        "update market_ingest.daily_price set close=0 where trade_date='2026-12-30'",
		"batch":          "update market_ingest.batch set status='partial' where trade_date='2026-12-30' and dataset='daily'",
	} {
		t.Run(name, func(t *testing.T) {
			windowAccount(t, "MA(C,3)>0", func(f *windowFixture) {
				f.exec(q)
				if r, n, err := f.inspect(t.Context(), 3, forward.Protected{}); err == nil || n != 0 {
					t.Fatal("accepted unsafe window", r, n, err)
				}
			})
		})
	}
}

func TestFiniteDelisted(t *testing.T) {
	windowAccount(t, "C>10", func(f *windowFixture) {
		f.exec(`insert into security values('600005','SSE','STOCK','2026-12-30','2020-01-01');
 insert into market_ingest.daily_price select source,trade_date,dataset,'600005.SH',open,high,low,close,pre_close,vol,amount from market_ingest.daily_price where trade_date='2026-12-29'`)
		r, n, err := f.inspect(t.Context(), 3, forward.Protected{})
		if err != nil || n != 1 || r.Checked != 1 {
			t.Fatal("past listing in current universe", r, n, err)
		}
	})
}
func TestFiniteLongVersion(t *testing.T) {
	windowAccount(t, "C>MA(C,150)", func(f *windowFixture) {
		addTradingPeer(t, f.db)
		f.exec("update market_bar set data_version='other' where trade_date='2026-12-30' and stock_code='600999'")
		r, n, err := f.inspect(t.Context(), 150, forward.Protected{})
		if err == nil || n != 0 {
			t.Fatal("wrong version hidden by candidate exclusion", r, n)
		}
	})
}
func TestFiniteHaltEstimate(t *testing.T) {
	withExchange(t, "C>10", false, func(db *sql.DB, s *forward.Service) {
		addTradingPeer(t, db)
		f := windowFixture{db: db, t: t, s: s, now: time.Date(2026, 12, 22, 16, 0, 0, 0, time.UTC)}
		r, n, err := f.inspect(t.Context(), 1, forward.Protected{"600001": fw.HeldBefore})
		if err != nil || n != 1 || r.Halted != 1 || r.Eligible != 1 || r.Gaps != 0 {
			t.Fatal(r, n, err)
		}
	}, false)
}

// Simulate a signed daily-v1 checkpoint from before execution plans existed.
func TestFiniteLegacy(t *testing.T) {
	windowAccount(t, "MA(C,5)>1", func(f *windowFixture) {
		f.exec(ipoRows + ipoCatalog)
		var payload []byte
		if err := f.db.QueryRow("select convert_to((convert_from(payload,'UTF8')::jsonb-'Plan')::text,'UTF8') from forward_snapshots").Scan(&payload); err != nil {
			t.Fatal(err)
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(payload))
		f.exec("alter table forward_snapshots disable trigger forward_snapshot_immutable")
		if _, err := f.db.Exec("update forward_snapshots set payload=$1,digest=$2", payload, digest); err != nil {
			t.Fatal(err)
		}
		f.exec("alter table forward_snapshots enable trigger forward_snapshot_immutable")
		f.s.Resolver = nil
		f.settle()
		f.assert("select revision=1 and blocked is null from forward_accounts")
		f.assert("select digest='" + digest + "' from forward_snapshots")
	})
}

// Compare the real worker's plan and FILTER outputs to a market from
// which the missing candidates were removed before any ranking pass.
func TestFiniteRankControl(t *testing.T) {
	var control string
	for _, gap := range []bool{false, true} {
		windowAccount(t, "FILTER(MA(C,3)>1,2) AND RANK(C)=1", func(f *windowFixture) {
			const codes = "('600001','600064','600065','600130')"
			if gap {
				f.exec("delete from market_bar where stock_code in " + codes + " and trade_date='2026-12-30'")
			} else {
				f.exec("delete from security where stock_code in " + codes + "; delete from market_ingest.daily_price where split_part(ts_code,'.',1) in " + codes + ";delete from market_bar where stock_code in " + codes)
			}
			f.exec("update market_bar set close_price=12 where stock_code='600002' and trade_date='2026-12-31';update market_ingest.daily_price set close=12 where ts_code='600002.SH' and trade_date='2026-12-31'")
			f.settle()
			var state string
			if err := f.db.QueryRow(`select concat_ws('/',checkpoint->'Filters',checkpoint->'Pending',checkpoint->'Port',(select jsonb_agg(payload order by seq) from forward_orders)) from forward_accounts`).Scan(&state); err != nil {
				t.Fatal(err)
			}
			f.assert("select count(*)=1 and min(payload->>'code')='600002' from forward_orders")
			if !gap {
				control = state
				return
			}
			if state != control {
				t.Fatal("late gap changed surviving states or order")
			}
			f.assert("select not exists(select from forward_accounts a, jsonb_object_keys(checkpoint#>'{Filters,States}') k where split_part(k,':',1) in " + codes + ")")
			// Restore the missing sample, then publish the next close. Do not
			// replay the already booked date or synthesize old filter outputs.
			f.exec(`insert into market_bar select stock_code,'2026-12-30',period,data_version,open_price,high_price,low_price,amount,close_price,volume,adj_factor from market_bar where stock_code in ` + codes + ` and trade_date='2026-12-29';
 insert into trading_calendar values('2027-01-01',true);
 insert into market_ingest.batch select source,'2027-01-01',dataset,status,last_success_at+interval '1 day' from market_ingest.batch where trade_date='2026-12-31';
 insert into market_ingest.daily_price select source,'2027-01-01',dataset,ts_code,open,high,low,close,pre_close,vol,amount from market_ingest.daily_price where trade_date='2026-12-31';
 insert into market_bar select stock_code,'2027-01-01',period,data_version,open_price,high_price,low_price,amount,close_price,volume,adj_factor from market_bar where trade_date='2026-12-31';
 insert into market_ingest.stock_price_limit values('daoshare','2027-01-01','600002.SH',13,9)`)
			f.now = f.now.AddDate(0, 0, 1)
			f.settle()
			f.assert("select count(*)=4 and bool_and(v->>'Last'='2027-01-01' and jsonb_array_length(v->'Outputs')=1) from forward_accounts a,jsonb_each(a.checkpoint#>'{Filters,States}') x(k,v) where split_part(k,':',1) in " + codes)
			f.assert("select count(*)=2 from forward_daily")
		})
	}
}

// Run a second claimant or stop the account between computation and
// commit. The first worker must not leave behind any part of its result.
func TestFiniteLease(t *testing.T) {
	for _, mode := range []string{"stop", "takeover"} {
		t.Run(mode, func(t *testing.T) {
			windowAccount(t, "MA(C,5)>1", func(f *windowFixture) {
				f.exec(gapRows)
				read := f.s.FiniteInputs
				f.s.FiniteInputs = func(ctx context.Context, j *job.BacktestJob, at time.Time, p forward.Protected, consume forward.ConsumeClose) (string, forward.WindowReport, error) {
					e, r, err := read(ctx, j, at, p, consume)
					if err != nil || r.Gaps != 2 {
						t.Fatal("precondition", r, err)
					}
					f.s.FiniteInputs = read
					if mode == "stop" {
						if _, err := f.s.Call(ctx, 7, "stop", "stop-finite", f.id); err != nil {
							t.Fatal(err)
						}
					} else {
						f.exec("update forward_accounts set lease_until=clock_timestamp()-interval '1 second'")
						f.settle()
					}
					return e, r, nil
				}
				if err := f.s.Step(t.Context()); err == nil {
					t.Fatal("old worker committed")
				}
				if mode == "stop" {
					f.assert("select status='stopped' and due is null and not exists(select from forward_daily) and not exists(select from forward_orders) and not exists(select from forward_events) from forward_accounts")
				} else {
					f.assert("select generation=2 and revision=1 and blocked is null and lease_until is null and (select count(*) from forward_daily)=1 and (select count(*) from forward_events)=1 and (select count(*) from forward_orders)=1 from forward_accounts")
				}
			})
		})
	}
}

func TestFiniteBoundary(t *testing.T) {
	windowAccount(t, "C>MA(C,150)", func(f *windowFixture) {
		f.exec(`create view boundary_days as select trade_date,row_number() over(order by trade_date desc) n from trading_calendar where is_open;
 delete from market_bar where trade_date in(select trade_date from boundary_days where n in (150,151));
 insert into market_ingest.stock_suspension select 'daoshare','600001.SH',trade_date,'S','全天' from boundary_days where n in (150,151);
 insert into market_ingest.batch select 'daoshare',trade_date,'suspend_d','complete',trade_date+time '15:01' from boundary_days where n=150`)
		addTradingPeer(t, f.db)
		if r, n, err := f.inspect(t.Context(), 150, forward.Protected{}); err == nil || n != 0 {
			t.Fatal("unproven halt chain", r, n)
		}
		f.exec("insert into market_ingest.batch select 'daoshare',trade_date,'suspend_d','complete',trade_date+time '15:01' from boundary_days where n=151")
		if r, n, err := f.inspect(t.Context(), 150, forward.Protected{}); err != nil || n != 1 || r.Eligible != 2 {
			t.Fatal("missing boundary close", r, n, err)
		}
	})
}

func TestFiniteBlockDiagnostics(t *testing.T) {
	windowAccount(t, "C>10", func(f *windowFixture) {
		f.exec(gapRows)
		r, n, err := f.inspect(t.Context(), 5, forward.Protected{"600003": fw.HeldBefore})
		if err == nil || n != 0 || r.Blocked != 1 || r.Gaps != 1 || len(r.Items) != 2 || r.Items[1].Reason != "required_daily" || !slices.Equal(r.Items[1].Dates, []string{"2026-12-31"}) {
			t.Fatal("missing required and optional diagnostics", r, n, err)
		}
	})
}
func TestFinitePrefix(t *testing.T) {
	windowAccount(t, "C>10", func(f *windowFixture) {
		addTradingPeer(t, f.db)
		f.exec(ipoRows + ipoCatalog)
		f.exec(`insert into market_ingest.stock_suspension values('daoshare','600001.SH','2026-12-30','S','全天'),('daoshare','600001.SH','2026-12-28','S','全天');
 delete from market_ingest.daily_price where ts_code='600001.SH' and trade_date in ('2026-12-30','2026-12-28');
 delete from market_bar where stock_code='600001' and trade_date in ('2026-12-30','2026-12-28','2026-12-24')`)
		j := &job.BacktestJob{Execution: &job.ExecutionPlan{Version: 2}, Config: job.Config{LookbackBars: 4, FilterMode: "run_start_v1"}}
		_, r, err := f.s.FiniteInputs(t.Context(), j, f.now, forward.Protected{}, func(b historyBars, _ executor.StrategyExecutor) error {
			if j.Config.LookbackBars != 4 || len(b) != 1 || b["600999"] == nil {
				t.Fatal("excluded stock expanded other inputs")
			}
			return nil
		})
		if err != nil || r.New != 2 || r.Gaps != 1 || len(r.Items) != 1 || r.Items[0].First != "2026-12-24" || !slices.Equal(r.Items[0].Dates, []string{"2026-12-24"}) {
			t.Fatal(r, err)
		}
	})
}

func TestFiniteMatrix(t *testing.T) {
	windowAccount(t, "RANK(C)=1", func(f *windowFixture) {
		f.exec(`insert into market_ingest.session select 'daoshare',d::date,extract(isodow from d)<6 from generate_series(date '2025-12-01',date '2026-07-31',interval '1 day')d;
 insert into trading_calendar select trade_date,is_open from market_ingest.session where trade_date<'2026-08-01';
 insert into market_ingest.batch select source,trade_date,dataset,'complete',trade_date+time '15:02' from market_ingest.session cross join unnest(array['stk_limit','daily','suspend_d'])dataset where is_open and trade_date<'2026-08-01';
 update security set listing_date='2025-12-01';
 insert into market_bar select stock_code,trade_date,'day','fixture-daily',10,12,9,200,9,100,1 from trading_calendar cross join security where trade_date<'2026-08-01' and is_open;
 insert into market_ingest.daily_price select 'daoshare',trade_date,'daily',stock_code||'.SH',10,12,9,9,10,10,1 from market_bar where trade_date<'2026-08-01';
 update market_bar set volume=1000 where stock_code='600002' and trade_date='2026-12-22';
 delete from market_ingest.stock_suspension where ts_code='600002.SH';
 insert into market_ingest.daily_price values('daoshare','2026-12-22','daily','600002.SH',10,12,9,10.5,10,10,1);
 ` + ipoRows + ipoCatalog + `
 delete from market_bar where stock_code in ('600001','600064','600065','600130') and trade_date='2026-12-30';
 delete from market_ingest.daily_price where split_part(ts_code,'.',1) in ('600001','600064','600065','600130') and trade_date in ('2026-12-30','2026-12-31')`)
		for _, n := range []int{1, 60, 128, 129, 250} {
			r, calls, err := f.inspect(t.Context(), n, forward.Protected{})
			if err != nil || calls != 1 || r.Gaps != 4 || r.Eligible+r.New != 128 || n == 1 && r.New != 0 || n > 1 && r.New != 2 {
				t.Fatal(n, r, calls, err)
			}
			for _, it := range r.Items {
				want := []string{"2026-12-30", "2026-12-31"}
				if n == 1 {
					want = want[1:]
				}
				if !slices.Equal(it.Dates, want) {
					t.Fatal(n, it)
				}
			}
		}
	})
}
func TestFiniteExplicit(t *testing.T) {
	windowAccount(t, "MA(C,5)>SECURITY('600003.SH',CLOSE)", func(f *windowFixture) {
		f.exec(gapRows)
		read := f.s.FiniteInputs
		seen := false
		f.s.FiniteInputs = func(ctx context.Context, j *job.BacktestJob, at time.Time, p forward.Protected, consume forward.ConsumeClose) (string, forward.WindowReport, error) {
			seen = true
			if p["600003"] != fw.ExplicitEquity {
				t.Fatal("unprotected reference", p)
			}
			return read(ctx, j, at, p, func(historyBars, executor.StrategyExecutor) error { t.Fatal("evaluated without reference"); return nil })
		}
		if err := f.s.Step(t.Context()); err == nil || !seen {
			t.Fatal("missing guard", err)
		}
		f.assert("select revision=0 and blocked is not null and blocked not like '%600002%' and not exists(select from forward_orders) from forward_accounts")
	})
}

// A real gap followed by confirmed halts disqualifies a candidate before
// valuation. The halt itself is not another missing daily observation.
func TestFiniteGapBeforeHalt(t *testing.T) {
	windowAccount(t, "C>MA(C,150)", func(f *windowFixture) {
		addTradingPeer(t, f.db)
		f.exec(`delete from market_ingest.daily_price where ts_code='600999.SH' and trade_date in ('2026-12-25','2026-12-28','2026-12-29');
 delete from market_bar where stock_code='600999' and trade_date in ('2026-12-25','2026-12-28','2026-12-29');
 insert into market_ingest.stock_suspension values ('daoshare','600999.SH','2026-12-25','S','09:30-09:30'), ('daoshare','600999.SH','2026-12-28','S','全天'), ('daoshare','600999.SH','2026-12-29','S','全天');`)
		for _, width := range []int{5, 150} {
			for _, role := range []fw.Role{0, fw.HeldBefore, fw.PendingAtOpen, fw.HeldAfter, fw.ExplicitEquity} {
				p := forward.Protected{}
				if role != 0 {
					p["600999"] = role
				}
				r, calls, err := f.inspect(t.Context(), width, p)
				if role == 0 && (err != nil || calls != 1 || r.Gaps != 1 || r.Eligible != 1) || role != 0 && (err == nil || calls != 0 || r.Blocked != 1) || len(r.Items) != 1 || r.Items[0].Symbol != "600999.SH" || !slices.Equal(r.Items[0].Dates, []string{"2026-12-25"}) {
					t.Errorf("width=%d role=%d calls=%d result=%+v err=%v", width, role, calls, r, err)
				}
			}
		}
		// Starting in the broken chain gives no in-window gap to classify.
		if _, calls, err := f.inspect(t.Context(), 4, forward.Protected{}); err == nil || calls != 0 {
			t.Fatal("accepted unproven boundary close")
		}
	})
}
