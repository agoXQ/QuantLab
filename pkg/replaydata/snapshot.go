// Package replaydata contains only server-provided, versioned daily evidence.
// Reference keys include the asset class to prevent bare ticker collisions.
package replaydata

import (
	"context"
	"sync"
	"time"

	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
)

// Observation holds only the requested, visible fields. Keys are exchange-local dates.
type Observation struct {
	Values    map[string]float64 `json:"values,omitempty"`
	Revisions map[string]int64   `json:"revisions,omitempty"`
	Industry  string             `json:"industry,omitempty"`
	Level1    string             `json:"level1,omitempty"`
	Level3    string             `json:"level3,omitempty"`
}
type CrossBar struct {
	Day                                    string
	Open, High, Low, Close, Volume, Amount float64
}
type VerifiedPrefix struct {
	Source string
	Stamp  string
	Bars   []CrossBar
}
type Distributions struct {
	Calendar     map[string][]domain.CompanySession
	Events       map[string][]domain.DividendRevision
	AnchorCutoff time.Time
	EventStart   string
	Aliases      map[string]string
}

const FixedAccountMode = "fixed_current_v1"
const FixedAccountWarning = "全期使用提交时的个人配置，可能引入选样偏差，不能证明当时已持有或已关注。"

type Extended struct {
	AccountMode    string `json:"account_mode,omitempty"`
	CrossFields    map[string]map[string]map[string]float64
	Blocks         map[string]*domain.BlockDay
	Names, Reports map[string]map[string]string
	Events         *Distributions
	Owner, Grant   int64
	Aliases        map[string]string
}
type DisclosureProof struct {
	Dataset, Symbol, Period, Published, Decision, Fingerprint string
	Revision, CalendarRevision                                int64
	Observed, Visible                                         time.Time
}

type Snapshot struct {
	Disclosures []DisclosureProof         `json:"disclosures,omitempty"`
	Extended    *Extended                 `json:"extended,omitempty"`
	HistoryEnd  map[string]string         `json:"history_end,omitempty"`
	Prefix      map[string]VerifiedPrefix `json:"prefix,omitempty"`

	Cross      map[string][]CrossBar              `json:"cross,omitempty"`
	Daily      map[string]map[string]*Observation `json:"daily,omitempty"`
	Market     map[string]map[string]float64      `json:"market,omitempty"`
	Identity   map[string]int64                   `json:"identity,omitempty"`
	Indicators map[string]string                  `json:"indicators,omitempty"`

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
	if len(data.HistoryStart) > 0 || data.Extended != nil && data.Extended.AccountMode == FixedAccountMode {
		ctx = context.WithValue(ctx, attemptKey{}, new(sync.Map))
	}
	return context.WithValue(ctx, key{}, data)
}
func Get(ctx context.Context) *Snapshot { v, _ := ctx.Value(key{}).(*Snapshot); return v }

// Attempt-local evaluation scratch space is never serialized with the evidence.
type attemptKey struct{}
type ruleKey struct{}

func WithRule(ctx context.Context, text string) context.Context {
	if ctx.Value(attemptKey{}) == nil && Filters(ctx) == nil {
		return ctx
	}
	return context.WithValue(ctx, ruleKey{}, text)
}
func Attempt(ctx context.Context) (*sync.Map, string) {
	cache, _ := ctx.Value(attemptKey{}).(*sync.Map)
	rule, _ := ctx.Value(ruleKey{}).(string)
	return cache, rule
}
