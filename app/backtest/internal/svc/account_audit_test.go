package svc

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	user "github.com/agoXQ/QuantLab/app/user/application/user"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/password"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/repository/memory"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/google/uuid"
)

type countedGrant struct {
	grantPort
	reads atomic.Int64
}

func (p *countedGrant) FixedAccount(ctx context.Context, owner, rev int64, load bool) (*accountdata.Data, error) {
	if load {
		p.reads.Add(1)
	}
	return p.grantPort.FixedAccount(ctx, owner, rev, load)
}

// Register locally. All account revisions live in a disposable schema; the
// original visibility clock is used, including for the negative control.
func TestNewAccountReplay(t *testing.T) {
	dsn := os.Getenv("QL35_SAMPLE")
	if dsn == "" {
		t.Skip("isolated PostgreSQL copy required")
	}
	ctx := t.Context()
	admin, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close()
	schema := "account_" + uuid.NewString()[:8]
	if _, e = admin.Exec("create schema " + schema); e != nil {
		t.Fatal(e)
	}
	defer admin.Exec("drop schema " + schema + " cascade")
	db, e := sql.Open("postgres", dsn+"&search_path="+schema)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = accountstore.EnsureSchema(ctx, db); e != nil {
		t.Fatal(e)
	}
	issuer, e := token.NewJWTIssuer(token.Config{Secret: uuid.NewString()})
	if e != nil {
		t.Fatal(e)
	}
	users := user.NewService(user.Dependencies{Users: memory.NewUserRepository(), Follows: memory.NewFollowRepository(), Hasher: password.NewBcryptHasher(10), Tokens: issuer, RefreshVerifier: token.NewRefreshVerifier(issuer)})
	u, e := users.Register(ctx, user.RegisterRequest{Username: "audituser", Email: "audit@example.invalid", Password: uuid.NewString()})
	if e != nil {
		t.Fatal(e)
	}
	owner := u.User.ID
	store := accountstore.Store{DB: db}
	const code = "300750.SZ"
	data := accountdata.Data{Blocks: map[string][]string{"观察": {code}}, Portfolios: map[string][]string{"组合": {code}}, Markers: map[string]string{code: "跟踪"}}
	first, e := store.Replace(ctx, owner, data)
	if e != nil {
		t.Fatal(e)
	}
	var asOf time.Time
	if e = db.QueryRow("select visible_at from market_account_formula_snapshot where revision=$1", first).Scan(&asOf); e != nil {
		t.Fatal(e)
	}
	before, _, e := store.Read(ctx, owner, &first, []time.Time{asOf.Add(-time.Microsecond)})
	if e != nil || len(before) != 1 || before[0] != nil {
		t.Fatal("account leaked before creation", e)
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`create temp table security(stock_code text,exchange text,asset_type text);insert into security values('300750','SZSE','STOCK');create temp table trading_calendar(trade_date date,is_open boolean)`); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(`insert into trading_calendar values(($1::timestamptz at time zone 'Asia/Shanghai')::date,true)`, asOf); e != nil {
		t.Fatal(e)
	}
	_, ev := buildFormulaStackWithDailyFields(true)
	port := &countedGrant{grantPort: grantPort{dataport.NewInMemory(), tx}}
	adapter := strategy.NewFormulaExecutor(ev, port)
	day := asOf.In(time.FixedZone("Asia/Shanghai", 28800)).Format(time.DateOnly)
	chain := os.Getenv("QL_FIXED_CHAIN") == "1"
	if os.Getenv("QL_FIXED_PANEL") == "1" || chain {
		aliases := map[string]string{}
		rows, err := admin.Query(`SELECT code,exchange FROM public.sec`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var c, ex string
			if err := rows.Scan(&c, &ex); err != nil {
				t.Fatal(err)
			}
			suffix := map[string]string{"SZSE": ".SZ", "SSE": ".SH", "BSE": ".BJ"}[ex]
			if suffix == "" {
				t.Fatal("unresolved exchange", ex)
			}
			aliases[c] = c + suffix
		}
		rows.Close()
		if rows.Err() != nil || aliases["300750"] != code {
			t.Fatal("security lookup failed", rows.Err())
		}
		snapshot := &replaydata.Snapshot{Version: panelVersion(), Extended: &replaydata.Extended{AccountMode: replaydata.FixedAccountMode, Owner: owner, Grant: first, Aliases: aliases}}
		checks := map[string]func([]marketdata.Bar) float64{}
		for expr, want := range map[string]float64{"STRLEN(TOKENWORD())": 4, "STRLEN(ZDBLOCK())": 4, "ZDBLOCKNUM()": 1, "STRLEN(ZHBLOCK())": 4, "ZHBLOCKNUM()": 1} {
			checks[expr] = func(v []marketdata.Bar) float64 {
				if v[0].StockCode == "300750" {
					return want
				}
				return 0
			}
		}
		if chain {
			db, p, codes, days, _ := chainInputs(t)
			picks := map[time.Time]marketdata.Bar{}
			rows, e := db.Query("select d,c from bars where code='300750'")
			if e != nil {
				t.Fatal(e)
			}
			for rows.Next() {
				var b marketdata.Bar
				b.StockCode = "300750"
				if e = rows.Scan(&b.TradeDate, &b.Close); e != nil {
					t.Fatal(e)
				}
				picks[b.TradeDate.UTC()] = b
			}
			rows.Close()
			if rows.Err() != nil || len(picks) != len(days) {
				t.Fatal("target coverage", rows.Err())
			}
			for expr := range checks {
				t.Run("fixed-"+expr, func(t *testing.T) {
					before := port.reads.Load()
					r := runPanelExecutor(t, p, codes, days, expr, snapshot, vo.RebalanceDaily, adapter)
					if port.reads.Load() != before+1 || len(r.Snapshots) != len(days) || len(r.Trades) == 0 {
						t.Fatal("unexpected grant loads or incomplete result", port.reads.Load()-before)
					}
					verifyLedger(t, db, r, days)
					verifyPlans(t, r, picks)
					t.Log("orders", len(r.Orders), "trades", len(r.Trades), "snapshots", len(r.Snapshots))
				})
			}
		} else {
			before := port.reads.Load()
			runPanelWith(t, 1, checks, adapter, snapshot)
			if port.reads.Load() != before+1 {
				t.Fatal("private payload loaded more than once")
			}
		}
	}
	if os.Getenv("QL_FIXED_YEAR") != "" {
		if _, e = tx.Exec("insert into trading_calendar select d,true from public.fixed_bars"); e != nil {
			t.Fatal(e)
		}
		rows, e := tx.Query("select d,o,h,l,c,v,a from public.fixed_bars order by d")
		if e != nil {
			t.Fatal(e)
		}
		var bars []marketdata.Bar
		for rows.Next() {
			b := marketdata.Bar{StockCode: "300750"}
			if e = rows.Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
				t.Fatal(e)
			}
			bars = append(bars, b)
		}
		rows.Close()
		if rows.Err() != nil || len(bars) != 242 {
			t.Fatal(rows.Err(), len(bars))
		}
		for expr, want := range map[string]float64{"STRLEN(TOKENWORD())": 4, "STRLEN(ZDBLOCK())": 4, "ZDBLOCKNUM()": 1, "STRLEN(ZHBLOCK())": 4, "ZHBLOCKNUM()": 1} {
			t.Run("annual-"+expr, func(t *testing.T) {
				j := phaseJob(expr, "2026.06.18.135738", "", "2024-12-31")
				j.Range.Start = bars[0].TradeDate
				j.UserID = owner
				j.AccountSnapshotID = strconv.FormatInt(first, 10)
				_, why, err := PrepareSnapshot(ctx, tx, j, "none")
				if err != nil || why != "" {
					t.Fatal(why, err)
				}
				if err := VerifyAccount(ctx, tx, j, true); err != nil {
					t.Fatal(err)
				}
				before := port.reads.Load()
				replay := replaydata.With(ctx, j.Config.ReplayData)
				for _, b := range bars {
					out, err := adapter.Execute(replay, executor.Request{OwnerID: owner, AccountSnapshotID: j.AccountSnapshotID, Archived: true, Formula: expr, FormulaProfile: j.FormulaProfile, Universe: j.Universe, AsOfDate: b.TradeDate, DataVersion: j.DataVersion, LookbackBars: 1, IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{"300750": {b}}})
					if err != nil || len(out.Signals) != 1 || out.Signals[0].Score != want {
						t.Fatalf("fixed config mismatch %s %v", b.TradeDate, err)
					}
				}
				runDailyOrders(t, expr, bars, adapter, j.Config.ReplayData, 0, 242)
				if delta := port.reads.Load() - before; delta != 2 {
					t.Fatal("expected one private payload per attempt", delta)
				}
			})
		}
	}
	delete(data.Markers, code)
	next, e := store.Replace(ctx, owner, data)
	if e != nil || next <= first {
		t.Fatal(e)
	}
	for name, want := range map[string]float64{"TOKENWORD": 4, "ZDBLOCK": 4, "ZDBLOCKNUM": 1, "ZHBLOCK": 4, "ZHBLOCKNUM": 1} {
		t.Run(name, func(t *testing.T) {
			expr := name + "()"
			if want == 4 {
				expr = "STRLEN(" + expr + ")"
			}
			j := phaseJob(expr, "account-only", "", day)
			j.UserID = owner
			j.AccountSnapshotID = strconv.FormatInt(first, 10)
			_, why, e := PrepareSnapshot(ctx, tx, j, "none")
			if e != nil || why != "" {
				t.Fatal(why, e)
			}
			// Date anchor only. No price-dependent formula and no invented quotation.
			req := executor.Request{OwnerID: owner, AccountSnapshotID: j.AccountSnapshotID, Archived: true, Formula: expr, FormulaProfile: j.FormulaProfile, Universe: j.Universe, AsOfDate: j.Range.End, DataVersion: j.DataVersion, LookbackBars: 1, IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{"300750": {{TradeDate: j.Range.End}}}}
			runCtx := replaydata.With(ctx, j.Config.ReplayData)
			for range 2 {
				out, err := adapter.Execute(runCtx, req)
				if err != nil || len(out.Signals) != 1 || out.Signals[0].Score != want {
					t.Fatal(err, out)
				}
			}
			req.OwnerID++
			if _, err := adapter.Execute(runCtx, req); err == nil {
				t.Fatal("other owner accepted")
			}
			t.Logf("date=%s value=%g", day, want)
		})
	}
	// A pending preview must see edits. A pinned replay remains reproducible
	// until its authorization is revoked, including after warming the cache.
	j := phaseJob("STRLEN(TOKENWORD())", "account-only", "", day)
	j.UserID = owner
	j.AccountSnapshotID = strconv.FormatInt(first, 10)
	if _, why, err := PrepareSnapshot(ctx, tx, j, "none"); err != nil || why != "" {
		t.Fatal(why, err)
	}
	if VerifyAccount(ctx, tx, j, true) == nil || VerifyAccount(ctx, tx, j, false) != nil {
		t.Fatal("stale preview accepted or pinned retry denied")
	}
	j.AccountSnapshotID = strconv.FormatInt(next, 10)
	if _, why, err := PrepareSnapshot(ctx, tx, j, "none"); err != nil || why != "" || VerifyAccount(ctx, tx, j, true) != nil {
		t.Fatal("current version rejected", why, err)
	}
	req := executor.Request{OwnerID: owner, AccountSnapshotID: j.AccountSnapshotID, Archived: true, Formula: j.Formula, FormulaProfile: j.FormulaProfile, Universe: j.Universe, AsOfDate: j.Range.End, DataVersion: j.DataVersion, LookbackBars: 1, IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{"300750": {{TradeDate: j.Range.End}}}}
	runCtx := replaydata.With(ctx, j.Config.ReplayData)
	out, err := adapter.Execute(runCtx, req)
	if err != nil || len(out.Signals) != 1 || out.Signals[0].Score != 0 {
		t.Fatal("deleted marker carried forward", err)
	}
	if e := store.Revoke(ctx, owner); e != nil {
		t.Fatal(e)
	}
	if _, err := adapter.Execute(runCtx, req); err == nil || VerifyAccount(ctx, tx, j, false) == nil {
		t.Fatal("revoked cache or retry accepted")
	}
	if _, _, e := store.Read(ctx, owner, &first, []time.Time{asOf}); e == nil {
		t.Fatal("revoked snapshot accessible")
	}
}
