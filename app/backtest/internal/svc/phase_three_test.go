package svc

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

type grantPort struct {
	*dataport.InMemory
	tx *sql.Tx
}

func (p grantPort) LoadAccountData(ctx context.Context, owner int64, rev *int64, days []time.Time) ([]*accountdata.Data, int64, error) {
	return accountstore.ReadAt(ctx, p.tx, owner, rev, days)
}
func (p grantPort) FixedAccount(ctx context.Context, owner, revision int64, load bool) (*accountdata.Data, error) {
	return accountstore.Fixed(ctx, p.tx, owner, revision, false, load)
}
func TestPhaseThree(t *testing.T) {
	db := phaseDB(t)
	ctx := t.Context()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	sqlRun := func(q string) {
		t.Helper()
		if _, err := tx.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	phaseTables(sqlRun)
	sqlRun(`alter table market_ingest.daily_revision_row add column ordinal int default 1;
 create temp table market_account_formula_access(owner_id bigint,epoch bigint,enabled bool);
 create temp table market_account_formula_snapshot(revision bigint,owner_id bigint,epoch bigint,visible_at timestamptz,payload jsonb);
 insert into market_account_formula_access values (1,1,true),(2,1,true);
 insert into market_account_formula_snapshot values(1,1,1,'2025-01-01','{"portfolios":{"组合":["300750.SZ"]},"blocks":{"观察":["300750.SZ"]},"markers":{"300750.SZ":"跟踪"}}');
 insert into market_ingest.daily_revision(id,dataset,trade_date,visible_at) select (trade_date-date '2025-01-01')*10+v+1000,d,trade_date,trade_date+time '05:00' from trading_calendar cross join (values(1,'tdx_index'),(2,'tdx_member'),(3,'tdx_daily'),(4,'index_weight'),(5,'index_daily_major'),(6,'namechange'),(7,'dividend'))a(v,d);
 insert into market_ingest.daily_revision_row select id,'88000'||i||'.TDX',case dataset when 'tdx_index' then jsonb_build_object('name',n,'idx_type',k,'idx_count',1) when 'tdx_member' then '{"con_code":"300750.SZ"}'::jsonb else '{"pe":18,"pb":2,"up_num":60,"down_num":40}'::jsonb end from market_ingest.daily_revision cross join (values(1,'储能','概念板块'),(2,'龙头','风格板块'),(3,'福建','地区板块'),(4,'电池','行业板块'))a(i,n,k) where dataset in ('tdx_index','tdx_member','tdx_daily');
 insert into market_ingest.daily_revision_row select id,code,jsonb_build_object('con_code',case when i=1 and code='399006.SZ' then '300750.SZ' else (600000+i)::text||'.SH' end,'weight',100.0/n) from market_ingest.daily_revision cross join(values('000300.SH',300),('399001.SZ',500),('399006.SZ',100),('000688.SH',50),('899050.BJ',50),('000905.SH',500),('000852.SH',1000))a(code,n) cross join lateral generate_series(1,n)i where dataset='index_weight' and trade_date>='2025-02-08';
 insert into market_ingest.daily_revision_row select id,(600000+i)::text||'.SH',jsonb_build_object('pct_chg',case when i<=60 then 1 else -1 end,'vol',100,'close',40) from market_ingest.daily_revision cross join generate_series(2,100)i where dataset='daily' and trade_date>='2025-02-08';
 insert into market_ingest.daily_revision_row select id,'399102.SZ','{"amount":32}' from market_ingest.daily_revision where dataset='index_daily_major';
 insert into market_ingest.daily_revision_row select id,'399006.SZ','{"close":2200}' from market_ingest.daily_revision where dataset='index_daily';
 insert into market_ingest.daily_revision_row select id,'300750.SZ','{"name":"宁德时代","ann_date":"2025-01-01","start_date":"2025-01-01"}' from market_ingest.daily_revision where dataset='namechange' and trade_date='2025-01-01';
 insert into market_ingest.daily_revision_row select id,'300750.SZ','{"cash_per_share":0.8,"imp_ann_date":"2025-02-05"}' from market_ingest.daily_revision where dataset='dividend' and trade_date='2025-02-08';
 insert into market_ingest.daily_revision(id,dataset,trade_date,visible_at) values(2000,'fina_mainbz/300750.SZ','2024-12-31','2025-01-01');
 insert into market_ingest.daily_revision_row values(2000,'300750.SZ','{"actual_date":"2025-01-01","segments":[{"bz_item":"电池","segment_type":"I"}]}',1);`)
	t.Run("member_window", func(t *testing.T) {
		sqlRun("savepoint missing_members")
		defer sqlRun("rollback to missing_members")
		sqlRun("update market_ingest.daily_revision set visible_at='2025-02-11' where dataset='tdx_member' and trade_date='2025-02-08'")
		j := phaseJob("MA(GNBLOCKNUM(),2)", "prices", "2000", "2025-02-10")
		j.Range.Start = j.Range.End.AddDate(0, 0, -4)
		r, why, e := prepareV7Evidence(ctx, tx, j, "none")
		if e != nil || why == "" || len(r.Windows) != 3 || r.Windows[1].Start != "2025-02-08" || r.Windows[1].End != "2025-02-09" || r.Windows[2].Start != "2025-02-10" {
			t.Fatalf("member window %v %s %v %v", e, why, r.Windows, r.Issues)
		}
	})
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, grantPort{dataport.NewInMemory(), tx})
	raw, e := os.ReadFile("../../testdata/phase_three.txt")
	if e != nil {
		t.Fatal(e)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name, tail, _ := strings.Cut(line, " ")
		value, expr, _ := strings.Cut(tail, " ")
		want, e := strconv.ParseFloat(value, 64)
		if e != nil {
			t.Fatal(e)
		}
		t.Run(name, func(t *testing.T) {
			j := phaseJob(expr, "prices", "2000", "2025-02-09")
			j.UserID = 1
			j.AccountSnapshotID = "1"
			if name == "ADVANCE" || name == "DECLINE" {
				j.Universe = []string{"880001.TDX"}
			}
			_, why, e := prepareV7Evidence(ctx, tx, j, "none")
			if e != nil || why != "" {
				t.Fatalf("freeze %s %v", why, e)
			}
			b, e := json.Marshal(j.Config.ReplayData)
			if e != nil {
				t.Fatal(e)
			}
			if strings.Contains(string(b), "跟踪") {
				t.Fatal("private payload leaked")
			}
			var snap replaydata.Snapshot
			if e = json.Unmarshal(b, &snap); e != nil {
				t.Fatal(e)
			}
			var bars []marketdata.Bar
			for i := 0; i < 40; i++ {
				x := float64(i)
				bars = append(bars, marketdata.Bar{TradeDate: j.Range.End.AddDate(0, 0, i-39), Open: 9 + x, High: 11 + x, Low: 8 + x, Close: 10 + x, Amount: 1000 + x, Volume: 100})
			}
			req := executor.Request{OwnerID: 1, AccountSnapshotID: "1", Archived: true, Formula: expr, FormulaProfile: j.FormulaProfile, Universe: j.Universe, AsOfDate: j.Range.End, DataVersion: j.DataVersion, LookbackBars: j.Config.LookbackBars, DailySnapshotID: "2000", IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{j.Universe[0]: bars}}
			for k := 0; k < 2; k++ {
				out, e := adapter.Execute(replaydata.With(ctx, &snap), req)
				if e != nil || len(out.Signals) != 1 || math.IsNaN(out.Signals[0].Score) || math.Abs(out.Signals[0].Score-want) > 1e-8 {
					t.Fatalf("want %g got %+v %v", want, out, e)
				}
				t.Logf("value=%g", out.Signals[0].Score)
			}
			if j.Universe[0] == "300750" {
				checkPhaseJob(t, tx, j, bars, adapter, false)
			}
			if name == "TOKENWORD" {
				req.OwnerID = 2
				if _, e = adapter.Execute(replaydata.With(ctx, &snap), req); e == nil {
					t.Fatal("cross account")
				}
				req.OwnerID = 1
				sqlRun("update market_account_formula_access set enabled=false")
				if _, e = adapter.Execute(replaydata.With(ctx, &snap), req); e == nil {
					t.Fatal("revoked")
				}
				sqlRun("update market_account_formula_access set enabled=true")
			}
		})
	}

	check := func(expr, expected string) {
		t.Helper()
		j := phaseJob(expr, "prices", "2000", "2025-02-09")
		j.UserID = 1
		j.AccountSnapshotID = "1"
		_, why, err := prepareV7Evidence(ctx, tx, j, "none")
		if err != nil || why != expected {
			t.Errorf("%s got %q want %q err=%v", expr, why, expected, err)
		}
	}
	// Same account, different meanings: a current empty group list and
	// membership in a named group on the day of the historical quote.
	t.Run("mixed-fixed-and-historical", func(t *testing.T) {
		sqlRun("savepoint mixed")
		defer sqlRun("rollback to mixed")
		sqlRun(`insert into market_account_formula_snapshot values(2,1,1,'2025-02-10','{"blocks":{}}')`)
		j := phaseJob("ZDBLOCKNUM()=0 AND INBLOCK('MY.观察')", "prices", "2000", "2025-02-09")
		j.UserID = 1
		j.AccountSnapshotID = "2"
		if _, why, err := prepareV7Evidence(ctx, tx, j, "none"); err != nil || why != "" {
			t.Fatal(why, err)
		}
		req := executor.Request{OwnerID: 1, AccountSnapshotID: "2", Archived: true, Formula: j.Formula, FormulaProfile: j.FormulaProfile, Universe: j.Universe, AsOfDate: j.Range.End, DataVersion: j.DataVersion, LookbackBars: 1, DailySnapshotID: "2000", IndicatorRevision: "0", Bars: map[string][]marketdata.Bar{"300750": {{TradeDate: j.Range.End, Close: 49, Volume: 100}}}}
		for _, mode := range []string{replaydata.FixedAccountMode, ""} {
			j.Config.ReplayData.Extended.AccountMode = mode
			out, err := adapter.Execute(replaydata.With(ctx, j.Config.ReplayData), req)
			if err != nil {
				t.Fatal(err)
			}
			matched := len(out.Signals) == 1 && out.Signals[0].Score > 0
			if matched != (mode != "") {
				t.Fatalf("mixed account semantics lost in %q", mode)
			}
		}
	})
	check("INBLOCK('MY.观察')", "")
	check("ZHBLOCKNUM()>0 AND INBLOCK('MY.观察')", "")
	check("INBLOCK('MY.未知')", "ACCOUNT_UNAVAILABLE")
	check("HORCALC('GN.储能',103,2,0)", "")
	check("STRLEN(GNBKZSCODE(60))", "BLOCK_HISTORY_GAP")
	check("STRLEN(GNBLOCK())", "")
	sqlRun("update market_ingest.daily_revision_row set payload=payload||'{\"idx_count\":2}'::jsonb where revision_id=1391 and object_code='880001.TDX'")
	check("GNBLOCKNUM()", "BLOCK_HISTORY_GAP")
	check("INSUM('GN.储能','BOLL',1,0)", "BLOCK_MEMBERS_GAP")
	sqlRun("update market_ingest.daily_revision set withdrawn=true where id=1394")
	check("INDEXADV()", "BLOCK_HISTORY_GAP")
	check("ZSBLOCKNUM()", "INDEX_MEMBERS_GAP")
	sqlRun("update market_ingest.daily_revision_row set payload=payload-'amount' where revision_id=1395")
	check("INDEXA()", "BLOCK_HISTORY_GAP")
	sqlRun("update market_ingest.daily_revision_row set payload=payload-'actual_date' where revision_id=2000")
	check("STRLEN(MAINBUSINESS())", "DISCLOSURE_GAP")
	sqlRun("update market_account_formula_snapshot set visible_at='2025-02-10'")
	check("ZHBLOCKNUM()", "")
	check("INBLOCK('MY.观察')", "ACCOUNT_UNAVAILABLE")
	check("ZHBLOCKNUM()>0 AND INBLOCK('MY.观察')", "ACCOUNT_UNAVAILABLE")
	sqlRun("update market_account_formula_access set epoch=2")
	check("ZHBLOCKNUM()", "ACCOUNT_UNAVAILABLE")
	sqlRun("update market_ingest.daily_revision_row set payload=payload||'{\"imp_ann_date\":\"2025-02-11\"}'::jsonb where revision_id=1387")
	check("SPLIT(0,1)", "DIVIDEND_GAP")
}
