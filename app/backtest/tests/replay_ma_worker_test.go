//go:build replaybench && (darwin || linux)

package tests

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"testing"

	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
)

// Compare every ordered signal and every business result, excluding diagnostic
// IDs and durations. Encoding one row at a time keeps digest memory bounded.
func replayOutputDigest(t *testing.T, trace *runTrace) string {
	t.Helper()
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, row := range trace.Rows {
		if err := enc.Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	job := trace.Job
	for _, v := range []any{
		trace.Orders, trace.Trades, trace.Snapshots, trace.Logs, trace.Report,
		job.Config.CoverageDigest, job.Config.ComparisonProof, job.DataVersion,
		job.DailySnapshotID, job.AccountSnapshotID, job.IndicatorRevision,
	} {
		if err := enc.Encode(v); err != nil {
			t.Fatal(err)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestReplayMADigest(t *testing.T) {
	a, b := runRecomputation(t, 32), runRecomputationWith(t, 32, useFullSeries)
	want := replayOutputDigest(t, a)
	if replayOutputDigest(t, b) != want {
		t.Fatal("identical replays must have the same digest")
	}
	signals := b.Rows[0].Signals
	signals[0], signals[1] = signals[1], signals[0]
	if replayOutputDigest(t, b) == want {
		t.Fatal("signal ordering disappeared from digest")
	}
}

// Each line on stdin requests one new job with new repositories. Only the
// executor survives across warm rounds. "series" masks LastMA in the local
// diagnostic build. Two externally supplied artifacts both run "native".
func TestReplayMAWorker(t *testing.T) {
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	var executor ex.StrategyExecutor
	var mode string
	for i := 1; in.Scan(); i++ {
		if i == 1 {
			mode = in.Text()
		}
		if mode != in.Text() || (mode != "series" && mode != "native") {
			t.Fatal("worker execution mode must be fixed")
		}
		ok := t.Run(strconv.Itoa(i), func(t *testing.T) {
			input := sha256.New()
			trace := runRecomputationObserved(t, 3000, func(fx *fixture) {
				if executor == nil {
					if mode == "series" {
						useFullSeries(fx)
					}
					executor = fx.deps.Executor
				}
				fx.deps.Executor = executor
			}, input)
			x := trace.Job.Config.Execution
			if trace.Report == nil || x == nil || x.ID == "" {
				t.Fatal("missing report or execution ID")
			}
			var r syscall.Rusage
			if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
				t.Fatal(err)
			}
			rss := r.Maxrss
			if runtime.GOOS == "linux" {
				rss *= 1024 // Linux reports KiB, Darwin reports bytes.
			}
			d := x.Duration
			c := trace.Counters
			// No DB, block store, submission queue or preloader in this fixture.
			for _, name := range []string{
				"source_scans", "source_rows", "source_bytes", "blocks", "raw_retained",
				"persisted_bytes", "spool_bytes", "converted_bars", "ma_points",
				"fast_evals", "fallback_evals", "ma_hits",
			} {
				if _, exists := c[name]; !exists {
					c[name] = 0
				}
			}
			limits := fmt.Sprintf("%s %s %s %d %d %s %s", runtime.GOOS, runtime.GOARCH,
				runtime.Version(), runtime.NumCPU(), runtime.GOMAXPROCS(0),
				os.Getenv("GOGC"), os.Getenv("GOMEMLIMIT"))
			err := out.Encode(map[string]any{
				"workload": "v2", "workload_size": len(trace.Job.Universe),
				"start":         trace.Job.Range.Start.Format("2006-01-02"),
				"end":           trace.Job.Range.End.Format("2006-01-02"),
				"input_digest":  fmt.Sprintf("%x", input.Sum(nil)),
				"output_digest": replayOutputDigest(t, trace),
				"resources":     limits, "resource_digest": fmt.Sprintf("%x", sha256.Sum256([]byte(limits))),
				"process": strconv.Itoa(os.Getpid()), "operation_ids": []string{x.ID},
				"submitted": 1, "reports": 1, "trades": len(trace.Trades),
				"ok": true, "failures": []string{}, "duplicate_charges": 0,
				"elapsed_ns": trace.Duration.Nanoseconds(), "rss_bytes": rss,
				"allocated_bytes": c["allocated_bytes"], "counters": c,
				"stages": map[string]int64{
					"preload": 0, "preparation": 0, "queue": 0, "load": d["LOADING_DATA"],
					"verify":   d["PRE_RUN_VERIFICATION"] + d["POST_RUN_VERIFICATION"],
					"evaluate": c["evaluate_ns"], "match": d["MATCHING"], "persist": d["PERSISTING"],
					"readable": 0,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
		})
		if !ok {
			return
		}
	}
	if err := in.Err(); err != nil {
		t.Fatal(err)
	}
}
