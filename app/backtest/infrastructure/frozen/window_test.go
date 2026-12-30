package frozen

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func fixtureDay(i int) time.Time { return time.Date(2025, 1, 1+i, 0, 0, 0, 0, time.UTC) }
func windowRequest(lo, hi int) m.BarsRequest {
	return m.BarsRequest{StockCodes: []string{"a", "b", "none"}, DataVersion: "v", Range: vo.DateRange{Start: fixtureDay(lo), End: fixtureDay(hi)}}
}
func blockTable(t *testing.T) *sql.Tx {
	_, tx := testView(t)
	execFixture(t, tx, "CREATE TEMP TABLE replay_block(digest text primary key,payload bytea not null)")
	return tx
}

func windowFixture(t *testing.T, ctx context.Context, tx *sql.Tx) *reader {
	r := &reader{source: tx, version: "v", universe: poolIdentity(windowRequest(0, 0).StockCodes)}
	for start := 0; start < 9; start += 3 {
		rows := map[string][]m.Bar{}
		for i := start; i < start+3; i++ {
			rows["a"] = append(rows["a"], m.Bar{StockCode: "a", TradeDate: fixtureDay(i), Open: 10, Close: float64(i + 1), Industry: "abc", Halted: true, OpeningLimit: 1, PreClose: 41, UpperLimit: 45, LimitKnown: true, Volume: 18})
			if i != 4 {
				rows["b"] = append(rows["b"], m.Bar{StockCode: "b", TradeDate: fixtureDay(i)})
			}
			r.Days = append(r.Days, fixtureDay(i))
		}
		p := part{Start: fixtureDay(start), End: fixtureDay(start + 2)}
		raw, err := encodeBlock(ctx, &j.BacktestJob{Universe: windowRequest(0, 0).StockCodes}, p.Start, p.End, rows)
		if err != nil {
			t.Fatal(err)
		}
		p.Digest = digest(raw)
		if _, err = tx.Exec("INSERT INTO replay_block VALUES($1,$2)", p.Digest, raw); err != nil {
			t.Fatal(err)
		}
		r.Parts = append(r.Parts, p)
	}
	return r
}
func TestWindowAccounting(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	r := windowFixture(t, ctx, blockTable(t))
	if err := r.verify(ctx); err != nil {
		t.Fatal(err)
	}
	for _, q := range []m.BarsRequest{windowRequest(0, 3), windowRequest(4, 8)} {
		if _, err := r.LoadBars(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.fetch(ctx, part{Digest: "missing"}); !errors.Is(err, missing) {
		t.Fatal(err)
	}
	v := c.Snapshot()
	if v["block_reads"] != 7 || v["payload_reads"]+v["digest_reads"] != 7 || v["block_misses"] != 1 ||
		v["load_reads"] != 4 || v["verify_reads"] != 3 || v["windows"] != 2 || v["decodes"] != 4 || v["decoded"] != 22 || v["used"] != 17 || v["inflate_bytes"] <= 0 || v["inflate_ns"] <= 0 || v["gob_ns"] <= 0 {
		t.Fatalf("unbalanced window reads: %v", v)
	}
}

func TestPublishChecksActualDigest(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	tx := blockTable(t)
	b, err := admission(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 4097)
	key := digest(raw)
	loads := 0
	put := func() error { return b.put(ctx, tx, key, func() ([]byte, error) { loads++; return raw, nil }) }
	for range 2 {
		if err := put(); err != nil {
			t.Fatal(err)
		}
	}
	v := c.Snapshot()
	if loads != 1 || b.used != int64(len(raw)) || v["block_misses"] != 1 || v["digest_reads"] != 2 || v["block_read_bytes"] != 64 {
		t.Errorf("unexpected database reads/charge: %v loads=%d used=%d", v, loads, b.used)
	}
	execFixture(t, tx, "UPDATE replay_block SET payload='x'")
	if err := put(); !errors.Is(err, corrupt) {
		t.Fatal("accepted changed payload", err)
	}
}

func TestVerifyDigestAndFallback(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		ctx, c := replaymetrics.Observe(t.Context())
		if fallback {
			ctx = replaymetrics.Without(ctx, "digest")
		}
		tx := blockTable(t)
		r := windowFixture(t, ctx, tx)
		if err := r.verify(ctx); err != nil {
			t.Fatal(err)
		}
		v := c.Snapshot()
		if fallback && v["payload_reads"] != 3 || !fallback && (v["digest_reads"] != 3 || v["block_read_bytes"] != 96) {
			t.Errorf("fallback=%v unexpected reads %v", fallback, v)
		}
		execFixture(t, tx, "UPDATE replay_block SET payload='x'")
		var d discrepancy
		if err := r.verify(ctx); !errors.As(err, &d) || !errors.Is(err, corrupt) || d.field != "market_block" || !d.start.Equal(fixtureDay(0)) {
			t.Fatal("wrong block error", err)
		}
		execFixture(t, tx, "DELETE FROM replay_block")
		if !errors.Is(r.verify(ctx), missing) {
			t.Fatal("missing block")
		}
	}
}

type scopedReader interface {
	BeginWindowReuse() func()
	EndWindow()
}

func TestReaderWindowOwnership(t *testing.T) {
	var r reader
	w, ok := any(&r).(scopedReader)
	if !ok {
		t.Fatal("reader has no explicit release boundary")
	}
	done := w.BeginWindowReuse()
	w.EndWindow()
	done()
	done()
}

func TestWindowReusesOnlyAdjacentSuffix(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	r := windowFixture(t, ctx, blockTable(t))
	var end = func() {}
	if w, ok := any(r).(scopedReader); ok {
		defer w.BeginWindowReuse()()
		end = w.EndWindow
	}
	before, err := r.LoadBars(ctx, windowRequest(0, 3))
	if err != nil || len(before["a"]) != 4 {
		t.Fatal(err, before)
	}
	before["a"][0].Close = -1
	end()
	next, err := r.LoadBars(ctx, windowRequest(4, 8))
	if err != nil || len(next["a"]) != 5 || next["a"][0].Close != 5 || len(next["b"]) != 4 || next["none"] != nil {
		t.Fatal(err, next)
	}
	end()
	v := c.Snapshot()
	if v["decodes"] != 3 || v["carry_hits"] != 1 || v["hit_reads"] != 1 || v["digest_reads"] != 1 || v["used"] != 17 || v["cache_live_bytes"] != 0 {
		t.Fatal("boundary decoded twice", v)
	}
}

func TestRecheckCachedWindowFaults(t *testing.T) {
	for _, fault := range []struct {
		sql  string
		want error
	}{
		{"UPDATE replay_block SET payload='x'", corrupt}, {"DELETE FROM replay_block", missing},
	} {
		ctx, c := replaymetrics.Observe(t.Context())
		tx := blockTable(t)
		r := windowFixture(t, ctx, tx)
		if w, ok := any(r).(scopedReader); ok {
			defer w.BeginWindowReuse()()
		}
		if _, err := r.LoadBars(ctx, windowRequest(0, 3)); err != nil {
			t.Fatal(err)
		}
		if w, ok := any(r).(scopedReader); ok {
			w.EndWindow()
		}
		execFixture(t, tx, fault.sql)
		got, err := r.LoadBars(ctx, windowRequest(4, 8))
		if got != nil || !errors.Is(err, fault.want) {
			t.Fatal(got, err)
		}
		v := c.Snapshot()
		if v["cache_peak_bytes"] == 0 || v["cache_live_bytes"] != 0 || v["payload_reads"] != 2 {
			t.Error("cache not released after failed recheck", v)
		}
	}
}

func TestBoundedGobScratch(t *testing.T) {
	codes := []string{"a", "b", "c", "d", "e", "f"}
	rows := map[string][]m.Bar{}
	for n, k := range codes {
		for i := 0; i < []int{22, 3, 22, 0, 65, 22}[n]; i++ {
			bar := m.Bar{StockCode: k, TradeDate: fixtureDay(i)}
			if k == "a" || k == "e" {
				bar.Halted = true
				bar.OpeningLimit = 1
				bar.Volume = 9
				bar.Industry = "finance"
				bar.LimitKnown = true
				bar.PreClose = 2
			}
			rows[k] = append(rows[k], bar)
		}
	}
	q := windowRequest(0, 65)
	q.StockCodes = codes
	data, err := encodeBlock(t.Context(), &j.BacktestJob{Universe: codes}, q.Range.Start, q.Range.End, rows)
	if err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context) float64 {
		return testing.AllocsPerRun(10, func() {
			out := make(map[string][]m.Bar)
			for _, k := range codes {
				out[k] = nil
			}
			output := blockOutput{q: q, bars: out, fast: !replaymetrics.Disabled(ctx, "decode")}
			if err := output.decode(ctx, data); err != nil {
				t.Fatal(err)
			}
			for _, k := range codes {
				if !slices.Equal(out[k], rows[k]) {
					t.Fatalf("stale data for %s: %+v", k, out[k])
				}
			}
		})
	}
	slow := run(replaymetrics.Without(t.Context(), "decode"))
	fast := run(t.Context())
	if fast >= slow {
		t.Errorf("decode allocations %.0f, control %.0f", fast, slow)
	}
}

