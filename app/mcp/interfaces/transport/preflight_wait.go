package transport

import (
	"context"
	"crypto/sha256"
	"slices"
	"sync"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"
)

const (
	previewWait        = 8 * time.Second
	previewBudget      = 150 * time.Second
	previewRetention   = 2 * time.Minute
	maxPreflightActive = 4
	maxPreflightItems  = 16
)

type batchSlotKey struct{}

type preflightKey struct {
	slot    int // Identical batch entries each need their own single-use preview.
	owner   int64
	digest  [32]byte
	single  [32]byte
	grouped bool
}

func previewKey(owner int64, q *bt.ResearchPreview) preflightKey {
	// Client ID, grant ID, frozen strategy version, quality and fees are all in q.
	wire, err := (proto.MarshalOptions{Deterministic: true}).Marshal(q)
	if err != nil {
		return preflightKey{}
	}
	key := preflightKey{owner: owner, digest: sha256.Sum256(wire)}
	key.single = key.digest
	if len(q.WarmupPeers) > 0 {
		single := proto.Clone(q).(*bt.ResearchPreview)
		single.WarmupPeers = nil
		key.single = previewKey(owner, single).digest
		key.grouped = true
	}
	return key
}

type preflightWork struct {
	accepted, started time.Time
	queued            bool
	run               func(context.Context) (*bt.PreflightResult, error)
	id                string
	done              chan struct{}
	retention         *time.Timer
	until             time.Time
	response          *bt.PreflightResult
	err               error
}

type preflightPool struct {
	pending []preflightKey
	mu      sync.Mutex
	work    map[preflightKey]*preflightWork
}

var preflightQueue = preflightPool{work: make(map[preflightKey]*preflightWork)}

func (p *preflightPool) pendingStatus(k preflightKey, w *preflightWork) *mcp.CallToolResult {
	id := w.id
	now := time.Now()
	stage := "PREFLIGHT_SCANNING"
	var pos any
	since, end := w.started, w.started
	if w.queued {
		stage = "PREFLIGHT_QUEUED"
		pos = slices.Index(p.pending, k) + 1
		since, end = w.accepted, now
	}
	queued := end.Sub(w.accepted).Milliseconds()

	return result(object{"stage": stage, "queue_position": pos, "sampled_at": now.UTC().Format(time.RFC3339Nano), "estimated_finish_at": nil, "queued_ms": queued, "stage_elapsed_ms": now.Sub(since).Milliseconds(), "status": "PENDING", "reason": "PREFLIGHT_PENDING", "valid": false, "can_submit": false, "usage_delta": 0, "preflight_id": id, "retry_after_ms": 2000, "next_action": "保留原参数，在 options.preflight_id 中传回编号并轮询。服务重启或编号失效时移除编号后重新预检。"})
}

// A preview is registered for confirmation only by the caller claiming its
// result. Background work produces no reusable MCP submission credential.
func (p *preflightPool) wait(ctx context.Context, k preflightKey, id string, wait time.Duration, run func(context.Context) (*bt.PreflightResult, error)) (*bt.PreflightResult, error, *mcp.CallToolResult) {
	if k.owner <= 0 {
		return nil, nil, failure("", "INVALID_INPUT", 0)
	}
	p.mu.Lock()
	// A poll may contain just the pending item. Resolve only by its
	// opaque receipt plus every original per-item input and authorization.
	if id != "" {
		for key, item := range p.work {
			if (key.grouped || key.slot != 0) && key.owner == k.owner && key.single == k.single && item.id == id {
				k = key
				break
			}
		}
	}
	w := p.work[k]
	if id != "" && (w == nil || w.id != id) {
		p.mu.Unlock()
		return nil, nil, failure("", "PREFLIGHT_EXPIRED", 0)
	}
	if w == nil {
		active, own, held := 0, 0, 0
		for key, v := range p.work {
			if key.owner == k.owner {
				held++
			}
			if v.until.IsZero() {
				active++
				if key.owner == k.owner {
					own++
				}
			}
		}
		batch, _ := ctx.Value(batchQueueKey{}).(bool)
		if len(p.work) >= maxPreflightItems || held >= 6 || !batch && (own >= 1 || held >= 4 || active >= maxPreflightActive) {
			p.mu.Unlock()
			return nil, nil, failure("", "PREFLIGHT_BUSY", 2000)
		}
		w = &preflightWork{accepted: time.Now(), id: uuid.NewString(), done: make(chan struct{})}
		p.work[k] = w
		w.run = run
		w.queued = true
		p.pending = append(p.pending, k)
		p.schedule()
	} else {
		wait = 0
	}
	p.mu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-w.done:
		case <-ctx.Done():
			p.mu.Lock()
			defer p.mu.Unlock()
			return nil, nil, p.pendingStatus(k, w)
		case <-timer.C:
			p.mu.Lock()
			defer p.mu.Unlock()
			return nil, nil, p.pendingStatus(k, w)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.work[k] != w {
		return nil, nil, failure("", "PREFLIGHT_EXPIRED", 0)
	}
	if w.until.IsZero() {
		return nil, nil, p.pendingStatus(k, w)
	}
	delete(p.work, k)
	w.retention.Stop()
	if !time.Now().Before(w.until) {
		return nil, nil, failure("", "PREFLIGHT_EXPIRED", 0)
	}
	return w.response, w.err, nil
}

// schedule runs with mu held. Select the oldest eligible owner, leaving
// other items in order. Only the authenticated poller receives a credential.
func (p *preflightPool) schedule() {
	busy := map[int64]bool{}
	for k, w := range p.work {
		if !w.queued && w.until.IsZero() {
			busy[k.owner] = true
		}
	}
	keep := p.pending[:0]
	for _, k := range p.pending {
		w := p.work[k]
		if busy[k.owner] || len(busy) >= maxPreflightActive {
			keep = append(keep, k)
			continue
		}
		w.queued = false
		w.started = time.Now()
		busy[k.owner] = true
		go p.execute(k, w, w.run)
	}
	p.pending = keep
}

func (p *preflightPool) execute(k preflightKey, w *preflightWork, run func(context.Context) (*bt.PreflightResult, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), previewBudget)
	defer cancel()
	r, e := run(ctx)
	until := time.Now().Add(previewRetention)
	if r != nil && r.Reason == "" && time.UnixMilli(r.ExpiresMs).Before(until) {
		until = time.UnixMilli(r.ExpiresMs)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	w.response, w.err, w.until = r, e, until
	w.retention = time.AfterFunc(time.Until(until), func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.work[k] == w {
			delete(p.work, k)
		}
	})
	w.run = nil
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
	var total, n, used int
	if decode(data["excluded_symbols"], &excluded) != nil || decode(data["excluded_count"], &n) != nil || decode(data["requested_universe_count"], &total) != nil || decode(data["universe_count"], &used) != nil || total <= 0 || used <= 0 || n != len(excluded) || total-used != n {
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
