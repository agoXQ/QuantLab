package svc

import (
	"context"
	"database/sql"
	"math"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	ind "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	impl "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// Isolated numerical diagnostic, never a coverage certificate. Each uninterrupted
// segment is a fresh finite series. No indicator state crosses a missing session.
func TestStatePanel(t *testing.T) {
	dsn := os.Getenv("QL42_PANEL")
	if dsn == "" {
		t.Skip("requires isolated panel")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	days := map[time.Time]int{}
	dates, e := db.Query("select distinct d from bars order by d")
	if e != nil {
		t.Fatal(e)
	}
	for dates.Next() {
		var d time.Time
		if e = dates.Scan(&d); e != nil {
			t.Fatal(e)
		}
		days[d] = len(days) + 1
	}
	dates.Close()
	if dates.Err() != nil || len(days) != 1565 {
		t.Fatal("calendar", dates.Err())
	}
	source := "bars"
	chain := os.Getenv("QL_STATE_CHAIN") == "1"
	expected, expectedStocks := 7480818, 5520
	if os.Getenv("QL45_RAW") == "1" && (os.Getenv("QL45_LISTED") == "5" || os.Getenv("QL45_LISTED") == "6") {
		if chain && (os.Getenv("QL_CASH_PANEL") != "1" || os.Getenv("QL38_PANEL") != dsn || os.Getenv("QL_HALT_DIAGNOSTIC") != "1" || os.Getenv("QL_EXTRA_DIAGNOSTIC") == "1") {
			t.Fatal("state and trades require the same raw panel and confirmed halt calendar")
		}
		spec := rawPanel(t)
		source, expected, expectedStocks = spec.prices, spec.rows, spec.stocks
	} else if chain {
		if os.Getenv("QL_EXTRA_DIAGNOSTIC") != "1" || os.Getenv("QL_CASH_PANEL") != "1" {
			t.Fatal("require diagnostic prices and cash settlement")
		}
		source = "diagnostic_bars"
		expected += 8
	}
	picks := map[string]dailyPicks{}
	oracle := map[string]map[time.Time]marketdata.Bar{}
	best := map[string]dailyPicks{}
	rows, e := db.Query("select code,d,o,h,l,c from " + source + " order by code,d")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	lib := impl.NewLibrary()
	var bars []series.Bar
	var code string
	count, stocks, segments := 0, 0, 0
	errors, valid, seen := map[string]int{}, map[string]int{}, map[string]int{}
	flush := func() {
		if len(bars) == 0 {
			return
		}
		segments++
		field := func(f func(series.Bar) float64) ind.Arg {
			a := ind.SeriesArg(series.FromBars(bars, f))
			a.HistoryStart = func(int) bool { return true }
			return a
		}
		flag := func(v bool) float64 {
			if v {
				return 1
			}
			return 0
		}
		c := field(func(b series.Bar) float64 { return b.Close })
		h := field(func(b series.Bar) float64 { return b.High })
		l := field(func(b series.Bar) float64 { return b.Low })
		up := field(func(b series.Bar) float64 { return flag(b.Close > b.Open) })
		down := field(func(b series.Bar) float64 { return flag(b.Close < b.Open) })
		pos := field(func(b series.Bar) float64 { return flag(b.Close > 0) })
		n := ind.NumberArg
		results := map[string]series.Series{}
		call := func(names string, args ...ind.Arg) {
			for _, key := range strings.Fields(names) {
				fn, ok := lib.Get(key)
				if !ok {
					t.Fatal(key)
				}
				r, err := fn(args)
				if err != nil || r.Len() != len(bars) {
					t.Fatal(key, err)
				}
				results[strings.TrimPrefix(key, "TDX_")] = r
			}
		}
		call("TDX_EMA EXPMA EXPMEMA MEMA RSI", c, n(3))
		call("SMA", c, n(3), n(1))
		call("AMA DMA", c, n(.25))
		call("ATR", h, l, c, n(3))
		call("TMA", c, n(.5), n(.25))
		call("MACD MACD_DIF MACD_DEA MACD_HIST", c, n(2), n(3), n(2))
		call("SAR SARTURN", h, l, n(3), n(2), n(20))
		call("BARSLAST BARSLASTCOUNT", up)
		call("BARSLASTS", pos, n(2))
		call("BARSSINCE", pos)
		call("TDX_FILTER", pos, n(2))
		call("LOWRANGE TOPRANGE", c)
		call("SUMBARS SUMBARSX", c, n(100))
		call("TFILTER", up, down, n(0))
		call("TTFILTER", up, down, n(0), n(0), n(0))
		call("VALUEWHEN", up, c)
		if len(results) != 28 {
			t.Fatal(len(results))
		}
		nan := math.NaN()
		a, ema, m, tma := bars[0].Close, bars[0].Close, bars[0].Close, bars[0].Close
		fast, slow, dea, tr, gain, loss := 0., 0., 0., 0., 0., 0.
		last, streak, held := -1, 0, false
		stop, extreme, acc, rising := nan, 0., .02, false
		prefix := make([]int64, len(bars)+1)
		for i, b := range bars {
			want := func(names string, w float64) {
				for _, key := range strings.Fields(names) {
					v := results[key].At(i)
					seen[key]++
					if math.IsNaN(w) && math.IsNaN(v) {
						continue
					}
					if math.IsNaN(v) || math.IsNaN(w) || math.IsInf(v, 0) || math.Abs(v-w) > 1e-8*max(1, math.Abs(w)) {
						if errors[key] == 0 {
							t.Log("difference", key, code, b.Timestamp, i, v, w)
						}
						errors[key]++
					} else {
						valid[key]++
						if chain {
							if picks[key] == nil {
								picks[key] = dailyPicks{}
								oracle[key] = map[time.Time]marketdata.Bar{}
								best[key] = dailyPicks{}
							}
							if v > 0 {
								picks[key].consider(b.Timestamp.UTC(), code, v)
							}
							if w > 0 {
								d := b.Timestamp.UTC()
								best[key].consider(d, code, w)
								if best[key][d].StockCode == code {
									oracle[key][d] = marketdata.Bar{StockCode: code, Close: b.Close}
								}
							}
						}
					}
				}
			}
			x := b.Close
			if i > 0 {
				a += (x - a) / 4
				ema += (x - ema) / 2
				m += (x - m) / 3
				tma = tma/2 + x/4
				p := bars[i-1].Close
				v := max(b.High, p) - min(b.Low, p)
				g, d := max(x-p, 0), max(p-x, 0)
				if i <= 3 {
					tr += v / 3
					gain += g / 3
					loss += d / 3
				} else {
					tr += (v - tr) / 3
					gain = (2*gain + g) / 3
					loss = (2*loss + d) / 3
				}
			}
			want("AMA DMA", a)
			want("EMA EXPMA", ema)
			want("MEMA SMA", m)
			want("TMA", tma)
			if i < 3 {
				want("ATR RSI", nan)
			} else {
				want("ATR", tr)
				rsi := 50.
				if gain+loss > 0 {
					// Divide first so loss-free observations tie at exactly 100.
					rsi = (gain / (gain + loss)) * 100
				}
				want("RSI", rsi)
			}
			if i == 1 {
				fast = (bars[0].Close + x) / 2
			} else if i > 1 {
				fast = (fast + 2*x) / 3
			}
			if i < 2 {
				want("EXPMEMA MACD MACD_DIF MACD_DEA MACD_HIST SAR SARTURN", nan)
			} else {
				turn := 0.
				if i == 2 {
					slow = (bars[0].Close + bars[1].Close + x) / 3
					hi, lo := max(b.High, bars[0].High, bars[1].High), min(b.Low, bars[0].Low, bars[1].Low)
					rising = b.High+b.Low >= bars[0].High+bars[0].Low
					stop, extreme = lo, hi
					if !rising {
						stop, extreme = hi, lo
					}
				} else {
					slow = (slow + x) / 2
					stop += acc * (extreme - stop)
					if rising {
						stop = min(stop, bars[i-1].Low, bars[i-2].Low)
					} else {
						stop = max(stop, bars[i-1].High, bars[i-2].High)
					}
					if rising && b.Low < stop || !rising && b.High > stop {
						if rising {
							stop, extreme, turn = max(b.High, extreme), b.Low, -1
						} else {
							stop, extreme, turn = min(b.Low, extreme), b.High, 1
						}
						rising = !rising
						acc = .02
					} else if rising && b.High > extreme || !rising && b.Low < extreme {
						extreme = b.Low
						if rising {
							extreme = b.High
						}
						acc = min(.2, acc+.02)
					}
				}
				want("SAR", stop)
				want("SARTURN", turn)
				dif := fast - slow
				want("MACD MACD_DIF", dif)
				want("EXPMEMA", slow)
				if i == 2 {
					dea = dif
					want("MACD_DEA MACD_HIST", nan)
				} else {
					if i == 3 {
						dea = (dea + dif) / 2
					} else {
						dea = (dea + 2*dif) / 3
					}
					want("MACD_DEA", dea)
					want("MACD_HIST", 2*(dif-dea))
				}
			}
			if x > b.Open {
				last = i
				streak++
			} else {
				streak = 0
			}
			if last < 0 {
				want("BARSLAST VALUEWHEN", nan)
			} else {
				want("BARSLAST", float64(i-last))
				want("VALUEWHEN", bars[last].Close)
			}
			want("BARSLASTCOUNT", float64(streak))
			want("BARSSINCE", float64(i))
			if i == 0 {
				want("BARSLASTS", nan)
			} else {
				want("BARSLASTS", 1)
			}
			want("FILTER", flag(i%3 == 0))
			lo, hi := i-1, i-1
			for lo >= 0 && bars[lo].Close > x {
				lo--
			}
			for hi >= 0 && bars[hi].Close < x {
				hi--
			}
			want("LOWRANGE", float64(i-lo))
			want("TOPRANGE", float64(i-hi))
			prefix[i+1] = prefix[i] + int64(math.Round(x*1e6))
			j := sort.Search(i+1, func(k int) bool { return prefix[k] > prefix[i+1]-100000000 })
			if j == 0 {
				want("SUMBARS", float64(i+1))
				want("SUMBARSX", nan)
			} else {
				want("SUMBARS SUMBARSX", float64(i+2-j))
			}
			action := 0.
			if !held && x > b.Open {
				held = true
				action = 1
			} else if held && x < b.Open {
				held = false
				action = 2
			}
			want("TFILTER TTFILTER", action)
		}
		bars = bars[:0]
	}
	for rows.Next() {
		var sym string
		var b series.Bar
		if e = rows.Scan(&sym, &b.Timestamp, &b.Open, &b.High, &b.Low, &b.Close); e != nil {
			t.Fatal(e)
		}
		if sym != code {
			flush()
			stocks++
			code = sym
		} else if days[b.Timestamp] != days[bars[len(bars)-1].Timestamp]+1 {
			flush()
		}
		bars = append(bars, b)
		count++
	}
	flush()
	if rows.Err() != nil || count != expected || stocks != expectedStocks || len(seen) != 28 {
		t.Fatal(rows.Err(), count, stocks, len(seen))
	}
	t.Log("segments", segments)
	for k, total := range seen {
		t.Log("state", k, total, valid[k], errors[k])
		if total != count || valid[k] == 0 || errors[k] > 0 {
			t.Fail()
		}
	}

	if !chain || t.Failed() {
		return
	}
	_, p, codes, calendar, _ := chainInputs(t)
	var keys []string
	for k := range picks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Run(k, func(t *testing.T) {
			drift := 0
			for d := range days {
				if _, ok := oracle[k][d.UTC()]; !ok {
					oracle[k][d.UTC()] = marketdata.Bar{}
				}
				if picks[k][d.UTC()].StockCode != oracle[k][d.UTC()].StockCode {
					drift++
				}
			}
			t.Log("leader changes", drift)
			if drift > 0 {
				t.Error("selection mismatch")
			}
			r := runPanelExecutor(t, p, codes, calendar, k, &replaydata.Snapshot{Version: panelVersion()}, vo.RebalanceDaily, picks[k])
			if len(r.Snapshots) != len(calendar) || r.Report == nil {
				t.Fatal("missing report")
			}
			t.Logf("total_return=%g annual_return=%g", r.Report.TotalReturn, r.Report.AnnualReturn)
			verifyLedger(t, db, r, calendar)
			verifyPlans(t, r, oracle[k])
			t.Log("orders", len(r.Orders), "trades", len(r.Trades), "snapshots", len(r.Snapshots))
		})
	}
}

// Replay the verified full-universe daily winner under a single-slot mandate.
// The numerical pass precedes the trading pass; no re-evaluation by the DSL.
type dailyPicks map[time.Time]executor.Signal

func (p dailyPicks) consider(d time.Time, code string, score float64) {
	if best := p[d]; best.Score < score || best.Score == score && code < best.StockCode {
		p[d] = executor.Signal{StockCode: code, Score: score, Action: executor.SignalBuy}
	}
}
func (p dailyPicks) Execute(_ context.Context, q executor.Request) (*executor.Result, error) {
	r := &executor.Result{}
	if v, ok := p[q.AsOfDate.UTC()]; ok {
		r.Signals = []executor.Signal{v}
	}
	return r, nil
}