func TestCacheBudgetConcurrent(t *testing.T) {
	budget := &windowBudget{limit: readerLimit}
	for _, n := range []int64{0, -1, 1<<63 - 1, readerLimit + 1} {
		if _, ok := budget.acquire(n); ok {
			t.Fatal("bad charge", n)
		}
	}
	var wg sync.WaitGroup
	ready := make(chan bool, 10)
	release := make(chan struct{})
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := windowState{budget: budget}
			ready <- w.reserve(readerLimit)
			<-release
			w.dropTail()
			w.dropTail()
		}()
	}
	count := 0
	for range 10 {
		if <-ready {
			count++
		}
	}
	if count != 1 || budget.used.Load() != readerLimit {
		t.Error("not exclusive", count)
	}
	close(release)
	wg.Wait()
	if budget.used.Load() != 0 {
		t.Fatal("unreleased charge")
	}
}

func TestWindowFallsBackWhenTailCannotBeReused(t *testing.T) {
	for _, scenario := range []string{"zero", "over", "jump", "reverse", "subset", "duplicate", "cancel", "disabled", "differentVersion", "close"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, c := replaymetrics.Observe(t.Context())
			b := &windowBudget{limit: readerLimit}
			r := windowFixture(t, ctx, blockTable(t))
			r.window.budget = b
			switch scenario {
			case "zero":
				b.limit = 0
			case "over":
				b.limit = pageBytes + 9000
			case "disabled":
				ctx = replaymetrics.Without(ctx, "carry")
			}
			closeRun := r.BeginWindowReuse()
			defer closeRun()
			if _, err := r.LoadBars(ctx, windowRequest(0, 3)); err != nil {
				t.Fatal(err)
			}
			r.EndWindow()
			q := windowRequest(4, 8)
			var want error
			switch scenario {
			case "jump":
				q.Range.Start = fixtureDay(6)
			case "reverse":
				q = windowRequest(0, 2)
			case "subset":
				q.StockCodes = []string{"a"}
			case "duplicate":
				q = windowRequest(0, 3)
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				want = context.Canceled
			case "differentVersion":
				q.DataVersion = "new"
				want = changed
			case "close":
				closeRun()
			}
			got, err := r.LoadBars(ctx, q)
			if !errors.Is(err, want) {
				t.Fatal(err, want)
			}
			if want == nil {
				duration := int(q.Range.End.Sub(q.Range.Start)/(24*time.Hour)) + 1
				if len(got["a"]) != duration || !got["a"][0].TradeDate.Equal(q.Range.Start) {
					t.Fatal(got)
				}
			}
			closeRun()
			v := c.Snapshot()
			if b.used.Load() != 0 || v["cache_live_bytes"] != 0 || v["carry_hits"] != 0 {
				t.Fatal(v)
			}
			if (scenario == "zero" || scenario == "over") && v["cache_rejections"] == 0 {
				t.Fatal("not rejected", v)
			}
			if (scenario == "zero" || scenario == "over" || scenario == "disabled") && v["decodes"] != 4 {
				t.Fatal("partial cache", v)
			}
		})
	}
}

