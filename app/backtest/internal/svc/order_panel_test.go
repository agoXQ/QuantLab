package svc

import (
	"math"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	provider "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

type planBar = marketdata.Bar
type planScore = func([]planBar) float64

// Only ordering and positivity matter for a single-slot portfolio. For equal
// positive cross-sectional values the first eligible symbol always wins.
func orderChecks() map[string]planScore {
	scores := map[string]planScore{}
	for _, group := range []map[string]planScore{checksPanelReplay(), checksRollingPanel(), checksMorePanel(), checksWindowExtremes(), checksPanelConditions(), checksPanelText(), checksPanelCalendar(), checksPanelOffsets(), checksPanelDeviation(), checksPanelEquality()} {
		for expr, score := range group {
			scores[expr] = score
		}
	}
	delete(scores, "AMO()")
	delete(scores, "TFILT(C,1200101,0,@day,0)")
	delete(scores, "REFDATE(C,@day)")
	// Normalize before converting to percent. At the rolling low, all
	// securities must score exactly 100 regardless of their price range.
	scores["WR(H,L,C,3)"] = func(v []planBar) float64 {
		high := max(v[0].High, v[1].High, v[2].High)
		low := min(v[0].Low, v[1].Low, v[2].Low)
		return (high - v[2].Close) / (high - low) * 100
	}
	scores["TR(H,L,C)"] = func(v []planBar) float64 { return max(v[1].High, v[0].Close) - min(v[1].Low, v[0].Close) }
	scores["UPDOWN(C)"] = func(v []planBar) float64 {
		if v[1].Close > v[0].Close {
			return 1
		}
		return 0
	}
	for _, name := range []string{"IFC(CROSS(C,O),1,0)", "IFC(CROSSDOWN(C,O),1,0)", "IFC(EXIST(C>O,2),1,0)", "IFC(NDAY(C,O,2),1,0)"} {
		test := scores[name]
		scores[name] = func(v []planBar) float64 {
			if v[0].Halted && name != "IFC(EXIST(C>O,2),1,0)" {
				return math.NaN()
			}
			return test([]planBar{{}, v[0], v[1]})
		}
	}
	// Keep the independently scaled integer CCI as the value oracle.
	// At a mathematical tie, binary64 deviations can differ across symbols.
	// Reconstruct the actual ordering precision from the three raw bars.
	exact := scores["CCI(H,L,C,3)"]
	scores["CCI(H,L,C,3)"] = func(v []planBar) float64 {
		base := exact(v)
		if math.IsNaN(base) {
			return base
		}
		typical := func(b planBar) float64 { return (b.High + b.Low + b.Close) / 3 }
		x, y, z := typical(v[0]), typical(v[1]), typical(v[2])
		avg := (x + y + z) / 3
		mad := (math.Abs(x-avg) + math.Abs(y-avg) + math.Abs(z-avg)) / 3
		return (z - avg) / (0.015 * mad)
	}
	scores["PERCENT_RANK(C)"] = func(v []planBar) float64 { return v[0].Close }
	scores["UNIVERSE_AVG(C)"] = func(v []planBar) float64 { return 1 }
	scores["SECURITY('300750.SZ',CLOSE)"] = func(v []planBar) float64 { return 1 }
	scores["CALCSTOCKINDEX('300750.SZ','BOLL',1)"] = func(v []planBar) float64 { return 1 }
	// The 94 branch sums turnover, not prices. A confirmed full-day
	// suspension has no trades and contributes zero. A missing session
	// is not evidence of a halt and must never be synthesized here.
	scores["DYNAINFO(94)"] = func(v []planBar) float64 {
		var total float64
		for _, bar := range v {
			if !bar.Halted {
				total += bar.Amount
			}
		}
		return total
	}
	scores["REFDATE(C,1240103)"] = func(v []planBar) float64 {
		for _, b := range v {
			if b.TradeDate.Year() == 2024 && b.TradeDate.YearDay() == 3 {
				return b.Close
			}
		}
		return math.NaN()
	}
	scores["TFILT(C,1200101,0,1240103,0)"] = func(v []planBar) float64 {
		if v[0].TradeDate.Year() == 2024 && v[0].TradeDate.YearDay() == 3 {
			return v[0].Close
		}
		return math.NaN()
	}
	return scores
}

func TestOrderOracleCoverage(t *testing.T) {
	scores := orderChecks()
	if len(scores) != 93 {
		t.Fatalf("independent expressions=%d, want 93", len(scores))
	}
	for _, tc := range chainCases {
		if scores[tc.expr] == nil {
			t.Error(tc.expr)
		}
	}
}
func planWidth(expr string) int {
	switch expr {
	case "TR(H,L,C)", "UPDOWN(C)", "IFC(CROSS(C,O),1,0)", "IFC(CROSSDOWN(C,O),1,0)", "IFC(EXIST(C>O,2),1,0)", "IFC(NDAY(C,O,2),1,0)":
		return 2
	}
	for _, tc := range chainCases {
		if tc.expr == expr {
			return tc.width
		}
	}
	switch expr {
	case "STD(C,3)", "BOLL_UP(C,3,2)", "BOLL_DOWN(C,3,2)", "DYNAINFO(94)":
		return 3
	}
	return 1
}

func TestOrderPanel(t *testing.T) {
	if os.Getenv("QL_CASH_PANEL") != "1" {
		t.Skip("requires cash settlement and isolated panel")
	}
	db, p, codes, days, _ := chainInputs(t)
	snapshot := &replaydata.Snapshot{Version: panelVersion(), Adjustment: "none"}
	refs, e := p.LoadBars(t.Context(), marketdata.BarsRequest{StockCodes: []string{"300750"}})
	if e != nil || len(refs["300750"]) != len(days) {
		t.Fatal("incomplete reference", e)
	}
	quotes := map[string]float64{}
	var cross []replaydata.CrossBar
	for i, b := range refs["300750"] {
		if b.Volume <= 0 || !b.TradeDate.Equal(days[i]) {
			t.Fatal("missing reference")
		}
		d := b.TradeDate.Format(time.DateOnly)
		quotes[d] = b.Close
		cross = append(cross, replaydata.CrossBar{Day: d, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: float64(b.Volume), Amount: b.Amount})
	}
	snapshot.Cross = map[string][]replaydata.CrossBar{"300750.SZ": cross}
	snapshot.References = map[string]map[string]float64{"equity:300750.SZ": quotes}
	snapshot.Indicators = map[string]string{"BOLL": "MID:BOLL_MID(C,20,2); UP:BOLL_UP(C,20,2); DOWN:BOLL_DOWN(C,20,2)"}
	scores := orderChecks()
	var names []string
	for expr := range scores {
		names = append(names, expr)
	}
	sort.Strings(names)
	for _, expr := range names {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			// Scan raw quotes in symbol order. No signals, rankings or target
			// quantities from the engine are inputs to this calculation.
			picks := map[time.Time]planBar{}
			best := map[time.Time]float64{}
			for _, d := range days {
				picks[d.UTC()] = planBar{}
			}
			w, score := planWidth(expr), scores[expr]
			for _, code := range codes {
				data, e := p.LoadBars(t.Context(), marketdata.BarsRequest{StockCodes: []string{code}})
				if e != nil {
					t.Fatal(e)
				}
				bs := data[code]
				for i, b := range bs {
					// EXISTR reads prior sessions only. A halted winner keeps
					// its place but has no current price for sizing a new order.
					if (b.Halted || b.Volume <= 0) && expr != "IFC(EXISTR(C>O,2,1),1,0)" {
						continue
					}
					// For an existential interval a known hit is sufficient even
					// when the older end of the requested interval precedes listing.
					if i+1 < w && expr == "IFC(EXISTR(C>O,2,1),1,0)" && i == 1 && bs[0].Close > bs[0].Open {
						d := b.TradeDate.UTC()
						if best[d] == 0 {
							picks[d] = b
							best[d] = 1
						}
					}
					if i+1 < w {
						continue
					}
					d := b.TradeDate.UTC()
					if expr == "CALCSTOCKINDEX('300750.SZ','BOLL',1)" && d.Before(days[19]) {
						continue
					}
					v := bs[i+1-w : i+1]
					if expr == "REFDATE(C,1240103)" && i > 0 {
						v = bs[i-1 : i+1]
					}
					if w == 3 && (v[0].Halted || v[1].Halted) && (expr == "FINDHIGHBARS(C,1,2,2)" || expr == "FINDLOWBARS(C,1,2,1)" || expr == "HOD(C,3)" || expr == "LOD(C,3)" || expr == "HHVBARS(C,3)" || expr == "LLVBARS(C,3)" || expr == "CCI(H,L,C,3)") {
						continue
					}
					a := score(v)
					if a > best[d] && !math.IsInf(a, 0) {
						best[d] = a
						picks[d] = b
					}
				}
			}
			input := &replaydata.Snapshot{Version: snapshot.Version}
			if expr == "CALCSTOCKINDEX('300750.SZ','BOLL',1)" || expr == "SECURITY('300750.SZ',CLOSE)" {
				copy := *snapshot
				input = &copy
			}
			r := runChainSnapshot(t, p, codes, days, expr, input, vo.RebalanceDaily)
			if len(r.Snapshots) != len(days) || r.Report == nil {
				t.Fatal("incomplete result")
			}
			verifyLedger(t, db, r, days)
			verifyPlans(t, r, picks)
			t.Log("verified", expr, "orders", len(r.Orders), "trades", len(r.Trades), "days", len(days))
		})
	}
}

