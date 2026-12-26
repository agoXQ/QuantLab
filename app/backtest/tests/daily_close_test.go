package tests

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	market "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// Feed identical unconverted rows to the replay adapter and to an ordinary
// formula DataPort which deliberately has no access to the replay shortcut.
func compareDaily(t *testing.T, ctx context.Context, fx *fixture, q ex.Request) map[string]int64 {
	t.Helper()
	for _, code := range q.Universe {
		v := q.Bars[code]
		rows := make([]series.Bar, len(v))
		for i, b := range v {
			rows[i] = series.Bar{Timestamp: b.TradeDate, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: float64(b.Volume), Amount: b.Amount}
		}
		fx.formula.SetBars(code, rows)
	}
	ref := q
	ref.Bars = nil
	ref.RuntimeCache = nil
	want, e := fx.executor.Execute(ctx, ref)
	if e != nil {
		t.Fatalf("reference %s: %v", q.Formula, e)
	}
	observed, counter := replaymetrics.Observe(ctx)
	got, e := fx.executor.Execute(observed, q)
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("day %v rule %s got %+v, %v, want %+v", q.AsOfDate, q.Formula, got, e, want)
	}
	return counter.Snapshot()
}

func closeRequest() ex.Request {
	days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 64)
	q := ex.Request{OwnerID: 1, FormulaProfile: "tdx_daily_v1", DailySnapshotID: "20", AccountSnapshotID: "17", LookbackBars: 60, AsOfDate: days[63], DataVersion: "v1", Universe: []string{"Z", "A", "X", "B", "C", "D", "E"}, Bars: map[string][]market.Bar{}, RuntimeCache: map[string]any{}}
	for i, code := range q.Universe[:6] {
		q.Bars[code] = linearBars(days, 10, float64(1-i)/10)
	}
	q.Bars["X"][63].Close = math.NaN()
	q.Bars["B"][63].Close = math.Inf(1)
	q.Bars["C"][63].Close = math.Inf(-1)
	q.Bars["D"][63].Close = math.Nextafter(10, 11)
	return q
}

func TestDailyCloseSinglePoint(t *testing.T) {
	fx := newFixture(t)
	for _, tc := range []struct {
		rule string
		ma   int64
	}{
		{"MA(CLOSE,5)<MA(CLOSE,60)", 2}, {"CLOSE>0", 0}, {"10<C", 0}, {"C>=MA(C,5)", 1}, {"C<=10", 0}, {"C=10", 0}, {"C==10", 0}, {"C!=10", 0}, {"ma(c,3)>0", 1},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			q := closeRequest()
			q.Formula = tc.rule
			m := compareDaily(t, t.Context(), fx, q)
			if m["converted_bars"] != 0 || m["fast_evals"] != 1 || m["ma_points"] > int64(len(q.Universe))*tc.ma || tc.ma > 0 && m["ma_points"] == 0 {
				t.Fatalf("expected one replay evaluation without series conversion and at most %d MA points per code, got %v", tc.ma, m)
			}
		})
	}
}

func TestDailyCloseSharing(t *testing.T) {
	fx := newFixture(t)
	q := closeRequest()
	n := int64(len(q.Universe))
	q.Formula = "MA(CLOSE,5)<MA(CLOSE,60)"
	if m := compareDaily(t, t.Context(), fx, q); m["ma_points"] != 2*n || m["ma_hits"] != 0 {
		t.Fatal(m)
	}
	q.Formula = "MA(C,60)<=MA(C,5)"
	if m := compareDaily(t, t.Context(), fx, q); m["ma_points"] != 0 || m["ma_hits"] != 2*n {
		t.Fatalf("wanted both MA columns (including NaN) reused: %v", m)
	}
	// Same operand on both sides must share a result within the call, too.
	q.Formula = "MA(C,60)=MA(C,60)"
	if m := compareDaily(t, t.Context(), fx, q); m["ma_points"] != 0 || m["ma_hits"] != 2*n {
		t.Fatal(m)
	}
	q.RuntimeCache = map[string]any{}
	if m := compareDaily(t, t.Context(), fx, q); m["ma_points"] != n || m["ma_hits"] != n {
		t.Fatal(m)
	}
	// Only eight distinct combinations are retained. A full cache must not
	// prevent evaluating the remaining periods or evict earlier entries.
	q.RuntimeCache = map[string]any{}
	for period := 1; period <= 9; period++ {
		q.Formula = fmt.Sprintf("MA(C,%d)>0", period)
		if m := compareDaily(t, t.Context(), fx, q); m["ma_points"] != n {
			t.Fatalf("period %d: %v", period, m)
		}
	}
	if m := compareDaily(t, t.Context(), fx, q); m["ma_points"] != n || m["ma_hits"] != 0 {
		t.Fatalf("ninth period was cached: %v", m)
	}
	q.Formula = "MA(C,1)>0"
	if m := compareDaily(t, t.Context(), fx, q); m["ma_hits"] != n {
		t.Fatal(m)
	}
}