func TestWindowDeniesOversizedTailBeforeAllocating(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	r := windowFixture(t, ctx, blockTable(t))
	q := windowRequest(0, 0)
	// The estimate assumes a dense pool. A sparse pool still gets the
	// correct result if it is more economical to avoid speculative pages.
	q.StockCodes = append(q.StockCodes, make([]string, 32000)...)
	r.universe = poolIdentity(q.StockCodes)
	closeRun := r.BeginWindowReuse()
	defer closeRun()
	got, err := r.LoadBars(ctx, q)
	if err != nil || len(got["a"]) != 1 {
		t.Fatal(err)
	}
	v := c.Snapshot()
	if v["cache_peak_bytes"] != 0 || v["cache_reject_start"] != 1 {
		t.Fatal("allocated before checking estimate", v)
	}
}

func TestSpareIncludedUntilEndWindow(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	var r reader
	r.window.budget = &windowBudget{limit: spareLimit}
	done := r.BeginWindowReuse()
	defer done()
	r.window.begin(ctx)
	if !r.window.reserveSpare(spareLimit) || r.window.reserveSpare(1) {
		t.Fatal("spare limit")
	}
	if c.Snapshot()["cache_live_bytes"] != spareLimit {
		t.Error("under-reported spare capacity")
	}
	r.EndWindow()
	if r.window.budget.used.Load() != 0 || c.Snapshot()["cache_live_bytes"] != 0 {
		t.Fatal("leaked spare")
	}
}

