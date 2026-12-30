package svc

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	mo "github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	provider "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"math"
	"os"
	"testing"
	"time"
)

type traceExecutor struct {
	executor.StrategyExecutor
	formula string
	hits    string
}

func (e *traceExecutor) Execute(ctx context.Context, r executor.Request) (*executor.Result, error) {
	v, err := e.StrategyExecutor.Execute(ctx, r)
	if err == nil && r.Formula == e.formula {
		if len(v.Signals) > 0 {
			e.hits += "1"
		} else {
			e.hits += "0"
		}
	}
	return v, err
}

// Private rules are optional test inputs and are never stored in source.
func TestRunParity(t *testing.T) {
	t.Setenv("FORWARD_ENABLED", "true")
	t.Setenv("FORWARD_WORKER_ENABLED", "false")
	t.Setenv("FORWARD_RPC_SECRET", "01234567890123456789012345678901")
	sc := &ServiceContext{DB: &sql.DB{}, MarketDataDB: &sql.DB{}, StrategyResolver: &versionFixture{}}
	sc.startForward(nil, nil)
	cases := []json.RawMessage{json.RawMessage(`{"formula_text":"FILTER(C>O,2)","sell_rule":"HOLD_DAYS>=1"}`), json.RawMessage(`{"formula_text":"FILTER(C>O,2) AND INDEX_CLOSE('000300')>SECURITY('600001.SH',CLOSE) AND RANK(C)=1"}`)}
	if raw := os.Getenv("QL_RUN_FIXTURE"); raw != "" {
		var more []json.RawMessage
		if json.Unmarshal([]byte(raw), &more) != nil || len(more) != 2 {
			t.Fatal("invalid private rule fixture")
		}
		cases = append(cases, more...)
		cases = append(cases, more[0])
	}
	for k, raw := range cases {
		t.Run(fmt.Sprint(k), func(t *testing.T) {
			cfg := job.DefaultConfig()
			cfg.StampDutyRate = .0005
			var spec struct {
				Text string `json:"formula_text"`
			}
			if json.Unmarshal(raw, &spec) != nil || json.Unmarshal(raw, &cfg) != nil {
				t.Fatal("fixture")
			}
			if k == 4 {
				spec.Text = "FILTER(" + spec.Text + ",2)"
			}
			if cfg.TradingPlan == nil {
				cfg.DecisionPolicy = &job.DecisionPolicy{Version: 1}
			}
			cfg.Normalize()
			if !cfg.ValidPolicy() {
				t.Fatal("policy")
			}
			first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			var days []time.Time
			for i := 0; i < 7; i++ {
				days = append(days, first.AddDate(0, 0, i))
			}
			p := provider.NewInMemory()
			codes := []string{"600001", "600002", "600003", "600004", "600005", "600006", "600007", "600008", "600009", "600010"}
			bars := map[string][]marketdata.Bar{}
			snap := &replaydata.Snapshot{Version: panelVersion(), References: map[string]map[string]float64{"index:000300.SH": {}, "equity:600001.SH": {}}}
			for i := -60; i < len(days); i++ {
				d := first.AddDate(0, 0, i)
				key := d.Format(time.DateOnly)
				snap.References["index:000300.SH"][key] = 4000 + float64(i)
				snap.References["equity:600001.SH"][key] = 10
				for x, c := range codes {
					px := 10 + float64(x)/10
					vol := int64(9000000)
					if x == 9 && i >= -4 {
						px += 1.4
						if i == 0 {
							vol = 1000000
						}
					}
					high := px + .11
					if x == 9 && i == -3 {
						high = 13.1
					}
					bars[c] = append(bars[c], marketdata.Bar{StockCode: c, TradeDate: d, Open: px - .01, Close: px, Low: px - .05, High: high, Amount: 1e8, Volume: vol})
				}
			}
			for c, b := range bars {
				p.SetBars(c, b)
			}
			j := &job.BacktestJob{ID: 1, Config: cfg, FormulaProfile: "tdx_daily_v1", Formula: spec.Text, Universe: codes, InitialCapital: 1e6, DataVersion: snap.Version}
			if err := sc.Forward.Prepare(t.Context(), j); err != nil {
				t.Fatal("preview", err)
			}
			j.Config.ReplayData = snap
			if j.Config.FilterMode != "" {
				j.Config.FilterStart = first.Format(time.DateOnly)
			}
			_, ev := buildFormulaStackWithDailyFields(true)
			a := &traceExecutor{strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), spec.Text, ""}
			r := runPanelExecutor(t, p, codes, days, spec.Text, snap, vo.RebalanceDaily, a, func(b *job.BacktestJob) {
				b.Config = cfg
				report, why := PrepareResearch(t.Context(), b, "none")
				if why != "" || report.Digest != j.Config.DependencyDigest {
					t.Fatal("replay dependencies", why)
				}
				b.Config.ReplayData = snap
				b.Config.WarmupStart = first.AddDate(0, 0, 1-report.Bars).Format(time.DateOnly)
				b.Config.SnapshotID = "isolated-run"
			})
			_, ev = buildFormulaStackWithDailyFields(true)
			f := &traceExecutor{strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), spec.Text, ""}
			st := app.ForwardState{Port: portfolio.New(1, j.InitialCapital)}
			fills, orders := 0, 0
			for i, d := range days {
				opens := map[string]mo.BarSnapshot{}
				current := map[string][]marketdata.Bar{}
				for c, bs := range bars {
					b := bs[i+60]
					opens[c] = mo.BarSnapshot{Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume, FillTime: d}
					current[c] = bs[61+i-j.Config.LookbackBars : 61+i]
				}
				if len(st.Pending) > 0 {
					trades, e := st.Open(j, d, opens, matching.NewNextOpenEngine(matching.EngineConfig{Now: time.Now}))
					if e != nil {
						t.Fatal(e)
					}
					for _, tr := range trades {
						if fills >= len(r.Trades) {
							t.Fatal("extra fill")
						}
						b := r.Trades[fills]
						if tr.StockCode != b.StockCode || tr.Side != b.Side || tr.Quantity != b.Quantity || tr.Price != b.Price || tr.Commission != b.Commission || tr.StampDuty != b.StampDuty {
							t.Fatal("fill mismatch", i)
						}
						fills++
					}
				}
				if e := st.Close(t.Context(), j, d, current, f); e != nil {
					t.Fatal(e)
				}
				for _, o := range st.Pending {
					if orders >= len(r.Orders) {
						t.Fatal("extra order")
					}
					b := r.Orders[orders]
					if b.StockCode != o.StockCode || b.Quantity != o.Quantity || b.Side != o.Side || !b.SubmittedAt.Equal(o.SubmittedAt) || !o.SubmittedAt.Equal(d.Add(7*time.Hour)) {
						t.Fatal("order mismatch", i)
					}
					orders++
				}
				v := st.Port.Snapshot(d)
				b := r.Snapshots[i]
				if math.Abs(v.TotalAsset-b.TotalAsset) > .0001 || math.Abs(v.Cash-b.Cash) > .0001 {
					t.Fatal("net value mismatch", i)
				}
				raw, e := json.Marshal(st)
				if e != nil {
					t.Fatal(e)
				}
				st = app.ForwardState{}
				if json.Unmarshal(raw, &st) != nil {
					t.Fatal("recovery")
				}
			}
			if a.hits != f.hits || fills == 0 || fills != len(r.Trades) || orders != len(r.Orders) || k == 0 && a.hits != "1001001" {
				t.Fatalf("trace %s %s, orders %d/%d, fills %d/%d", a.hits, f.hits, orders, len(r.Orders), fills, len(r.Trades))
			}
			t.Logf("sessions=%d hits=%s orders=%d fills=%d", len(days), a.hits, orders, fills)
		})
	}
}
