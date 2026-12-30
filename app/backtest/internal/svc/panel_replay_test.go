package svc

import (
	"database/sql"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// TestPanelReplay reads only the frozen raw panel. Never treat retrospective
// gap evidence as an executable quote. Compare the complete score vector.
func TestPanelReplay(t *testing.T) { runPanel(t, 1, checksPanelReplay()) }
func checksPanelReplay() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	checks := map[string]func(bar) float64{
		"ABS(-C)":      func(b bar) float64 { return b.Close },
		"MAX(C,O)":     func(b bar) float64 { return max(b.Close, b.Open) },
		"MIN(C,O)":     func(b bar) float64 { return min(b.Close, b.Open) },
		"REVERSE(C)":   func(b bar) float64 { return -b.Close },
		"POW(C,2)":     func(b bar) float64 { return b.Close * b.Close },
		"SQRT(C*C)":    func(b bar) float64 { return b.Close },
		"LN(C)":        func(b bar) float64 { return math.Log2(b.Close) * math.Ln2 },
		"LOG(C)":       func(b bar) float64 { return math.Log(b.Close) / math.Ln10 },
		"CEILING(C)":   func(b bar) float64 { return -math.Floor(-b.Close) },
		"FLOOR(C)":     func(b bar) float64 { return math.Trunc(b.Close) },
		"INTPART(C)":   func(b bar) float64 { return math.Floor(b.Close) },
		"FRACPART(C)":  func(b bar) float64 { return math.Mod(b.Close, 1) },
		"IFC(C>O,C,O)": func(b bar) float64 { return max(b.Close, b.Open) },
		"IFN(C>O,O,C)": func(b bar) float64 { return max(b.Close, b.Open) },
		"ATAN(C)":      func(b bar) float64 { return math.Pi/2 - math.Atan(1/b.Close) },
		"ACOS(C/H)":    func(b bar) float64 { return math.Pi/2 - math.Asin(b.Close/b.High) },
		"ASIN(C/H)":    func(b bar) float64 { return math.Pi/2 - math.Acos(b.Close/b.High) },
		"DATE()": func(b bar) float64 {
			d := b.TradeDate
			return float64((d.Year()-1900)*10000 + int(d.Month())*100 + d.Day())
		},
	}
	wrapped := map[string]func([]bar) float64{}
	for expr, fn := range checks {
		wrapped[expr] = func(v []bar) float64 { return fn(v[0]) }
	}
	return wrapped
}

func TestRollingPanel(t *testing.T) { runPanel(t, 3, checksRollingPanel()) }
func checksRollingPanel() map[string]func([]marketdata.Bar) float64 {
	return map[string]func([]marketdata.Bar) float64{
		"MA(C,3)":    func(v []marketdata.Bar) float64 { return (v[2].Close + v[1].Close + v[0].Close) / 3 },
		"AVG(C,3)":   func(v []marketdata.Bar) float64 { return (v[2].Close + v[1].Close + v[0].Close) / 3 },
		"SUM(C,3)":   func(v []marketdata.Bar) float64 { return v[2].Close + v[1].Close + v[0].Close },
		"HHV(C,3)":   func(v []marketdata.Bar) float64 { return max(v[2].Close, v[1].Close, v[0].Close) },
		"LLV(C,3)":   func(v []marketdata.Bar) float64 { return min(v[2].Close, v[1].Close, v[0].Close) },
		"REF(C,2)":   func(v []marketdata.Bar) float64 { return v[0].Close },
		"REFV(C,2)":  func(v []marketdata.Bar) float64 { return v[0].Close },
		"MULAR(C,3)": func(v []marketdata.Bar) float64 { return v[2].Close * v[1].Close * v[0].Close },
		"WMA(C,3)":   func(v []marketdata.Bar) float64 { return (v[2].Close*3 + v[1].Close*2 + v[0].Close) / 6 },
		"COUNT(C>O,3)": func(v []marketdata.Bar) float64 {
			var n float64
			for _, b := range v {
				if b.Close > b.Open {
					n++
				}
			}
			return n
		},
		"ROC(C,2)":  func(v []marketdata.Bar) float64 { return (v[2].Close/v[0].Close - 1) * 100 },
		"TR(H,L,C)": func(v []marketdata.Bar) float64 { return max(v[2].High, v[1].Close) - min(v[2].Low, v[1].Close) },
	}
}

