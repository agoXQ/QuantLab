package tests

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// localClaims supplies the already decoded market version. Storage and
// lease renewals are outside this CPU/heap experiment.
type localClaims struct {
	j.Repository
	version, start string
}

func (p localClaims) ClaimRun(ctx context.Context, v *j.BacktestJob) (bool, error) {
	v.Generation = 1
	v.Config.SnapshotID = p.version
	v.Config.SnapshotFormat = 2
	v.Config.WarmupStart = p.start
	return true, p.Update(ctx, v)
}
func (p localClaims) BeginOutput(c context.Context, _ *j.BacktestJob) (context.Context, func(), error) {
	return c, func() {}, nil
}

// Input is a local COPY CSV of one immutable daily market version, ordered by code,date.
func TestFullMarketPool(t *testing.T) {
	path := os.Getenv("QL_WIDE_CSV")
	if path == "" {
		t.Skip("requires offline daily bars")
	}
	file, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer file.Close()
	data := map[string][]m.Bar{}
	var codes []string
	calendar := map[time.Time]bool{}
	digest := sha256.New()
	scan := bufio.NewScanner(io.TeeReader(file, digest))
	for scan.Scan() {
		var b m.Bar
		var day string
		if _, e = fmt.Sscan(strings.ReplaceAll(scan.Text(), ",", " "), &b.StockCode, &day, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
			t.Fatal(e)
		}
		b.TradeDate, e = time.Parse(time.DateOnly, day)
		if e != nil {
			t.Fatal(e)
		}
		if len(data[b.StockCode]) == 0 {
			codes = append(codes, b.StockCode)
		}
		data[b.StockCode] = append(data[b.StockCode], b)
		calendar[b.TradeDate] = true
	}
	if scan.Err() != nil || len(codes) < 5000 || len(calendar) < 70 {
		t.Fatal(scan.Err(), len(codes), len(calendar))
	}
	var days []time.Time
	for d := range calendar {
		days = append(days, d)
	}
	slices.SortFunc(days, time.Time.Compare)
	t.Log(len(codes), len(days), days[len(days)-40], days[len(days)-1])
	var ref [5][32]byte
	var samples [2][2][]time.Duration
	for round := range 3 {
		for _, idx := range []int{round % 2, 1 - round%2} {
			n := 1 + 2*idx
			fx := newFixture(t)
			for _, code := range codes {
				fx.provider.SetBars(code, data[code])
			}
			fx.provider.SetCalendar(days)
			if os.Getenv("QL_WIDE_BOUND") == "1" {
				version := fmt.Sprintf("sha256:%x", digest.Sum(nil))
				fx.deps.Jobs = localClaims{fx.deps.Jobs, version, days[0].Format(time.DateOnly)}
				fx.deps.VerifyCoverage = func(_ context.Context, v *j.BacktestJob) error {
					if v.Config.SnapshotID != version || !slices.Equal(codes, v.Universe) {
						return fmt.Errorf("changed version or universe")
					}
					return nil
				}
				fx.deps.OpenFrozen = func(ctx context.Context, job *j.BacktestJob) (m.Provider, error) {
					if err := fx.deps.VerifyCoverage(ctx, job); err != nil {
						return nil, err
					}
					return fx.provider, nil
				}
			}
			fx.enableAsync(t, n)
			for hot := range 2 {
				runtime.GC()
				start := time.Now()
				var ids []int64
				for _, period := range []int{5, 10, 15, 20, 30} {
					r, e := fx.svc.Create(t.Context(), app.CreateBacktestRequest{UserID: 1, FormulaProfile: "tdx_daily_v1", InitialCapital: 1000000, Universe: codes, Formula: fmt.Sprintf("CLOSE > MA(CLOSE,%d) AND VOL > 0", period), Range: vo.DateRange{Start: days[len(days)-40], End: days[len(days)-1]}, Config: j.Config{LookbackBars: 60, MaxPositionCount: 10}})
					if e != nil {
						t.Fatal(e)
					}
					if _, e = fx.svc.Submit(t.Context(), r.Job.ID); e != nil {
						t.Fatal(e)
					}
					ids = append(ids, r.Job.ID)
				}
				peak := 0
				var heap uint64
				waitFor(t, 600*time.Second, 10*time.Millisecond, func() bool {
					_, active := fx.pool.Slots()
					peak = max(peak, int(active))
					var stats runtime.MemStats
					runtime.ReadMemStats(&stats)
					heap = max(heap, stats.HeapAlloc)
					for _, id := range ids {
						v, e := fx.svc.Get(t.Context(), id)
						if e != nil {
							t.Fatal(e)
						}
						if !v.Status.IsTerminal() {
							return false
						}
						if v.Status != vo.JobStatusCompleted {
							t.Fatal(v.Status, v.ErrorMessage)
						}
					}
					return true
				}, "lost work")
				elapsed := time.Since(start)
				t.Logf("round=%d workers=%d hot=%d peak=%d heapMiB=%d elapsed=%v", round, n, hot, peak, heap>>20, elapsed)
				if peak != n {
					t.Fatal("slot occupancy", peak)
				}
				samples[idx][hot] = append(samples[idx][hot], elapsed)
				for k, id := range ids {
					r, e := fx.svc.Run(t.Context(), id)
					if e != nil {
						t.Fatal(e)
					}
					if len(r.Snapshots) != 40 || len(r.Trades) == 0 || len(r.Orders) == 0 {
						t.Fatal("missing output", len(r.Snapshots), len(r.Trades), len(r.Orders))
					}
					h := sha256.New()
					enc := json.NewEncoder(h)
					write := func(x any) {
						if e := enc.Encode(x); e != nil {
							t.Fatal(e)
						}
					}
					for _, o := range r.Orders {
						v := *o
						v.JobID = 0
						v.ID = 0
						write(v)
					}
					for _, o := range r.Trades {
						v := *o
						v.JobID = 0
						v.ID = 0
						v.OrderID = 0
						write(v)
					}
					for _, v := range r.Snapshots {
						write([]any{v.TradeDate, v.TotalAsset, v.Cash, v.MarketValue})
					}
					got := [32]byte(h.Sum(nil))
					if round == 0 && idx == 0 && hot == 0 {
						ref[k] = got
					} else if ref[k] != got {
						t.Fatalf("nondeterminism %d", k)
					}
				}
			}
			fx.shutdown()
			fx.pool = nil
			fx.queue = nil
			fx.provider = nil
			fx.svc = nil
			fx.deps = app.Dependencies{}
		}
	}
	for h := range 2 {
		a, b := samples[0][h], samples[1][h]
		slices.Sort(a)
		slices.Sort(b)
		t.Log("hot", h, a, b)
		if b[1] >= a[1] {
			t.Errorf("regression hot=%d", h)
		}
	}
}
