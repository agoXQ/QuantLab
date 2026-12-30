package svc

import (
	"context"
	"database/sql"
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
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// The dedicated offline database has only market observations. It must never
// be pointed at the live service. No original quotes are logged.
func auditCopy(t *testing.T) (*sql.Tx, string) {
	t.Helper()
	dsn := os.Getenv("QL40_MARKET")
	if dsn == "" {
		t.Skip("isolated 2026-12-25 market copy required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	tx, e := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { tx.Rollback() })
	var id int64
	if e = tx.QueryRow("select max(id) from market_ingest.daily_revision").Scan(&id); e != nil {
		t.Fatal(e)
	}
	return tx, strconv.FormatInt(id, 10)
}

func TestPairedMarketQuotes(t *testing.T) {
	tx, sid := auditCopy(t)
	ctx := t.Context()
	for _, tc := range []struct{ expr, code string }{{"MAINZSHQ(0,0)", "300750"}, {"INDEXA()", "600519"}} {
		t.Run(tc.code, func(t *testing.T) {
			j := phaseJob(tc.expr, "tushare-daily-raw-v1", sid, "2026-12-25")
			j.Universe = []string{tc.code}
			_, reason, e := PrepareSnapshot(ctx, tx, j, "none")
			if e != nil {
				t.Fatal(e)
			}
			if reason == "" {
				t.Error("direct mode accepted a post-15:00 price")
			}
			j.Config.ResearchIndex = true
			_, reason, e = legacySnapshot(ctx, tx, j, "none")
			if e != nil || reason != "" || len(j.Config.ReplayData.IndexEvidence) == 0 {
				t.Fatalf("unproved reconstruction %s %v", reason, e)
			}
		})
	}
}

func auditScore(t *testing.T, ctx context.Context, a *strategy.FormulaExecutor, s *replaydata.Snapshot, code, expr, sid string, b marketdata.Bar, want float64) {
	t.Helper()
	out, err := a.Execute(replaydata.With(ctx, s), executor.Request{Archived: true, Formula: expr, Universe: []string{code}, FormulaProfile: "tdx_daily_v1", AsOfDate: b.TradeDate, DataVersion: s.Version, DailySnapshotID: sid, IndicatorRevision: "0", LookbackBars: 20, Bars: map[string][]marketdata.Bar{code: {b}}})
	if err != nil || len(out.Signals) != 1 || math.IsNaN(out.Signals[0].Score) || math.Abs(out.Signals[0].Score-want) > max(1e-8, math.Abs(want)*1e-12) {
		t.Fatalf("score mismatch %s %s %v", expr, b.TradeDate.Format(time.DateOnly), err)
	}
}

func TestProductionFields(t *testing.T) {
	tx, sid := auditCopy(t)
	auditProductionFields(t, tx, sid, false)
}

// TestVisibleFields needs only five public trading days, a projection of
// the latest visible revisions and the full daily quote population.
func TestVisibleFields(t *testing.T) {
	dsn := os.Getenv("QL_VISIBLE_FIELDS")
	if dsn == "" {
		t.Skip("requires isolated five-session export")
	}
	t.Setenv("QL40_MARKET", dsn)
	tx, sid := auditCopy(t)
	var complete bool
	if e := tx.QueryRow(`select count(*)=5 and bool_and(r.row_count=(select count(*) from market_ingest.daily_revision_row where revision_id=r.id) and r.revision_scope='full' and not r.withdrawn) from market_ingest.daily_revision r where dataset='daily'`).Scan(&complete); e != nil || !complete {
		t.Fatal("incomplete daily sample", e)
	}
	auditProductionFields(t, tx, sid, true)
}
func auditProductionFields(t *testing.T, tx *sql.Tx, sid string, fieldsOnly bool) {
	ctx := t.Context()
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	for _, tc := range []struct{ expr, source string }{
		{"TOTALHQINFO(6)", "sum((p->>'amount')::numeric)/100000 from obs where ds='daily' and (p->>'vol')::numeric>0 and (p->>'close')::numeric>0"},
		{"FINANCE(1)", "(p->>'total_share')::numeric*10000 from obs where ds='daily_basic'"},
		{"DIVFACTOR(2)", "p->>'adj_factor' from obs where ds='adj_factor'"},
		{"ADVANCE_RATIO()", "((p->>'pct_chg')::numeric>0)::int from obs where ds='daily'"},
		{"INDUSTRY_AVG(C)", "close_price from bars where stock_code='300750'"},
		{"INDUSTRY_RANK(C)", "1 from obs where ds='index_member_all'"},
		{"STRLEN(LEVEL1HYBLOCK())", "p->>'l1_name' from obs where ds='index_member_all'"},
		{"STRLEN(MOREHYBLOCK())", "p->>'l3_name' from obs where ds='index_member_all'"},
		{"LIMIT_UP_COUNT()", "((p->>'up_limit')::numeric<=(select close_price from bars where stock_code='300750' and trade_date=$1))::int from obs where ds='stk_limit'"},
		{"SECURITY('300750.SZ',CLOSE)", "close_price from bars where stock_code='300750'"},
		{"CALCSTOCKINDEX('300750.SZ','BOLL',1)", "avg(close_price) from (select close_price from bars where stock_code='300750' and trade_date<=$1 order by trade_date desc limit 20) b having count(*)=20"},
		{"INDEX_CLOSE('000300')", "bar->>3 from bao_history_v1.latest where symbol='sh.000300'"},
		{"MAINZSHQ(0,0)", "bar->>3 from bao_history_v1.latest where symbol='sz.399006'"},
		{"INDEXA()", "bar->>5 from bao_history_v1.latest where symbol='sh.000001'"},
	} {
		if fieldsOnly && (strings.Contains(tc.source, "bao_history") || strings.HasPrefix(tc.expr, "SECURITY(") || strings.HasPrefix(tc.expr, "CALCSTOCKINDEX(")) {
			continue
		}
		t.Run(tc.expr, func(t *testing.T) {
			code := "300750"
			if tc.expr == "INDEXA()" {
				code = "600519"
			}
			j := phaseJob(tc.expr, "tushare-daily-raw-v1", sid, "2026-12-25")
			j.Range.Start, _ = time.Parse(time.DateOnly, "2026-12-21")
			j.Universe = []string{code}
			prepare := PrepareSnapshot
			if strings.Contains(tc.source, "bao_history") {
				j.Config.ResearchIndex = true
				prepare = legacySnapshot
			}
			_, reason, e := prepare(ctx, tx, j, "none")
			if e != nil || reason != "" {
				t.Fatalf("prepare %s %v", reason, e)
			}
			var bars []marketdata.Bar
			first := -1
			for i := 0; i < 5; i++ {
				d := j.Range.Start.AddDate(0, 0, i)
				b := marketdata.Bar{StockCode: code, TradeDate: d}
				if e := tx.QueryRow("select open_price,high_price,low_price,close_price,volume,amount from bars where trade_date=$1 and stock_code=$2", d, code).Scan(&b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
					t.Fatal(e)
				}
				query := "select " + tc.source
				if tc.expr == "TOTALHQINFO(6)" {
					query += " and d=$1"
				} else if strings.Contains(query, "from obs") {
					query += " and symbol='300750.SZ' and d=$1"
				} else if !strings.Contains(query, "having") {
					query += " and trade_date=$1"
				}
				var want float64
				if strings.HasPrefix(tc.expr, "STRLEN") {
					var label string
					if e := tx.QueryRow(query, d).Scan(&label); e != nil {
						t.Fatal(e)
					}
					raw, err := simplifiedchinese.GBK.NewEncoder().String(label)
					if err != nil {
						t.Fatal(err)
					}
					want = float64(len(raw))
				} else if e := tx.QueryRow(query, d).Scan(&want); e != nil {
					t.Fatal(e)
				}
				auditScore(t, ctx, adapter, j.Config.ReplayData, code, tc.expr, sid, b, want)
				bars = append(bars, b)
				if first < 0 && want > 0 {
					first = i
				}
			}
			runDailyOrders(t, tc.expr, bars, adapter, j.Config.ReplayData, first, 5)
		})
	}
}

// Compare each session with the publicly quoted field. Never stitch fills
// across rejected sessions. Each accepted run gets a separate portfolio.
func TestProductionSeries(t *testing.T) {
	tx, sid := auditCopy(t)
	ctx := t.Context()
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	for _, tc := range []struct {
		expr, code, index string
		points            int
	}{
		{"MAINZSHQ(0,0)", "300750", "sz.399006", 367},
		{"INDEX_CLOSE('000300')", "300750", "sh.000300", 1770},
		{"INDEXA()", "600519", "sh.000001", 141},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			query := `select c.trade_date,b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,
 case when $2='sh.000001' then (h.bar->>5)::numeric else (h.bar->>3)::numeric end,
 (select i.id from idx i where i.trade_date=c.trade_date order by i.visible_at desc,i.id desc limit 1)::text=h.evidence#>>'{reference,revision_ids,index_daily}' and ($2<>'sh.000001' or (h.bar->>5)::numeric=(h.evidence#>>'{reference,index_daily,amount}')::numeric*1000)
 from cal c join bars b using(trade_date) join bao_history_v1.latest h using(trade_date)
 where b.stock_code=$1 and h.symbol=$2 and c.trade_date between '2025-06-23' and '2026-12-25' `
			sessions := 370
			if tc.index == "sh.000300" {
				// Keep 2019-09-02 as the prior session needed for the first decision.
				query += ` union all select c.trade_date,b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,h.bao,abs(h.sina-h.bao)<=0.001
 from cal c join bars b using(trade_date) join bao_history_v1.hs300_pair h using(trade_date)
 where b.stock_code=$1 and h.is_open and c.trade_date between '2019-09-03' and '2025-06-20'`
				sessions += 1403
			}
			rows, e := tx.Query(query+" order by 1", tc.code, tc.index)
			if e != nil {
				t.Fatal(e)
			}
			defer rows.Close()
			var bars []marketdata.Bar
			var want []float64
			var ok []bool
			for rows.Next() {
				b := marketdata.Bar{StockCode: tc.code}
				var v float64
				var match bool
				if e = rows.Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount, &v, &match); e != nil {
					t.Fatal(e)
				}
				bars = append(bars, b)
				want = append(want, v)
				ok = append(ok, match)
			}
			if len(bars) != sessions || rows.Err() != nil {
				t.Fatal(len(bars), rows.Err())
			}
			points, runs := 0, 0
			for start, end := 0, 0; start < len(bars); start = end {
				end = start + 1
				for ok[start] && end < len(bars) && ok[end] {
					end++
				}
				j := phaseJob(tc.expr, "tushare-daily-raw-v1", sid, bars[end-1].TradeDate.Format(time.DateOnly))
				j.Range.Start = bars[start].TradeDate
				j.Universe = []string{tc.code}
				j.Config.ResearchIndex = true
				_, reason, e := legacySnapshot(ctx, tx, j, "none")
				if e != nil {
					t.Fatal(e)
				}
				if !ok[start] {
					if reason == "" {
						t.Fatal("accepted stale or conflicting evidence")
					}
					continue
				}
				if reason != "" {
					t.Fatal(start, end, reason)
				}
				for i := start; i < end; i++ {
					auditScore(t, ctx, adapter, j.Config.ReplayData, tc.code, tc.expr, sid, bars[i], want[i])
					points++
				}
				runDailyOrders(t, tc.expr, bars[start:end], adapter, j.Config.ReplayData, 0, end-start)
				runs++
			}
			if points != tc.points {
				t.Fatal(points)
			}
			t.Log("observations", points, "runs", runs)
		})
	}
}