// Independent ascending order statistics retain ties and use the entire
// actively traded universe for the current day.
func sectionChecks(panel map[string][]marketdata.Bar) map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	prices := make([]float64, 0, len(panel))
	for _, bs := range panel {
		if bs[0].Volume <= 0 {
			continue
		}
		prices = append(prices, bs[0].Close)
	}
	sort.Float64s(prices)
	sum := 0.0
	for _, x := range prices {
		sum += x
	}
	upper := func(v []bar) int { return sort.Search(len(prices), func(i int) bool { return prices[i] > v[0].Close }) }
	return map[string]func([]bar) float64{
		"RANK(C)":         func(v []bar) float64 { return float64(len(prices) - upper(v) + 1) },
		"PERCENT_RANK(C)": func(v []bar) float64 { return float64(upper(v)-1) / float64(len(prices)-1) },
		"UNIVERSE_AVG(C)": func(v []bar) float64 { return sum / float64(len(prices)) },
	}
}

func TestSectionPanel(t *testing.T) { runPanel(t, 1, nil) }

func runPanel(t *testing.T, width int, checks map[string]func([]marketdata.Bar) float64) {
	_, ev := buildFormulaStackWithDailyFields(true)
	runPanelWith(t, width, checks, strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), &replaydata.Snapshot{Version: panelVersion()})
}

