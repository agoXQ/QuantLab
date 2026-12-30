package svc

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	events "github.com/agoXQ/QuantLab/app/backtest/infrastructure/event"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// QL38_WIDE is a dedicated disposable copy. Only the test schema is written.
func TestWideAcceptance(t *testing.T) {
	dsn := os.Getenv("QL38_WIDE")
	version, count := "2026.06.18.135738", 5520
	if os.Getenv("QL45_RAW") == "1" {
		version, count = "tushare-daily-raw-v1", rawPanel(t).stocks
	} else if copyDSN := os.Getenv("QL40_MARKET"); copyDSN != "" {
		dsn = copyDSN
		version, count = "tushare-daily-raw-v1", 5851
	}
	if dsn == "" {
		t.Skip("dedicated multi-year market copy required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	var codes pq.StringArray
	if e = db.QueryRow("select array_agg(distinct stock_code order by stock_code) from market_bar").Scan(&codes); e != nil || len(codes) != count {
		t.Fatal(e, len(codes))
	}
	schema := "accept_" + uuid.New().String()[:8]
	if _, e = db.Exec("create schema " + schema); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("drop schema " + schema + " cascade")
	dst, e := sql.Open("postgres", dsn+"&search_path="+schema+",public")
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	if _, e = dst.Exec(migrations.Schema()); e != nil {
		t.Fatal(e)
	}
	store := frozen.Store{DB: dst}
	for _, n := range []int{1, 100, len(codes)} {
		for _, window := range []struct {
			start, end string
			days       int
		}{{"2025-01-01", "2025-12-31", 243}, {"2020-01-02", "2026-06-22", 1565}} {
			t.Run(fmt.Sprintf("%d-%d", n, window.days), func(t *testing.T) {
				busy := os.Getenv("QL_TURNOVER_PANEL") == "1"
				formula := "C>MA(C,5)"
				if busy {
					formula = "IFC(C>O,1,0)"
				}
				j := phaseJob(formula, version, "", window.end)
				if busy {
					j.Config.ExecutionMode = vo.ExecutionModeRebalance
					j.Config.CommissionRate = .0003
					j.Config.MinCommission = 5
					j.Config.SlippageRate = .001
				}
				j.Universe = codes[:n]
				j.Range.Start, _ = vo.ParseDate(window.start)
				j.InitialCapital = 1000000
				j.UserID = 1
				j.Status = vo.JobStatusCreated
				j.Config.RebalanceFrequency = vo.RebalanceDaily
				j.Config.MaxPositionCount = 1
				if os.Getenv("QL42_CASH") == "1" {
					j.Config.SettlementVersion = "cash_v1"
				}
				start := time.Now()
				r, why, err := PrepareSnapshot(ctx, db, j, "none")
				if err != nil || why != "" {
					t.Fatal(why, err)
				}
				if busy && os.Getenv("QL_HALT_DIAGNOSTIC") == "1" {
					// Frozen sessions carry the last known close for valuation only.
					// Never synthesize an executable opening quote or a revision ID.
					sessions := &replaydata.Sessions{Halts: map[string]map[string]replaydata.Halt{}}
					haltSQL := diagnosticHaltQuery()
					if os.Getenv("QL45_RAW") == "1" {
						spec := rawPanel(t)
						if spec.halts == 0 {
							t.Fatal("missing stop panel")
						}
						haltSQL = "select code,d from " + spec.stops
					}
					rows, err := db.Query("with h as ("+haltSQL+") select h.code,h.d::text,(select c from bars b where b.code=h.code and b.d<h.d order by b.d desc limit 1) from h where h.d between $1 and $2 and h.code=any($3)", window.start, window.end, pq.Array(j.Universe))
					if err != nil {
						t.Fatal(err)
					}
					defer rows.Close()
					for rows.Next() {
						var code, day string
						var close float64
						if err = rows.Scan(&code, &day, &close); err != nil || close <= 0 {
							t.Fatal(code, day, err)
						}
						if sessions.Halts[code] == nil {
							sessions.Halts[code] = map[string]replaydata.Halt{}
						}
						sessions.Halts[code][day] = replaydata.Halt{Close: close}
					}
					if rows.Err() != nil {
						t.Fatal(rows.Err())
					}
					t.Log("retrospective sessions", sessions.Count())
					j.Config.Sessions = sessions
				}
				j.Config.WarmupStart = window.start
				j.Config.CoverageDigest = r.Digest
				pre := time.Since(start)
				start = time.Now()
				src, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
				if e != nil {
					t.Fatal(e)
				}
				defer src.Rollback()
				tx, e := dst.Begin()
				if e != nil {
					t.Fatal(e)
				}
				defer tx.Rollback()
				if e = store.Capture(ctx, src, tx, j, uuid.NewString()); e != nil {
					t.Fatal(e)
				}
				if e = tx.Commit(); e != nil {
					t.Fatal(e)
				}
				src.Rollback()
				capture := time.Since(start)
				var size int64
				if e = dst.QueryRow("select sum(octet_length(payload)) from replay_part join replay_block using(digest) where snapshot_id=$1", j.Config.SnapshotID).Scan(&size); e != nil {
					t.Fatal(e)
				}
				t.Logf("pre=%s freeze=%s bytes=%d", pre, capture, size)
				if e = store.Verify(ctx, j); e != nil {
					t.Fatal(e)
				}
				run := func() (string, error) {
					copyJob := *j
					copyJob.Universe = slices.Clone(j.Universe)
					jobs := mem.NewJobRepository()
					_, ev := buildFormulaStackWithDailyFields(true)
					svc := app.NewService(app.Dependencies{Jobs: jobs, Orders: mem.NewOrderRepository(), Trades: mem.NewTradeRepository(), Portfolios: mem.NewPortfolioRepository(), Reports: mem.NewReportRepository(), Executor: strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), Matching: matching.NewNextOpenEngine(matching.EngineConfig{Now: time.Now}), OpenFrozen: store.Open, Publisher: events.Noop{}, Clock: time.Now})
					if e := jobs.Create(ctx, &copyJob); e != nil {
						return "", e
					}
					result, e := svc.Run(ctx, copyJob.ID)
					if e != nil {
						return "", e
					}
					if busy && len(result.Trades) < window.days/2 {
						return "", fmt.Errorf("insufficient turnover: %d fills", len(result.Trades))
					}
					if len(result.Snapshots) != window.days || len(result.Trades) == 0 {
						return "", fmt.Errorf("snapshots=%d trades=%d", len(result.Snapshots), len(result.Trades))
					}
					h := sha256.New()
					for _, tr := range result.Trades {
						fmt.Fprintln(h, tr.StockCode, tr.TradeTime.Format(time.DateOnly), tr.Price, tr.Quantity, tr.Side)
					}
					for _, o := range result.Orders {
						fmt.Fprintln(h, o.StockCode, o.Quantity, o.FilledQty, o.Status, o.Reason)
						if busy {
							fmt.Fprintln(h, o.SubmittedAt, o.Side, o.Settlement)
						}
					}
					for _, s := range result.Snapshots {
						fmt.Fprintln(h, s.TradeDate.Format(time.DateOnly), s.TotalAsset, s.Cash)
					}
					return fmt.Sprintf("fills=%d digest=%x", len(result.Trades), h.Sum(nil)), nil
				}
				start = time.Now()
				first, e := run()
				if e != nil {
					t.Fatal(e)
				}
				t.Logf("cold=%s %s", time.Since(start), first)
				start = time.Now()
				second, e := run()
				if e != nil || second != first {
					t.Fatalf("replay drift %s %s %v", first, second, e)
				}
				t.Logf("warm=%s", time.Since(start))
				workers, repeats := 0, 0
				if os.Getenv("QL42_THREE") == "1" {
					workers, repeats = 3, 2
				} else if n == 100 && (window.days == 243 || os.Getenv("QL42_CASH") != "") {
					workers, repeats = 4, 5
				}
				if workers > 0 {
					var wg sync.WaitGroup
					times := make([]time.Duration, workers*repeats)
					start = time.Now()
					for i := range workers {
						wg.Add(1)
						go func() {
							defer wg.Done()
							for k := range repeats {
								s := time.Now()
								v, e := run()
								times[i*repeats+k] = time.Since(s)
								if e != nil || v != first {
									t.Errorf("concurrent drift %s %v", v, e)
								}
							}
						}()
					}
					wg.Wait()
					slices.Sort(times)
					if len(times) == 20 {
						t.Logf("concurrency=4 runs=20 elapsed=%s p95=%s", time.Since(start), times[18])
					} else {
						t.Logf("concurrency=%d elapsed=%s samples=%v", workers, time.Since(start), times)
					}
				}
			})
		}
	}
}

// Independently verify the suspension and the eight missing quotations.
// No writes to either dataset. Different amount precision prevents an exact splice.
func TestHistoricalGaps(t *testing.T) {
	wide, sample := os.Getenv("QL38_WIDE"), os.Getenv("QL35_SAMPLE")
	if wide == "" || sample == "" {
		t.Skip("dedicated price and source copies required")
	}
	db, err := sql.Open("postgres", sample)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var halt, resume, absent bool
	err = db.QueryRow(`select
 count(*) filter(where dataset='suspend_d' and trade_date='2015-05-19' and payload->>'suspend_type'='S' and coalesce(payload->>'suspend_timing','')='')=1,
 count(*) filter(where dataset='suspend_d' and trade_date='2015-05-20' and payload->>'suspend_type'='R')=1,
 count(*) filter(where dataset='daily' and trade_date='2015-05-19')=0
 from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id
 where object_code='601226.SH' and trade_date between '2015-05-18' and '2015-05-20' and not withdrawn`).Scan(&halt, &resume, &absent)
	if err != nil || !halt || !resume || !absent {
		t.Fatal(err, halt, resume, absent)
	}
	prices, err := sql.Open("postgres", wide)
	if err != nil {
		t.Fatal(err)
	}
	defer prices.Close()
	type quote struct{ open, high, low, close, volume, amount float64 }
	read := func(db *sql.DB, sqlText string) map[string]quote {
		rows, err := db.Query(sqlText)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		result := map[string]quote{}
		for rows.Next() {
			var d string
			var q quote
			if err = rows.Scan(&d, &q.open, &q.high, &q.low, &q.close, &q.volume, &q.amount); err != nil {
				t.Fatal(err)
			}
			if _, exists := result[d]; exists || q.low <= 0 || q.low > min(q.open, q.close) || q.high < max(q.open, q.close) || q.volume <= 0 || q.amount <= 0 {
				t.Fatal(d, q)
			}
			result[d] = q
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		return result
	}
	local := read(prices, `select trade_date::text,open_price,high_price,low_price,close_price,volume,amount from market_bar where stock_code='000001' and trade_date between '2024-01-01' and '2024-12-31'`)
	incoming := read(db, `select trade_date::text,payload->>'open',payload->>'high',payload->>'low',payload->>'close',(payload->>'vol')::numeric*100,(payload->>'amount')::numeric*1000 from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id where dataset='daily' and object_code='000001.SZ' and not withdrawn and trade_date between '2024-03-29' and '2024-04-15'`)
	if len(local) != 234 || len(incoming) != 10 {
		t.Fatal(len(local), len(incoming))
	}
	for _, d := range []string{"2024-03-29", "2024-04-15"} {
		l, r := local[d], incoming[d]
		if l.amount == r.amount || float64(float32(r.amount)) != l.amount {
			t.Fatal(d, l, r)
		}
		r.amount = l.amount
		if l != r {
			t.Fatal(d, l, r)
		}
	}
	for d, q := range incoming {
		if _, exists := local[d]; !exists {
			local[d] = q
		}
	}
	if len(local) != 242 {
		t.Fatal(len(local))
	}
}
