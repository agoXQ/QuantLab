//go:build integration && replaybench && (darwin || linux)

package tests

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/metadata"
)

type historyComparison struct {
	Slot    int      `json:"slot"`
	Level   string   `json:"level"`
	Reasons []string `json:"reasons"`
	Changed []string `json:"changed"`
	DeltaPP *float64 `json:"delta_pp,omitempty"`
}

func traceHistoryResults(t *testing.T, ids []int64, row map[string]any, client bt.BacktestServiceClient) {
	t.Helper()
	start := time.Now()
	slots := make([]app.HistoryTrace, len(ids))
	sig, out := sha256.New(), sha256.New()
	data, ok := row["output_digest"].(string)
	if !ok || len(data) != 64 {
		t.Fatal("missing persisted output digest")
	}
	fmt.Fprintln(out, data)
	var ns int64
	for i, id := range ids {
		v, err := app.TakeHistoryTrace(id)
		if err != nil {
			t.Fatal(err)
		}
		if v.Days < 1 || v.Evaluations < 1 || v.ObservedNS <= 0 {
			t.Fatal("empty trace", v)
		}
		for k, n := range []int{v.Days, v.Orders, v.Trades, v.Days, 1} {
			key := fmt.Sprintf("slot_%d_table_%d", i, k)
			if fmt.Sprint(row[key]) != strconv.Itoa(n) {
				t.Fatalf("%s: in-memory count %d vs persisted count %v", key, n, row[key])
			}
		}
		slots[i] = v
		ns += v.ObservedNS
		fmt.Fprintln(sig, i, v.Signal)
		fmt.Fprintln(out, i, v.Trace)
	}
	if len(ids) > 1 {
		// Query only completed jobs, outside the timed service path. Exactly
		// one configured formula differs between slots in this workload.
		ctx := metadata.AppendToOutgoingContext(t.Context(), "x-user-id", fmt.Sprint(benchOwner))
		pairs := make([]historyComparison, 0, len(ids)-1)
		for i := 1; i < len(ids); i++ {
			res, err := client.WebComparison(ctx, &bt.ComparisonQuery{Baseline: ids[0], Candidate: ids[i], ExpectedChanges: []string{"formula_text"}})
			if err != nil {
				t.Fatal(err)
			}
			var pair historyComparison
			if err = json.Unmarshal([]byte(res.GetDataJson()), &pair); err != nil || pair.Level == "" {
				t.Fatal("no comparison", err, res.GetReason())
			}
			pair.Slot = i
			for j, s := range pair.Reasons {
				if raw, found := strings.CutPrefix(s, "missing_evidence:"); found {
					switch raw {
					case strconv.FormatInt(ids[0], 10):
						pair.Reasons[j] = "missing_evidence:baseline"
					case strconv.FormatInt(ids[i], 10):
						pair.Reasons[j] = "missing_evidence:candidate"
					default:
						t.Fatal("unmapped comparison identity")
					}
				}
			}
			pairs = append(pairs, pair)
		}
		cmp, err := json.Marshal(pairs)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(cmp)
		row["trace_comparisons"] = pairs
	}
	row["trace_slots"] = slots
	row["ordered_signal_digest"] = hex.EncodeToString(sig.Sum(nil))
	row["ordered_trace_digest"] = hex.EncodeToString(out.Sum(nil))
	row["observer_ns"] = ns
	// The pairing tool compares both digests per workload and rejects a
	// mismatch. No cross-process comparison has happened inside this worker.
	row["first_difference"] = nil
	row["observer_post_ns"] = time.Since(start).Nanoseconds()
}