func runPanelWith(t *testing.T, width int, checks map[string]func([]marketdata.Bar) float64, adapter *strategy.FormulaExecutor, snap *replaydata.Snapshot) {
	type bar = marketdata.Bar
	dsn := os.Getenv("QL38_PANEL")
	if dsn == "" {
		t.Skip("isolated 2026.06.18.135738 bars required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	rows, e := db.Query("select code,d,o,h,l,c,v,a from bars order by d,code")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	version := panelVersion()
	var owner int64
	var grant string
	if x := snap.Extended; x != nil && x.AccountMode == replaydata.FixedAccountMode {
		owner = x.Owner
		grant = strconv.FormatInt(x.Grant, 10)
	}
	ctx := replaydata.With(t.Context(), snap)
	prev := map[string][]bar{}
	cur := map[string][]bar{}
	inputs, inactive := 0, 0
	section := checks == nil
	eligible := map[string]bool{}
	var day time.Time
	var codes []string
	panel := map[string][]bar{}
	all := map[string]bool{}
	days, n := 0, 0
	flush := func() {
		if day.IsZero() {
			return
		}
		prev = cur
		cur = map[string][]bar{}
		if len(codes) == 0 {
			return
		}
		if section {
			checks = sectionChecks(panel)
		}
		for expr, oracle := range checks {
			// Build a fresh historical query for each decision, using no future date.
			formula := expr
			lookback := width
			if strings.HasPrefix(expr, "CALCSTOCKINDEX(") {
				lookback = 20
			}
			if strings.Contains(expr, "@day") {
				y, m, d := day.Date()
				formula = strings.ReplaceAll(expr, "@day", strconv.Itoa((y-1900)*10000+int(m)*100+d))
			}
			out, err := adapter.Execute(ctx, executor.Request{OwnerID: owner, AccountSnapshotID: grant, Archived: true, Formula: formula, FormulaProfile: "tdx_daily_v1", Universe: codes, AsOfDate: day, DataVersion: version, LookbackBars: lookback, IndicatorRevision: "0", Bars: panel})
			if err != nil || len(out.Signals) != len(codes) {
				t.Fatalf("%s %v outputs=%d expected=%d err=%v", expr, day, len(out.Signals), len(codes), err)
			}
			seen := make(map[string]bool, len(codes))
			for _, s := range out.Signals {
				bs := panel[s.StockCode]
				if len(bs) != width || seen[s.StockCode] {
					t.Fatal("unknown or duplicate signal")
				}
				seen[s.StockCode] = true
				if section && bs[0].Volume <= 0 {
					if !math.IsNaN(s.Score) {
						t.Fatal("inactive instrument received a section value")
					}
					continue
				}
				want := oracle(bs)
				if math.IsNaN(want) && math.IsNaN(s.Score) {
					continue
				}
				if math.IsNaN(s.Score) || math.IsInf(s.Score, 0) || math.IsNaN(want) || math.Abs(s.Score-want) > 1e-9*max(1, math.Abs(want)) {
					t.Fatalf("%s %v %s got %g want %g", expr, day, s.StockCode, s.Score, want)
				}
			}
		}
		days++
		n += len(codes)
		if days%100 == 0 || days == 1 {
			t.Log(days, n, len(checks))
		}
		panel = map[string][]bar{}
		codes = nil
	}
	for rows.Next() {
		var b bar
		if e := rows.Scan(&b.StockCode, &b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
			t.Fatal(e)
		}
		if !day.Equal(b.TradeDate) {
			flush()
			day = b.TradeDate
		}
		if b.Close <= 0 || b.High < b.Close || cur[b.StockCode] != nil {
			t.Fatal("invalid raw panel")
		}
		inputs++
		all[b.StockCode] = true
		bs := append(prev[b.StockCode], b)
		if len(bs) > width {
			bs = bs[1:]
		}
		cur[b.StockCode] = bs
		if len(bs) < width {
			continue
		}
		// Cross-security evaluation targets only active securities.
		if len(snap.Cross) > 0 && b.Volume == 0 {
			inactive++
			continue
		}
		eligible[b.StockCode] = true
		codes = append(codes, b.StockCode)
		panel[b.StockCode] = bs
	}
	if e := rows.Err(); e != nil {
		t.Fatal(e)
	}
	flush()
	stocks, rowsExpected, triples, zeroVolume := 5520, 7480818, 7464760, 2
	if os.Getenv("QL45_RAW") == "1" && (os.Getenv("QL45_LISTED") == "5" || os.Getenv("QL45_LISTED") == "6") {
		// Independent calendar ordinal minus lag(ordinal, 2) equals two.
		stocks, rowsExpected, triples, zeroVolume = 5745, 7663017, 7645487, 0
	}
	if len(snap.Cross) > 0 && inactive != zeroVolume {
		t.Fatal("unexpected inactive target count", inactive)
	}
	if days != 1566-width || len(all) != stocks || inputs != rowsExpected || len(eligible) != stocks || width == 1 && n+inactive != rowsExpected || width == 3 && n != triples {
		t.Fatal(days, len(eligible), n)
	}
	for expr := range checks {
		t.Log(expr, days, len(all), n, "inactive", inactive)
	}
}

func TestMorePanel(t *testing.T) { runPanel(t, 1, checksMorePanel()) }
func checksMorePanel() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	return map[string]func([]bar) float64{
		"AMO()":             func(v []bar) float64 { return v[0].Amount },
		"MAX6(C,O,H,L,0,0)": func(v []bar) float64 { return v[0].High },
		"MIN6(C,O,H,L,H,H)": func(v []bar) float64 { return v[0].Low },
		"SIN(C/H)":          func(v []bar) float64 { return math.Cos(math.Pi/2 - v[0].Close/v[0].High) },
		"COS(C/H)":          func(v []bar) float64 { return math.Sin(math.Pi/2 - v[0].Close/v[0].High) },
		"TAN(C/H)":          func(v []bar) float64 { x := v[0].Close / v[0].High; return math.Sin(x) / math.Cos(x) },
		"EXP(C/H)":          func(v []bar) float64 { return math.Pow(math.E, v[0].Close/v[0].High) },
		"ROUND(C)":          func(v []bar) float64 { return math.Floor(v[0].Close + 0.5) },
		"ROUND2(C,2)":       func(v []bar) float64 { return v[0].Close },
	}
}

// Direct comparisons against the three observed closes. Ties in extreme
// offsets resolve to the latest occurrence.
func TestWindowExtremes(t *testing.T) { runPanel(t, 3, checksWindowExtremes()) }
func checksWindowExtremes() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	flag := func(x bool) float64 {
		if x {
			return 1
		}
		return 0
	}
	age := func(v []bar, x float64) float64 {
		for i := 2; i >= 0; i-- {
			if v[i].Close == x {
				return float64(2 - i)
			}
		}
		panic("absent extreme")
	}
	mid := func(v []bar) float64 { return (v[0].Close + v[1].Close + v[2].Close) / 3 }
	deviation := func(v []bar) float64 {
		a, b, c := v[0].Close-v[1].Close, v[0].Close-v[2].Close, v[1].Close-v[2].Close
		return math.Sqrt((a*a + b*b + c*c) / 6)
	}
	return map[string]func([]bar) float64{
		"HOD(C,3)":          func(v []bar) float64 { return 1 + flag(v[0].Close > v[2].Close) + flag(v[1].Close > v[2].Close) },
		"LOD(C,3)":          func(v []bar) float64 { return 1 + flag(v[0].Close < v[2].Close) + flag(v[1].Close < v[2].Close) },
		"HHVBARS(C,3)":      func(v []bar) float64 { return age(v, max(v[0].Close, v[1].Close, v[2].Close)) },
		"LLVBARS(C,3)":      func(v []bar) float64 { return age(v, min(v[0].Close, v[1].Close, v[2].Close)) },
		"UPDOWN(C)":         func(v []bar) float64 { return flag(v[2].Close > v[1].Close) - flag(v[2].Close < v[1].Close) },
		"HHVLLV(C,0,2,1)":   func(v []bar) float64 { return max(v[0].Close, v[1].Close) },
		"BOLL(C,3,2)":       mid,
		"BOLL_MID(C,3,2)":   mid,
		"STD(C,3)":          deviation,
		"BOLL_UP(C,3,2)":    func(v []bar) float64 { return mid(v) + 2*deviation(v) },
		"BOLL_DOWN(C,3,2)":  func(v []bar) float64 { return mid(v) - 2*deviation(v) },
		"FINDLOW(C,1,2,1)":  func(v []bar) float64 { return min(v[0].Close, v[1].Close) },
		"FINDHIGH(C,1,2,1)": func(v []bar) float64 { return max(v[0].Close, v[1].Close) },
	}
}

