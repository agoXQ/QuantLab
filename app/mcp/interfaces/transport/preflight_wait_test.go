package transport

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func waitCode(r *mcp.CallToolResult) string {
	if r == nil || !r.IsError {
		return ""
	}
	return r.StructuredContent.(object)["error"].(object)["code"].(string)
}

func TestPreflightPolling(t *testing.T) {
	p := preflightPool{work: make(map[preflightKey]*preflightWork)}
	base := &bt.ResearchPreview{ClientId: "client", GrantId: "grant", StrategyId: 1}
	cohort := &bt.ResearchPreview{ClientId: "client", GrantId: "grant", StrategyId: 1, WarmupPeers: []*bt.WarmupPeer{{StrategyId: 1}, {StrategyId: 2}}}
	key := previewKey(7, cohort)
	resume := make(chan struct{})
	var calls atomic.Int64
	run := func(ctx context.Context) (*bt.PreflightResult, error) {
		calls.Add(1)
		<-resume
		return &bt.PreflightResult{PreviewId: "receipt", ExpiresMs: time.Now().Add(time.Minute).UnixMilli()}, ctx.Err()
	}
	initial, cancel := context.WithCancel(t.Context())
	_, _, pending := p.wait(initial, key, "", time.Millisecond, run)
	cancel()
	d := pending.StructuredContent.(object)
	id := d["preflight_id"].(string)
	if id == "" || d["can_submit"] != false || d["preview_id"] != nil || previewOutcome(pending, "ok") != "PREFLIGHT_PENDING" {
		t.Fatal(d)
	}
	for _, k := range []preflightKey{previewKey(8, base), previewKey(7, &bt.ResearchPreview{ClientId: "client", GrantId: "other", StrategyId: 1}), previewKey(7, &bt.ResearchPreview{ClientId: "client", GrantId: "grant", StrategyId: 2}), previewKey(7, &bt.ResearchPreview{ClientId: "other", GrantId: "grant", StrategyId: 1})} {
		if _, _, r := p.wait(t.Context(), k, id, 0, run); waitCode(r) != "PREFLIGHT_EXPIRED" {
			t.Fatal("foreign poll")
		}
	}
	if _, _, r := p.wait(t.Context(), previewKey(7, &bt.ResearchPreview{}), "", 0, run); waitCode(r) != "PREFLIGHT_BUSY" {
		t.Fatal("owner limit")
	}
	if _, _, r := p.wait(t.Context(), previewKey(7, base), id, 0, run); r == nil || r.IsError {
		t.Fatal("subset poll lost original cohort")
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, poll := p.wait(t.Context(), key, "", 0, run)
			if poll.StructuredContent.(object)["preflight_id"] != id {
				t.Error("duplicate id")
			}
		}()
	}
	wg.Wait()
	p.mu.Lock()
	done := p.work[key].done
	p.mu.Unlock()
	close(resume)
	<-done
	response, err, early := p.wait(t.Context(), key, id, 0, run)
	if calls.Load() != 1 || err != nil || early != nil || response.GetPreviewId() != "receipt" {
		t.Fatal("bad result", response, err, early)
	}
	if _, _, r := p.wait(t.Context(), key, id, 0, run); waitCode(r) != "PREFLIGHT_EXPIRED" {
		t.Fatal("duplicate read")
	}
}
func TestPreflightLimitsAndExpiry(t *testing.T) {
	p := preflightPool{work: make(map[preflightKey]*preflightWork)}
	slow := make(chan struct{})
	defer close(slow)
	run := func(context.Context) (*bt.PreflightResult, error) {
		<-slow
		return &bt.PreflightResult{Reason: "PRICE_GAP"}, nil
	}
	for i := 1; i <= maxPreflightActive; i++ {
		_, _, r := p.wait(t.Context(), preflightKey{owner: int64(i)}, "", 0, run)
		if r.IsError {
			t.Fatal("limit early")
		}
	}
	if _, _, r := p.wait(t.Context(), preflightKey{owner: 20}, "", 0, run); waitCode(r) != "PREFLIGHT_BUSY" {
		t.Fatal("global limit")
	}
	q := preflightPool{work: make(map[preflightKey]*preflightWork)}
	k := preflightKey{owner: 1}
	if _, _, r := q.wait(t.Context(), k, "", time.Second, func(context.Context) (*bt.PreflightResult, error) {
		return &bt.PreflightResult{ExpiresMs: time.Now().UnixMilli() - 1}, nil
	}); waitCode(r) != "PREFLIGHT_EXPIRED" {
		t.Fatal("stale")
	}
	if r, e, pending := q.wait(t.Context(), k, "", time.Second, func(context.Context) (*bt.PreflightResult, error) {
		return &bt.PreflightResult{Reason: "PRICE_GAP"}, nil
	}); r.GetReason() != "PRICE_GAP" || e != nil || pending != nil {
		t.Fatal("fast path")
	}
}
func TestResearchPoolEcho(t *testing.T) {
	want := []string{"000001", "600000"}
	out := object{"quality_warning": "selection bias", "universe": []string{"000001"}, "requested_universe": want, "excluded_symbols": []string{"600000"}, "excluded_count": 1, "requested_universe_count": 2, "universe_count": 1}
	if !researchPoolConfirmed(out, want) {
		t.Fatal("valid")
	}
	for key, value := range (object{"quality_warning": "", "universe": []string{"600000"}, "requested_universe": []string{"600000"}, "excluded_symbols": []string{"000002"}, "excluded_count": 0, "requested_universe_count": 3, "universe_count": 2}) {
		old := out[key]
		out[key] = value
		if researchPoolConfirmed(out, want) {
			t.Fatal("accepted", key)
		}
		out[key] = old
	}
	delete(out, "universe")
	delete(out, "requested_universe")
	if !researchPoolConfirmed(out, nil) {
		t.Fatal("full market")
	}
}