func TestStaleSignal(t *testing.T) {
	first := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	next := first.AddDate(0, 0, 1)
	last := next.AddDate(0, 0, 1)
	days := []time.Time{first, next, last}
	p := provider.NewInMemory()
	quote := func(d time.Time, c float64) planBar {
		return planBar{TradeDate: d, Open: c, Close: c, High: c, Low: c, Volume: 10000}
	}
	p.SetBars("000001", []planBar{quote(first, 20), quote(last, 10)})
	p.SetBars("000002", []planBar{quote(first, 30), quote(next, 10), quote(last, 10)})
	for _, version := range []string{"0", "1"} {
		t.Setenv("QL_CASH_PANEL", version)
		r := runPanelChain(t, p, []string{"000001", "000002"}, days, "ABS(C)")
		bought := false
		for _, o := range r.Orders {
			if o.SubmittedAt.Format(time.DateOnly) == next.Format(time.DateOnly) && o.StockCode == "000002" && o.Side == vo.OrderSideBuy {
				bought = true
			}
		}
		if bought != (version == "1") {
			t.Errorf("cash=%s fresh signal selected=%v", version, bought)
		}
	}
}

func TestTurnoverPlanAfterSuspension(t *testing.T) {
	score := orderChecks()["DYNAINFO(94)"]
	bars := []planBar{{Halted: true, Close: math.NaN(), Amount: math.NaN()}, {Amount: 10}, {Amount: 20}}
	if got := score(bars); got != 30 {
		t.Fatalf("suspended session: %v", got)
	}
	bars[0].Halted = false
	if got := score(bars); !math.IsNaN(got) {
		t.Fatalf("unknown turnover counted as known: %v", got)
	}
}