// IFC preserves explicit zero values for false conditions in the score
// vector. Otherwise the executor returns only the selected securities.
func TestPanelConditions(t *testing.T) { runPanel(t, 3, checksPanelConditions()) }
func checksPanelConditions() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	up := func(b bar) bool { return b.Close > b.Open }
	down := func(b bar) bool { return b.Close < b.Open }
	pred := map[string]func([]bar) bool{
		"CROSS(C,O)":       func(v []bar) bool { return up(v[2]) && !up(v[1]) },
		"CROSSDOWN(C,O)":   func(v []bar) bool { return down(v[2]) && !down(v[1]) },
		"LONGCROSS(C,O,2)": func(v []bar) bool { return up(v[2]) && down(v[1]) && down(v[0]) },
		"EXIST(C>O,2)":     func(v []bar) bool { return up(v[1]) || up(v[2]) },
		"EVERY(C>O,3)":     func(v []bar) bool { return up(v[0]) && up(v[1]) && up(v[2]) },
		"NDAY(C,O,2)":      func(v []bar) bool { return up(v[1]) && up(v[2]) },
		"UPNDAY(C,2)":      func(v []bar) bool { return v[0].Close < v[1].Close && v[1].Close < v[2].Close },
		"DOWNNDAY(C,2)":    func(v []bar) bool { return v[0].Close > v[1].Close && v[1].Close > v[2].Close },
		"EXISTR(C>O,2,1)":  func(v []bar) bool { return up(v[0]) || up(v[1]) },
		"LAST(C>O,2,1)":    func(v []bar) bool { return up(v[0]) && up(v[1]) },
	}
	checks := map[string]func([]bar) float64{}
	for expression, test := range pred {
		checks["IFC("+expression+",1,0)"] = func(v []bar) float64 {
			if test(v) {
				return 1
			}
			return 0
		}
	}
	return checks
}

