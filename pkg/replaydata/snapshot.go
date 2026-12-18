// Package replaydata contains only server-provided, versioned daily evidence.
// Reference keys include the asset class to prevent bare ticker collisions.
package replaydata

import (
	"context"
	"sync"
)

type Snapshot struct {
	IndexEvidence map[string]map[string]int64   `json:"index_evidence,omitempty"`
	Adjustment    string                        `json:"adjustment,omitempty"`
	Factors       map[string]map[string]float64 `json:"factors,omitempty"`
	Exclusions    map[string]map[string]string  `json:"exclusions,omitempty"`
	Warmup        int                           `json:"warmup,omitempty"`
	Version       string                        `json:"version"`
	HistoryStart  map[string]string             `json:"history_start,omitempty"`
	References    map[string]map[string]float64 `json:"references,omitempty"`
}
type key struct{}

func With(ctx context.Context, data *Snapshot) context.Context {
	if data == nil {
		return ctx
	}
	if len(data.HistoryStart) > 0 {
		ctx = context.WithValue(ctx, attemptKey{}, new(sync.Map))
	}
	return context.WithValue(ctx, key{}, data)
}
func Get(ctx context.Context) *Snapshot { v, _ := ctx.Value(key{}).(*Snapshot); return v }

// Attempt-local evaluation scratch space is never serialized with the evidence.
type attemptKey struct{}
type ruleKey struct{}

func WithRule(ctx context.Context, text string) context.Context {
	if ctx.Value(attemptKey{}) == nil {
		return ctx
	}
	return context.WithValue(ctx, ruleKey{}, text)
}
func Attempt(ctx context.Context) (*sync.Map, string) {
	cache, _ := ctx.Value(attemptKey{}).(*sync.Map)
	rule, _ := ctx.Value(ruleKey{}).(string)
	return cache, rule
}
