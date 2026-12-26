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

// Enabled lets hot paths omit diagnostic work outside a measured replay.
func Enabled(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	_, ok := ctx.Value(key{}).(*Counter)
	return ok
}

// Max records a high-water mark rather than adding successive observations.
func Max(ctx context.Context, name string, value int64) {
	if ctx == nil {
		return
	}
	if c, ok := ctx.Value(key{}).(*Counter); ok {
		c.mu.Lock()
		c.values[name] = max(value, c.values[name])
		c.mu.Unlock()
	}
}

// Without disables individual optimizations in a local comparison run.
// The values are never read from RPC metadata or product configuration.
type disabledKey string

func Without(ctx context.Context, features ...string) context.Context {
	for _, name := range features {
		ctx = context.WithValue(ctx, disabledKey(name), true)
	}
	return ctx
}

func Disabled(ctx context.Context, feature string) bool {
	return ctx != nil && ctx.Value(disabledKey(feature)) == true
}
