package frozen

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Interleave two publishers exactly between the second one's miss and INSERT,
// so both transactions see the same absent block without sleeps or polling.
func TestPublishChecksConflictingWriter(t *testing.T) {
	db, _ := testView(t)
	db.SetMaxOpenConns(4)
	t.Setenv("QL_REPLAY_MAX_BYTES", "")
	schema := "race_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := db.Exec("CREATE SCHEMA " + schema + "; CREATE TABLE " + schema + ".replay_block(digest text PRIMARY KEY, payload bytea NOT NULL); CREATE TABLE " + schema + ".replay_part(snapshot_id text,digest text)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	begin := func(t *testing.T) *sql.Tx {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { tx.Rollback() })
		execFixture(t, tx, "SET LOCAL search_path TO "+schema)
		return tx
	}
	locked := func(t *testing.T, table, key string) {
		t.Helper()
		probe := begin(t)
		defer probe.Rollback()
		var code *pq.Error
		var v int
		err := probe.QueryRow("SELECT 1 FROM "+table+" WHERE digest=$1 FOR UPDATE NOWAIT", key).Scan(&v)
		if !errors.As(err, &code) || code.Code != "55P03" {
			t.Fatalf("unprotected %s, err=%v", table, err)
		}
	}
	for _, outcome := range []string{"commit", "rollback", "corrupt"} {
		t.Run(outcome, func(t *testing.T) {
			ctx, c := replaymetrics.Observe(t.Context())
			raw := []byte("data-" + outcome)
			key := digest(raw)
			winner, loser := begin(t), begin(t)
			b := &byteBudget{}
			if err := b.put(ctx, winner, key, func() ([]byte, error) { return raw, nil }); err != nil {
				t.Fatal(err)
			}
			other := &byteBudget{}
			err := other.put(ctx, loser, key, func() ([]byte, error) {
				if outcome == "rollback" {
					return raw, winner.Rollback()
				}
				if outcome == "corrupt" {
					if _, err := winner.Exec("UPDATE replay_block SET payload='broken' WHERE digest=$1", key); err != nil {
						return nil, err
					}
				}
				return raw, winner.Commit()
			})
			if outcome == "corrupt" {
				if !errors.Is(err, corrupt) {
					t.Fatalf("trusted conflicting key: %v", err)
				}
				if err = loser.Rollback(); err != nil {
					t.Fatal(err)
				}
				return
			}
			v := c.Snapshot()
			if err != nil || v["block_misses"] != 2 || v["digest_reads"] != 2 || v["block_read_bytes"] != 64 || (other.used > 0) != (outcome == "rollback") {
				t.Fatal(err, other.used, v)
			}
			if outcome == "commit" {
				locked(t, "replay_block", key)
			}
			if _, err := loser.Exec("INSERT INTO replay_part VALUES('snap',$1)", key); err != nil {
				t.Fatal(err)
			}
			if err = loser.Commit(); err != nil {
				t.Fatal(err)
			}
			retry := begin(t)
			r := &reader{source: retry, pinned: "snap"}
			actual, err := r.readBlock(ctx, part{Digest: key}, "retry")
			if err != nil || string(actual) != string(raw) || c.Snapshot()["retry_bytes"] != int64(len(raw)) {
				t.Fatal(err, c.Snapshot())
			}
			locked(t, "replay_part", key)
			locked(t, "replay_block", key)
			if err := retry.Commit(); err != nil {
				t.Fatal(err)
			}
			// The collector is free to acquire both rows immediately afterwards.
			collector := begin(t)
			for _, table := range []string{"replay_part", "replay_block"} {
				var one int
				if err := collector.QueryRow("SELECT 1 FROM "+table+" WHERE digest=$1 FOR UPDATE NOWAIT", key).Scan(&one); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestWindowInvalidDigestAndInterruptedRead(t *testing.T) {
	for _, n := range []int{0, 1, 31, 33, 64} {
		if checkedDigest(make([]byte, n), true) != "" {
			t.Fatalf("accepted %d bytes", n)
		}
	}
	for _, fault := range []string{"busy", "closed", "malformed"} {
		t.Run(fault, func(t *testing.T) {
			ctx, c := replaymetrics.Observe(t.Context())
			tx := blockTable(t)
			r := windowFixture(t, ctx, tx)
			defer r.BeginWindowReuse()()
			if _, err := r.LoadBars(ctx, windowRequest(0, 3)); err != nil {
				t.Fatal(err)
			}
			r.EndWindow()
			switch fault {
			case "busy":
				// Competing calls bypass the owner without evicting its verified tail.
				r.window.mu.Lock()
				bars, err := r.LoadBars(ctx, windowRequest(4, 8))
				r.window.mu.Unlock()
				if err != nil || len(bars["a"]) != 5 || c.Snapshot()["carry_hits"] != 0 || c.Snapshot()["cache_live_bytes"] == 0 {
					t.Fatal(err, c.Snapshot())
				}
			case "closed":
				if err := tx.Rollback(); err != nil {
					t.Fatal(err)
				}
			case "malformed":
				// Force an invalid stream with a matching content address after a hit.
				raw := []byte("not a compressed stream")
				r.Parts[2].Digest = digest(raw)
				if _, err := tx.Exec("INSERT INTO replay_block VALUES($1,$2)", digest(raw), raw); err != nil {
					t.Fatal(err)
				}
			}
			bars, err := r.LoadBars(ctx, windowRequest(4, 8))
			v := c.Snapshot()
			if v["cache_live_bytes"] != 0 {
				t.Fatal("leak", v)
			}
			switch fault {
			case "busy":
				if err != nil || len(bars["a"]) != 5 || v["carry_hits"] != 1 {
					t.Fatal(err, v)
				}
			case "closed":
				if bars != nil || !errors.Is(err, sql.ErrTxDone) {
					t.Fatal(bars, err)
				}
			case "malformed":
				if bars != nil || !errors.Is(err, corrupt) {
					t.Fatal(bars, err)
				}
			}
		})
	}
}

// Cancel once the decoder has actually staged rows, prior to EOF.
type cancelAfterPage struct {
	context.Context
	budget *windowBudget
	cancel context.CancelFunc
}

func (c cancelAfterPage) Err() error {
	if c.budget.used.Load() >= pageBytes {
		c.cancel()
	}
	return c.Context.Err()
}
func TestWindowCancelBeforeEOF(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	r := windowFixture(t, ctx, blockTable(t))
	budget := &windowBudget{limit: readerLimit}
	r.window.budget = budget
	defer r.BeginWindowReuse()()
	parent, stop := context.WithCancel(ctx)
	defer stop()
	bars, err := r.LoadBars(cancelAfterPage{parent, budget, stop}, windowRequest(0, 3))
	v := c.Snapshot()
	if !errors.Is(err, context.Canceled) || bars != nil || budget.used.Load() != 0 || v["cache_peak_bytes"] < pageBytes || v["cache_live_bytes"] != 0 {
		t.Fatal(err, bars, v)
	}
	// There is no validated tail from a canceled attempt.
	if _, err = r.LoadBars(ctx, windowRequest(4, 8)); err != nil || c.Snapshot()["carry_hits"] != 0 {
		t.Fatal(err, c.Snapshot())
	}
}

// A long first window and a sparse stock share the same page budget as
// normal windows. Cancel the only reader holding a suffix while the other
// attempts finish using the complete, freshly decoded blocks.
func TestWindowConcurrentReadersAndLongWarmup(t *testing.T) {
	const attempts = 6
	budget := &windowBudget{limit: 2 * pageBytes}
	var readers [attempts]*reader
	var counters [attempts]*replaymetrics.Counter
	var contexts [attempts]context.Context
	q := windowRequest(0, 478)
	next := windowRequest(479, 503)
	var input []part
	var payloads [][]byte
	var days []time.Time
	for start := 0; start < 504; start += 21 {
		rows := map[string][]m.Bar{}
		p := part{Start: fixtureDay(start), End: fixtureDay(start + 20)}
		for day := start; day <= start+20; day++ {
			days = append(days, fixtureDay(day))
			rows["a"] = append(rows["a"], m.Bar{StockCode: "a", TradeDate: fixtureDay(day), Close: float64(day)})
			if day%83 == 0 {
				rows["b"] = append(rows["b"], m.Bar{StockCode: "b", TradeDate: fixtureDay(day), Close: float64(day)})
			}
		}
		raw, err := encodeBlock(t.Context(), &j.BacktestJob{Universe: q.StockCodes}, p.Start, p.End, rows)
		if err != nil {
			t.Fatal(err)
		}
		p.Digest = digest(raw)
		input = append(input, p)
		payloads = append(payloads, raw)
	}
	for i := range attempts {
		tx := blockTable(t)
		for j, p := range input {
			if _, err := tx.Exec("INSERT INTO replay_block VALUES($1,$2)", p.Digest, payloads[j]); err != nil {
				t.Fatal(err)
			}
		}
		r := &reader{source: tx, universe: poolIdentity(q.StockCodes), version: "v", manifest: manifest{Parts: input, Days: days}}
		r.window.budget = budget
		readers[i] = r
		contexts[i], counters[i] = replaymetrics.Observe(t.Context())
		t.Cleanup(r.BeginWindowReuse())
	}
	load := func(i int) {
		r := readers[i]
		out, err := r.LoadBars(contexts[i], q)
		if err != nil || len(out["a"]) != 479 || len(out["b"]) != 6 || out["a"][478].Close != 478 || out["none"] != nil {
			t.Errorf("reader %d incomplete first window: %v", i, err)
		}
		r.EndWindow()
	}
	load(0)
	held := budget.used.Load()
	if held < pageBytes || held > budget.limit {
		t.Fatal("missing reservation", held)
	}
	var group sync.WaitGroup
	for i := 1; i < attempts; i++ {
		group.Go(func() { load(i) })
	}
	group.Wait()
	if budget.used.Load() != held {
		t.Fatal("partial tail retained")
	}
	for i := 1; i < attempts; i++ {
		group.Go(func() {
			out, err := readers[i].LoadBars(contexts[i], next)
			readers[i].EndWindow()
			v := counters[i].Snapshot()
			if err != nil || len(out["a"]) != 25 || out["a"][0].Close != 479 || len(out["b"]) != 1 || out["b"][0].Close != 498 || v["cache_rejections"] != 1 || v["carry_hits"] != 0 || v["cache_live_bytes"] != 0 || v["decodes"] != 25 {
				t.Errorf("reader %d failed fallback: %v %v", i, err, v)
			}
		})
	}
	ctx, cancel := context.WithCancel(contexts[0])
	cancel()
	out, err := readers[0].LoadBars(ctx, next)
	group.Wait()
	if out != nil || !errors.Is(err, context.Canceled) || budget.used.Load() != 0 || counters[0].Snapshot()["cache_live_bytes"] != 0 {
		t.Fatal("cancelled reader retained budget", err, budget.used.Load())
	}
}
