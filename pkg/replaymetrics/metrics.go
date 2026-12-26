// Package replaymetrics provides opt-in, replay-scoped diagnostic counters.
// Observations are attached by test and benchmarking clients only.
package replaymetrics

import (
	"context"
	"maps"
	"sync"
)

type key struct{}
type Counter struct {
	mu     sync.Mutex
	values map[string]int64
}

func Observe(ctx context.Context) (context.Context, *Counter) {
	c := &Counter{values: make(map[string]int64)}
	return context.WithValue(ctx, key{}, c), c
}
func Add(ctx context.Context, name string, delta int64) {
	if ctx == nil {
		return
	}
	if c, ok := ctx.Value(key{}).(*Counter); ok {
		c.mu.Lock()
		c.values[name] += delta
		c.mu.Unlock()
	}
}
func (c *Counter) Snapshot() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.values)
}