// Keep false as a numeric zero and use the real symbol as string input.
func TestPanelText(t *testing.T) { runPanel(t, 1, checksPanelText()) }
func checksPanelText() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	checks := map[string]func([]bar) float64{
		"STR2CON('5')+C":                              func(v []bar) float64 { return 5 + v[0].Close },
		"STRLEN(CODE())":                              func(v []bar) float64 { return float64(len(v[0].StockCode)) },
		"STRLEN(STRCAT('a',CODE()))":                  func(v []bar) float64 { return float64(1 + len(v[0].StockCode)) },
		"STRLEN(STRCAT6('a','b','c','d','e',CODE()))": func(v []bar) float64 { return float64(5 + len(v[0].StockCode)) },
		"STRLEN(STRSPACE(CODE()))":                    func(v []bar) float64 { return float64(1 + len(v[0].StockCode)) },
		"STRLEN(VARCAT(CODE(),'b'))":                  func(v []bar) float64 { return float64(1 + len(v[0].StockCode)) },
		"STRLEN(VARCAT6('a','b','c','d','e',CODE()))": func(v []bar) float64 { return float64(5 + len(v[0].StockCode)) },
	}
	for expr, pred := range map[string]func(bar) bool{
		"BETWEEN(C,L,H)":                  func(b bar) bool { return b.Low <= b.Close && b.Close <= b.High },
		"RANGE(C,L,H)":                    func(b bar) bool { return b.Low < b.Close && b.Close < b.High },
		"ISVALID(C)":                      func(b bar) bool { return !math.IsNaN(b.Close) && !math.IsInf(b.Close, 0) },
		"STRCMP(CODE(),'688348')":         func(b bar) bool { return b.StockCode == "688348" },
		"CODELIKE('000')":                 func(b bar) bool { return strings.HasPrefix(b.StockCode, "000") },
		"FINDSTR(CODE(),'12')":            func(b bar) bool { return strings.Contains(b.StockCode, "12") },
		"STRCMP(SUBSTR(CODE(),2,2),'00')": func(b bar) bool { return b.StockCode[1:3] == "00" },
		"STRCMP(CON2STR(C,0),'5')":        func(b bar) bool { return b.Close >= 4.5 && b.Close < 5.5 },
		"STRCMP(VAR2STR(C,0),'5')":        func(b bar) bool { return b.Close >= 4.5 && b.Close < 5.5 },
	} {
		checks["IFC("+expr+",1,0)"] = func(v []bar) float64 {
			if pred(v[0]) {
				return 1
			}
			return 0
		}
	}
	return checks
}

func TestPanelCalendar(t *testing.T) { runPanel(t, 1, checksPanelCalendar()) }
func checksPanelCalendar() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	checks := map[string]func([]bar) float64{
		"DTPRICE(C,0.1)":            func(v []bar) float64 { return float64((int64(math.Round(v[0].Close*1e6))*9+50000)/100000) / 100 },
		"ZTPRICE(C,0.1)":            func(v []bar) float64 { return float64((int64(math.Round(v[0].Close*1e6))*11+50000)/100000) / 100 },
		"TFILT(C,1200101,0,@day,0)": func(v []bar) float64 { return v[0].Close },
		"REFDATE(C,@day)":           func(v []bar) float64 { return v[0].Close },
		"TESTSKIP(C<O);C": func(v []bar) float64 {
			if v[0].Close < v[0].Open {
				return math.NaN()
			}
			return v[0].Close
		},
	}
	return checks
}

func TestPanelOffsets(t *testing.T) { runPanel(t, 3, checksPanelOffsets()) }
func checksPanelOffsets() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	return map[string]func([]bar) float64{
		"BARSSINCEN(C>O,3)": func(v []bar) float64 {
			for i, b := range v {
				if b.Close > b.Open {
					return float64(2 - i)
				}
			}
			return math.NaN()
		},
		"FINDHIGHBARS(C,1,2,2)": func(v []bar) float64 {
			if v[1].Close < v[0].Close {
				return 1
			}
			return 2
		},
		"FINDLOWBARS(C,1,2,1)": func(v []bar) float64 {
			if v[1].Close <= v[0].Close {
				return 1
			}
			return 2
		},
		"WR(H,L,C,3)": func(v []bar) float64 {
			hi, lo := max(v[0].High, v[1].High, v[2].High), min(v[0].Low, v[1].Low, v[2].Low)
			if hi == lo {
				return math.NaN()
			}
			return 100 * (hi - v[2].Close) / (hi - lo)
		},
	}
}

