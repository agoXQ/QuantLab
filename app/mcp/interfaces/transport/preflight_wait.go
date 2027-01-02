package transport

import (
	"context"
	"slices"
	"sync"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	previewWait        = 8 * time.Second
	previewBudget      = 150 * time.Second
	previewRetention   = 2 * time.Minute
	maxPreflightActive = 4
	maxPreflightItems  = 16
)

type preflightWork struct {
	key       preflightKey
	query     *bt.ResearchPreview
	group     *preflightGroup
	id        string
	done      chan struct{}
	queued    bool
	changed   time.Time
	queueTime time.Duration

	retention *time.Timer
	until     time.Time
	response  *bt.PreflightResult
	err       error
	ack       bool
}

type previewCall struct {
	key   preflightKey
	query *bt.ResearchPreview
	poll  string
	reply *mcp.CallToolResult
	work  *preflightWork
}

type preflightRunner func(*preflightPool, []*preflightWork)

type preflightGroup struct {
	started bool
	items   []*preflightWork
	run     preflightRunner
}

type preflightPool struct {
	mu sync.Mutex
	// Pending includes running slots, in original admission order.
	pending []*preflightWork
	// Only in-flight work is indexed by its inputs. Completed results remain
	// available by receipt alone until claimed or expired.
	work     map[preflightKey]*preflightWork
	receipts map[string]*preflightWork
}

var preflightQueue = preflightPool{work: make(map[preflightKey]*preflightWork)}

func (w *preflightWork) setQueued(queued bool, now time.Time) {
	if w.queued == queued {
		return
	}
	if w.queued {
		w.queueTime += now.Sub(w.changed)
	}
	w.queued = queued
	w.changed = now
}

func (p *preflightPool) pendingStatus(w *preflightWork) *mcp.CallToolResult {
	now := time.Now()
	stage := "PREFLIGHT_SCANNING"
	var pos any
	elapsed := now.Sub(w.changed)
	queued := w.queueTime
	if w.queued {
		stage = "PREFLIGHT_QUEUED"
		index := 1
		for _, entry := range p.pending {
			if entry == w {
				break
			}
			if entry.queued {
				index++
			}
		}
		pos = index
		queued += elapsed
	}
	return result(object{"stage": stage, "queue_position": pos, "sampled_at": now.UTC().Format(time.RFC3339Nano), "estimated_finish_at": nil, "queued_ms": queued.Milliseconds(), "stage_elapsed_ms": elapsed.Milliseconds(), "status": "PENDING", "reason": "PREFLIGHT_PENDING", "valid": false, "can_submit": false, "usage_delta": 0, "preflight_id": w.id, "retry_after_ms": 2000, "next_action": "保留原参数，在 options.preflight_id 中传回编号并轮询。服务重启或编号失效时移除编号后重新预检。"})
}

func (p *preflightPool) reserve(call *previewCall, g *preflightGroup, batch bool) {
	k := call.key
	if k.owner <= 0 {
		call.reply = failure("", "INVALID_INPUT", 0)
		return
	}
	if call.poll != "" {
		// A subset poll may omit the rest of the original warmup cohort.
		w := p.receipts[call.poll]
		if w == nil || w.key != k && (!(w.key.grouped || w.key.slot != 0) || w.key.owner != k.owner || w.key.single != k.single) {
			call.reply = failure("", "PREFLIGHT_EXPIRED", 0)
			return
		}
		call.work = w
		return
	}
	if w := p.work[k]; w != nil {
		call.work = w
		return
	}
	held := 0
	for _, w := range p.receipts {
		if w.key.owner == k.owner {
			held++
		}
	}
	active := map[int64]bool{}
	for _, item := range p.pending {
		active[item.key.owner] = true
	}
	if len(p.receipts) >= maxPreflightItems || held >= 6 || !batch && (held >= 4 || active[k.owner] || len(active) >= maxPreflightActive) {
		call.reply = failure("", "PREFLIGHT_BUSY", 2000)
		return
	}
	w := &preflightWork{key: k, query: call.query, group: g, id: uuid.NewString(), done: make(chan struct{}), queued: true, changed: time.Now()}
	call.work = w
	if p.receipts == nil {
		p.receipts = make(map[string]*preflightWork)
	}
	p.work[k] = w
	p.receipts[w.id] = w
	p.pending = append(p.pending, w)
	g.items = append(g.items, w)
}

