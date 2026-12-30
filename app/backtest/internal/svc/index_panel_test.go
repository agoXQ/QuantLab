package svc

import (
	"context"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// Compare the real executor's scores in flight. No replacement signals.
// Independently count and identify eligible symbols from the input panel.
type indexAudit struct {
	executor.StrategyExecutor
	expected     map[string]float64
	days, values int
}

func (a *indexAudit) Execute(ctx context.Context, req executor.Request) (*executor.Result, error) {
	r, e := a.StrategyExecutor.Execute(ctx, req)
	if e != nil {
		return nil, e
	}
	d := req.AsOfDate.Format(time.DateOnly)
	want, ok := a.expected[d]
	if !ok || want <= 0 || r == nil {
		return nil, fmt.Errorf("missing reference %s", d)
	}
	seen := make(map[string]bool, len(r.Signals))
	var high float64
	var top string
	for _, s := range r.Signals {
		if seen[s.StockCode] {
			return nil, fmt.Errorf("duplicate %s", s.StockCode)
		}
		seen[s.StockCode] = true
		if s.Score > high {
			high = s.Score
			top = s.StockCode
		}
		for _, b := range req.Bars[s.StockCode] {
			if b.TradeDate.Equal(req.AsOfDate) && b.Volume > 0 {
				if math.IsNaN(s.Score) || math.Abs(s.Score-want) > 1e-8 {
					return nil, fmt.Errorf("score %s %s %g != %g", d, s.StockCode, s.Score, want)
				}
				a.values++
				break
			}
		}
	}
	if high > want {
		return nil, fmt.Errorf("out-of-session score leads: %s %s %g > %g", d, top, high, want)
	}
	a.days++
	return r, nil
}

// Isolated ex-post diagnosis. No changes to visible_at, archival revisions,
// research admissibility or production snapshots. Pair evidence is read only.
func TestRetrospectiveIndexPanel(t *testing.T) {
	if os.Getenv("QL_INDEX_EVIDENCE") != "1" || os.Getenv("QL_CASH_PANEL") != "1" {
		t.Skip("requires isolated public index copies")
	}
	db, p, codes, days, _ := chainInputs(t)
	// Both references are constant across securities. Use an independent SQL
	// ordering over actively traded raw observations to derive all leaders.
	rows, e := db.Query(`select distinct on(d) d,code,c from diagnostic_bars where v>0 order by d,code`)
	if e != nil {
		t.Fatal(e)
	}
	picks := map[time.Time]planBar{}
	for rows.Next() {
		var b planBar
		if e = rows.Scan(&b.TradeDate, &b.StockCode, &b.Close); e != nil {
			t.Fatal(e)
		}
		picks[b.TradeDate.UTC()] = b
	}
	if rows.Err() != nil || len(picks) != 1565 {
		t.Fatal(rows.Err(), len(picks))
	}
	rows.Close()
	for _, tc := range []struct{ expr, sym string }{{"INDEX_CLOSE('000300')", "000300.SH"}, {"MAINZSHQ(1,0)", "000001.SH"}} {
		t.Run(tc.expr, func(t *testing.T) {
			quotes := map[string]float64{}
			blocks := map[string]*domain.BlockDay{}
			want := map[string]float64{}
			// Check the independent feed where present. Earlier Shanghai Composite
			// dates have only the original Bao observation, so retain that count.
			rs, err := db.Query(`with feed as(select d,(j->>'close')::numeric as c from ix43 join history43 using(id) where j->>'ts_code'=$1 and not gone)
 select b.d::text,b.price,coalesce(f.c,p.bao,b.price),f.c is not null or p.bao is not null
 from cal join bao43 b using(d) left join feed f using(d) left join pair43 p on p.d=b.d and b.sym='000300.SH'
 where b.sym=$1 and b.price>0 and (p.d is null or (p.bao=b.price and abs(p.sina-b.price)<=0.001))
 order by b.d`, tc.sym)
			if err != nil {
				t.Fatal(err)
			}
			defer rs.Close()
			pairs := 0
			for rs.Next() {
				var d string
				var price, expected float64
				var paired bool
				if err = rs.Scan(&d, &price, &expected, &paired); err != nil {
					t.Fatal(err)
				}
				if paired {
					pairs++
				}
				if price != expected || quotes[d] != 0 {
					t.Fatal("conflict", d)
				}
				quotes[d] = price
				want[d] = expected
				blocks[d] = &domain.BlockDay{Quotes: map[string]map[string]float64{tc.sym: {"close": price}}}
			}
			if rs.Err() != nil || len(quotes) != 1565 || pairs != map[string]int{"000300.SH": 1565, "000001.SH": 1322}[tc.sym] {
				t.Fatal(rs.Err(), len(quotes), pairs)
			}
			snap := &replaydata.Snapshot{Version: "2026.06.18.135738", Adjustment: "none", References: map[string]map[string]float64{"index:" + tc.sym: quotes}, Extended: &replaydata.Extended{Blocks: blocks}}
			_, ev := buildFormulaStackWithDailyFields(true)
			audit := &indexAudit{StrategyExecutor: strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), expected: want}
			r := runPanelExecutor(t, p, codes, days, tc.expr, snap, vo.RebalanceDaily, audit)
			if r.Report == nil || len(r.Snapshots) != 1565 || audit.days != 1565 || audit.values != 7480824 || len(r.Trades) == 0 {
				t.Fatal("coverage", audit.days, audit.values, len(r.Snapshots))
			}
			verifyLedger(t, db, r, days)
			verifyPlans(t, r, picks)
			t.Log("verified", tc.expr, "orders", len(r.Orders), "trades", len(r.Trades), "days", audit.days, "scores", audit.values, "corroborated", pairs)
		})
	}
}