type batchQueueKey struct{}

// Adapt a one-slot test callback to the group scheduler. Actual MCP calls
// exercise the streaming client via TestScheduleSignedPreflight.
func (p *preflightPool) wait(ctx context.Context, k preflightKey, id string, wait time.Duration, run func(context.Context) (*bt.PreflightResult, error)) (*bt.PreflightResult, error, *mcp.CallToolResult) {
	batch, _ := ctx.Value(batchQueueKey{}).(bool)
	calls := []previewCall{{key: k, poll: id}}
	p.submit(ctx, calls, batch, wait, func(p *preflightPool, g []*preflightWork) {
		bg, cancel := context.WithTimeout(context.Background(), previewBudget)
		defer cancel()
		r, e := run(bg)
		p.complete(g[0], r, e, false)
	})
	if reply := calls[0].reply; reply != nil {
		return nil, nil, reply
	}
	return calls[0].work.response, calls[0].work.err, nil
}

func TestPreflightReceiptRevision(t *testing.T) {
	p := preflightPool{work: make(map[preflightKey]*preflightWork)}
	key := previewKey(7, &bt.ResearchPreview{ClientId: "c", GrantId: "g", StrategyId: 1})
	request := func(revision string) *preflightWork {
		call := []previewCall{{key: key}}
		p.submit(t.Context(), call, true, 0, func(p *preflightPool, items []*preflightWork) {
			p.complete(items[0], &bt.PreflightResult{PreviewId: revision, ExpiresMs: time.Now().Add(time.Minute).UnixMilli()}, nil, false)
		})
		if call[0].reply == nil || call[0].reply.IsError {
			t.Fatalf("new preview retrieved previous revision for %s", revision)
		}
		w := call[0].work
		select {
		case <-w.done:
		case <-time.After(time.Second):
			t.Fatal("slot not ready")
		}
		return w
	}
	poll := func(w *preflightWork, want string) {
		t.Helper()
		call := []previewCall{{key: key, poll: w.id}}
		p.submit(t.Context(), call, false, 0, nil)
		if call[0].reply != nil || call[0].work.response.PreviewId != want {
			t.Fatal("wrong revision", want, call[0].reply)
		}
	}
	a := request("A")
	b := request("B")
	if a.id == b.id {
		t.Fatal("identical pending IDs")
	}
	poll(b, "B")
	poll(a, "A")
	old := request("old")
	current := request("current")
	old.retention.Reset(time.Millisecond)
	for deadline := time.Now().Add(time.Second); ; {
		// The expired receipt must leave the new result available.
		c := []previewCall{{key: key, poll: old.id}}
		p.mu.Lock()
		p.reserve(&c[0], &preflightGroup{}, false)
		p.mu.Unlock()
		if waitCode(c[0].reply) == "PREFLIGHT_EXPIRED" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("old timer left obsolete result")
		}
		time.Sleep(time.Millisecond)
	}
	poll(current, "current")
}

func TestOpeningRejectionAudit(t *testing.T) {
	for reason, want := range map[string]string{"OPENING_EVIDENCE_MISSING": "OPENING_EVIDENCE_MISSING", "private input": "rejected"} {
		got := previewOutcome(result(object{"reason": reason, "can_submit": false}), "ok")
		if got != want {
			t.Errorf("got %s want %s", got, want)
		}
	}
}