func TestPanelDeviation(t *testing.T) { runPanel(t, 3, checksPanelDeviation()) }
func checksPanelDeviation() map[string]func([]marketdata.Bar) float64 {
	type bar = marketdata.Bar
	return map[string]func([]bar) float64{
		"CCI(H,L,C,3)": func(v []bar) float64 {
			raw := func(b bar) int64 { return int64(math.Round((b.High + b.Low + b.Close) * 1e6)) }
			a, b, c := raw(v[0]), raw(v[1]), raw(v[2])
			sum := a + b + c
			dev := math.Abs(float64(3*a-sum)) + math.Abs(float64(3*b-sum)) + math.Abs(float64(3*c-sum))
			if dev == 0 {
				return math.NaN()
			}
			return 200 * float64(3*c-sum) / dev
		},
	}
}

func TestPanelEquality(t *testing.T) { runPanel(t, 1, checksPanelEquality()) }
func checksPanelEquality() map[string]func([]marketdata.Bar) float64 {
	return map[string]func([]marketdata.Bar) float64{
		"IFC(STRCMP(CON2STR(C,2),CON2STR(O,2)),1,0)": func(v []marketdata.Bar) float64 {
			cents := func(price float64) int64 { return (int64(math.Round(price*1e6)) + 5000) / 10000 }
			if cents(v[0].Close) == cents(v[0].Open) {
				return 1
			}
			return 0
		},
	}
}

// The target has one quote per session. Compare all cross-security scores
// with an independent SQL numeric average, including the 19 warmup days.
func TestReferencePanel(t *testing.T) {
	dsn := os.Getenv("QL38_PANEL")
	if dsn == "" {
		t.Skip("isolated panel required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	rows, e := db.Query(`select d::text,o,h,l,c,v,a,avg(c) over(order by d rows 19 preceding) from bars where code='300750' order by d`)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	closeByDay, mid := map[string]float64{}, map[string]float64{}
	var cross []replaydata.CrossBar
	for rows.Next() {
		var b replaydata.CrossBar
		var avg float64
		if e = rows.Scan(&b.Day, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount, &avg); e != nil || b.Volume <= 0 {
			t.Fatal(e, b.Day)
		}
		cross = append(cross, b)
		closeByDay[b.Day] = b.Close
		if len(cross) < 20 {
			avg = math.NaN()
		}
		mid[b.Day] = avg
	}
	if rows.Err() != nil || len(closeByDay) != 1565 {
		t.Fatal(rows.Err(), len(closeByDay))
	}
	snapshot := &replaydata.Snapshot{Version: panelVersion(), Adjustment: "none", References: map[string]map[string]float64{"equity:300750.SZ": closeByDay}, Cross: map[string][]replaydata.CrossBar{"300750.SZ": cross}, Indicators: map[string]string{"BOLL": "MID:BOLL_MID(C,20,2); UP:BOLL_UP(C,20,2); DOWN:BOLL_DOWN(C,20,2)"}}
	if os.Getenv("QL_FIXED_CHAIN") == "1" {
		db, p, codes, days, _ := chainInputs(t)
		for _, expr := range []string{"SECURITY('300750.SZ',CLOSE)", "CALCSTOCKINDEX('300750.SZ','BOLL',1)"} {
			t.Run(expr, func(t *testing.T) {
				r := runChainSnapshot(t, p, codes, days, expr, snapshot, vo.RebalanceDaily)
				if len(r.Snapshots) != len(days) || len(r.Trades) == 0 {
					t.Fatal("missing reference results")
				}
				verifyLedger(t, db, r, days)
				t.Log("orders", len(r.Orders), "trades", len(r.Trades), "snapshots", len(r.Snapshots))
			})
		}
		return
	}
	_, ev := buildFormulaStackWithDailyFields(true)
	runPanelWith(t, 1, map[string]func([]marketdata.Bar) float64{
		"SECURITY('300750.SZ',CLOSE)":          func(bs []marketdata.Bar) float64 { return closeByDay[bs[0].TradeDate.Format(time.DateOnly)] },
		"CALCSTOCKINDEX('300750.SZ','BOLL',1)": func(bs []marketdata.Bar) float64 { return mid[bs[0].TradeDate.Format(time.DateOnly)] },
	}, strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), snapshot)
}