// Reserve a whole envelope under the queue lock. Only new work is dispatched.
// Polls and repeats never consume another slot.
func (p *preflightPool) submit(ctx context.Context, calls []previewCall, batch bool, wait time.Duration, run preflightRunner) {
	p.mu.Lock()
	defer p.mu.Unlock()
	g := &preflightGroup{run: run}
	for i := range calls {
		if calls[i].reply == nil {
			p.reserve(&calls[i], g, batch)
		}
	}
	p.schedule()
	if !batch && wait > 0 && len(g.items) == 1 {
		p.mu.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-g.items[0].done:
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
		p.mu.Lock()
	}
	for i := range calls {
		call := &calls[i]
		w := call.work
		if w == nil {
			continue
		}
		if p.receipts[w.id] != w {
			call.reply = failure("", "PREFLIGHT_EXPIRED", 0)
			continue
		}
		if w.until.IsZero() {
			call.reply = p.pendingStatus(w)
			continue
		}
		delete(p.receipts, w.id)
		w.retention.Stop()
		if !time.Now().Before(w.until) {
			call.reply = failure("", "PREFLIGHT_EXPIRED", 0)
		}
	}
}

// A group keeps its owner's lane while individual slots switch between
// working and waiting for shared input. No network operation holds the lock.
func (p *preflightPool) schedule() {
	busy := map[int64]bool{}
	for _, w := range p.pending {
		if w.group.started {
			busy[w.key.owner] = true
		}
	}
	for _, w := range p.pending {
		if len(busy) >= maxPreflightActive {
			break
		}
		if busy[w.key.owner] {
			continue
		}
		busy[w.key.owner] = true
		g := w.group
		g.started = true
		w.setQueued(false, time.Now())
		go g.run(p, g.items)
	}
}

func (p *preflightPool) complete(w *preflightWork, r *bt.PreflightResult, e error, ack bool) {
	until := time.Now().Add(previewRetention)
	if r != nil && r.Reason == "" && time.UnixMilli(r.ExpiresMs).Before(until) {
		until = time.UnixMilli(r.ExpiresMs)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.work, w.key)
	w.response, w.err, w.until, w.ack = r, e, until, ack
	w.retention = time.AfterFunc(time.Until(until), func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.receipts[w.id] == w {
			delete(p.receipts, w.id)
		}
	})
	w.group = nil
	w.query = nil
	idx := slices.Index(p.pending, w)
	p.pending = slices.Delete(p.pending, idx, idx+1)
	close(w.done)
	p.schedule()
}

// A research-mode preview may shrink the pool, but the effective and
// excluded sets must exactly partition an explicitly requested pool.
func researchPoolConfirmed(data object, requested []string) bool {
	if warning, _ := data["quality_warning"].(string); warning == "" || data["excluded_count"] == nil || data["excluded_symbols"] == nil {
		return false
	}
	var excluded []string
	var n int
	if decode(data["excluded_symbols"], &excluded) != nil || decode(data["excluded_count"], &n) != nil || n != len(excluded) {
		return false
	}
	return poolConfirmed(data, requested, excluded)
}

// The candidate set is partitioned into manual exclusions, missing daily
// bars (research only), and executable symbols. Never trust a smaller echo.
func poolConfirmed(data object, requested, excluded []string) bool {
	var total, used int
	if decode(data["requested_universe_count"], &total) != nil || decode(data["universe_count"], &used) != nil || used <= 0 || total < used {
		return false
	}
	if raw, exists := data["backtest_exclusion"]; exists {
		var b struct {
			Version    int      `json:"version"`
			Candidates int      `json:"candidate_count"`
			Checked    int      `json:"checked_pool_count"`
			Count      int      `json:"excluded_count"`
			Codes      []string `json:"excluded_symbols"`
		}
		if decode(raw, &b) != nil || b.Version != 1 || b.Candidates != total || b.Codes == nil || b.Count != len(b.Codes) || b.Checked != total-b.Count || !slices.IsSorted(b.Codes) {
			return false
		}
		excluded = append(excluded, b.Codes...)
	}
	if total-used != len(excluded) {
		return false
	}
	seen := make(map[string]bool)
	for _, code := range excluded {
		if seen[code] || code == "" {
			return false
		}
		seen[code] = true
	}
	if len(requested) == 0 {
		return true
	}
	var original, effective []string
	if decode(data["requested_universe"], &original) != nil || !slices.Equal(original, requested) || len(requested) != total || decode(data["universe"], &effective) != nil || len(effective) != used {
		return false
	}
	for _, code := range effective {
		if seen[code] {
			return false
		}
		seen[code] = true
	}
	for _, code := range requested {
		if !seen[code] {
			return false
		}
	}
	return true
}