// Modifying the caller's pool after Open must not enable retention for a
// request that differs from the pool covered by the proof.
func TestWindowBoundToVerifiedUniverse(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	tx := blockTable(t)
	f := windowFixture(t, ctx, tx)
	q := windowRequest(0, 3)
	job := &j.BacktestJob{UserID: 7, DataVersion: "v", Universe: q.StockCodes, Range: q.Range, Config: j.Config{SnapshotFormat: 2}}
	proofID, err := proof(job)
	if err != nil {
		t.Fatal(err)
	}
	f.Proof = proofID
	f.RuleProof = true
	raw, err := json.Marshal(f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	job.Config.SnapshotID = digest(raw)
	execFixture(t, tx, "CREATE TEMP TABLE replay_manifest(snapshot_id text,owner_id bigint,manifest bytea,state text)")
	if _, err = tx.Exec("INSERT INTO replay_manifest VALUES ($1,$2,$3,'ready')", job.Config.SnapshotID, job.UserID, raw); err != nil {
		t.Fatal(err)
	}
	r, err := openSnapshot(ctx, tx, job)
	if err != nil {
		t.Fatal(err)
	}
	defer r.BeginWindowReuse()()
	q.StockCodes[2] = "altered"
	first, err := r.LoadBars(ctx, q)
	if err != nil || len(first["a"]) != 4 {
		t.Fatal(err, first)
	}
	r.EndWindow()
	if v := c.Snapshot(); v["cache_live_bytes"] != 0 || v["cache_peak_bytes"] != 0 {
		t.Fatal("retained rows for modified job universe", v)
	}
}