// In a partly loaded window the two compiled lookbacks can be different
// even though the resolved intervals are identical for every stock.
func TestDailyCloseActualWindows(t *testing.T) {
	fx := newFixture(t)
	for _, day := range []int{5, 6} {
		q := closeRequest()
		q.AsOfDate = q.Bars["Z"][day].TradeDate
		q.Formula = "MA(C,5)>MA(C,60)"
		compareDaily(t, t.Context(), fx, q)
		q.Formula = "MA(C,5)>0"
		m := compareDaily(t, t.Context(), fx, q)
		want := int64(0)
		if day == 5 {
			want = int64(len(q.Universe))
		}
		if m["ma_hits"] != want {
			t.Fatalf("visible rows=%d expected %d matching windows, got %v", day+1, want, m)
		}
	}
}

func TestDailyCloseVisibility(t *testing.T) {
	fx := newFixture(t)
	for _, research := range []bool{false, true} {
		q := closeRequest()
		q.Universe = []string{"Z", "A", "E"}
		q.Formula = "MA(C,5)>MA(C,60)"
		q.Bars["A"][58].Halted = true
		q.Bars["A"][58].Volume = 0
		q.Bars["A"] = append(q.Bars["A"][:59], q.Bars["A"][60:]...)
		ctx := t.Context()
		if research {
			ctx = replaydata.With(ctx, &replaydata.Snapshot{Version: "v1"})
		}
		for _, day := range []int{-1, 0, 58, 59, 60} {
			q.AsOfDate = q.Bars["Z"][0].TradeDate.AddDate(0, 0, day)
			if m := compareDaily(t, ctx, fx, q); m["fast_evals"] != 1 || m["converted_bars"] != 0 {
				t.Fatal(m)
			}
			observed, e := fx.executor.Execute(ctx, q)
			if e != nil {
				t.Fatal(e)
			}
			if (day >= 59) != (len(observed.Signals) > 0) {
				t.Fatalf("day %d, got %+v", day, observed)
			}
			sentinel := q.Bars["Z"][day+1].Close
			q.Bars["Z"][day+1].Close = -1e12
			q.RuntimeCache = map[string]any{}
			after, e := fx.executor.Execute(ctx, q)
			if e != nil || !reflect.DeepEqual(observed, after) {
				t.Fatalf("future leaked into day %d: %v %v", day, after, e)
			}
			q.Bars["Z"][day+1].Close = sentinel
		}
	}
}

func TestDailyCloseContextIsolation(t *testing.T) {
	fx := newFixture(t)
	for name, change := range map[string]func(*ex.Request){
		"account":   func(q *ex.Request) { q.AccountSnapshotID = "43" },
		"owner":     func(q *ex.Request) { q.OwnerID++ },
		"day":       func(q *ex.Request) { q.AsOfDate = q.AsOfDate.AddDate(0, 0, -1) },
		"window":    func(q *ex.Request) { q.LookbackBars = 3 },
		"daily":     func(q *ex.Request) { q.DailySnapshotID = "44" },
		"version":   func(q *ex.Request) { q.DataVersion = "v2" },
		"indicator": func(q *ex.Request) { q.IndicatorRevision = "17" },
		"order":     func(q *ex.Request) { q.Universe[0], q.Universe[1] = q.Universe[1], q.Universe[0] },
		"input": func(q *ex.Request) {
			q.Bars["Z"] = append([]market.Bar(nil), q.Bars["Z"]...)
			q.Bars["Z"][63].Close = -1000
		},
	} {
		t.Run(name, func(t *testing.T) {
			q := closeRequest()
			q.Formula = "MA(C,5)>0"
			compareDaily(t, t.Context(), fx, q)
			change(&q)
			if m := compareDaily(t, t.Context(), fx, q); m["ma_hits"] != 0 || m["ma_points"] != int64(len(q.Universe)) {
				t.Fatal(m)
			}
		})
	}
}

func TestDailyCloseFallback(t *testing.T) {
	fx := newFixture(t)
	for _, rule := range []string{"REF(C,1)>0", "CROSS(MA(C,5),MA(C,60))", "X:=MA(C,5);X>0", "MA(H,5)>0", "C+1", "EMA(C,5)>0", "C>MA(C,5) AND C>0", "MA(C,0)>0", "MA(C,C)>0", "POSITION_QTY>0", "FILTER(C>0,3)", `LAST_TF("5m",C>0)`} {
		t.Run(rule, func(t *testing.T) {
			q := closeRequest()
			q.Formula = rule
			ctx, c := replaymetrics.Observe(t.Context())
			_, err := fx.executor.Execute(ctx, q)
			m := c.Snapshot()
			if m["fast_evals"] != 0 || (err == nil && m["fallback_evals"] != 1) {
				t.Fatalf("unsafe shortcut %v, %v", m, err)
			}
			if err != nil {
				q.Bars = nil
				q.RuntimeCache = nil
				if _, old := fx.executor.Execute(t.Context(), q); old == nil || old.Error() != err.Error() {
					t.Fatalf("changed error: %v vs %v", old, err)
				}
			}
		})
	}
}
