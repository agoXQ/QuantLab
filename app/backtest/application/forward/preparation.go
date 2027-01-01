package forward

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"go.opentelemetry.io/otel/trace"
)

type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type cachedInput struct {
	until   time.Time
	payload []byte
}
type preparationCache struct {
	mu    sync.Mutex
	items map[string]cachedInput
	bytes int
}

func (c *preparationCache) get(k string, out any) bool {
	c.mu.Lock()
	v, ok := c.items[k]
	c.mu.Unlock()
	return ok && time.Now().Before(v.until) && json.Unmarshal(v.payload, out) == nil
}
func (c *preparationCache) put(ctx context.Context, k string, value any, ttl time.Duration) {
	b, err := json.Marshal(value)
	if err != nil || len(b) > 64<<10 || ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = make(map[string]cachedInput)
	}
	c.bytes -= len(c.items[k].payload)
	delete(c.items, k)
	for len(c.items) >= 256 || c.bytes+len(b) > 5<<20 {
		for key, v := range c.items {
			delete(c.items, key)
			c.bytes -= len(v.payload)
			break
		}
	}
	c.items[k] = cachedInput{time.Now().Add(ttl), b}
	c.bytes += len(b)
}

// Cached immutable content is never evidence of current ownership.
type ownerReader interface {
	ForwardOwner(context.Context, int64) (int64, string, error)
}

func (s *Service) version(ctx context.Context, owner, sid, vid int64, preview bool) (*strategysync.StrategySnapshot, error) {
	k := fmt.Sprintf("%d/%d/%d", owner, sid, vid)
	var v strategysync.StrategySnapshot
	if r, ok := s.Resolver.(ownerReader); ok && preview && s.versions.get(k, &v) {
		id, title, e := r.ForwardOwner(ctx, sid)
		if e != nil {
			return nil, e
		}
		v.AuthorID, v.Title = id, title
		return &v, nil
	}
	a, e := s.Resolver.Resolve(ctx, sid, vid)
	if e == nil && a != nil && a.StrategyID == sid && a.VersionID == vid && a.AuthorID == owner && a.FormulaText != "" {
		s.versions.put(ctx, k, a, 5*time.Minute)
	}
	return a, e
}
func (s *Service) calendar(ctx context.Context, start time.Time, preview bool) ([]time.Time, error) {
	k := date(start)
	var days []time.Time
	if preview && s.calendars.get(k, &days) {
		return days, nil
	}
	published := true
	var e error
	if s.PublishedDays != nil {
		days, published, e = s.PublishedDays(ctx, start)
	} else {
		days, e = s.Days(ctx, start)
	}
	if e == nil && published && len(days) >= 2 {
		s.calendars.put(ctx, k, days, 30*time.Second)
	}
	return days, e
}

type analysisResult struct {
	Plan       *backtestjob.ExecutionPlan
	Adjustment string
	Digest     string
	Amount     bool
	Bars       int
}

func newStageTimer(ctx context.Context, op string) stageTimer {
	return stageTimer{op: op, start: time.Now(), traceID: trace.SpanContextFromContext(ctx).TraceID().String()}
}

type stageTimer struct {
	traceID string
	op      string
	start   time.Time
}

func (t *stageTimer) record(stage string, e error) {
	result := "ok"
	switch {
	case errors.Is(e, context.Canceled):
		result = "canceled"
	case errors.Is(e, context.DeadlineExceeded):
		result = "timeout"
	case e != nil:
		result = "failed"
	}
	log.Printf("forward trace=%s op=%s stage=%s elapsed=%s result=%s", t.traceID, t.op, stage, time.Since(t.start), result)
	t.start = time.Now()
}

// A completed command can be replayed even when dependencies are unavailable.
func (s *Service) replay(ctx context.Context, owner int64, key, digest string) (M, error) {
	var sum string
	var raw []byte
	e := s.DB.QueryRowContext(ctx, "select digest,result from forward_requests where owner_id=$1 and op='create' and token=$2", owner, key).Scan(&sum, &raw)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if sum != digest {
		return nil, issue(46013)
	}
	var out M
	if e = json.Unmarshal(raw, &out); e != nil {
		return nil, e
	}
	return replayAccount(ctx, s.DB, owner, out)
}
