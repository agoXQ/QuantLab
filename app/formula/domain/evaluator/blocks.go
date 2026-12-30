package evaluator

import (
	"context"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

type BlockQuery struct {
	Days         []time.Time
	Codes        []string
	Datasets     []string
	Limits       bool
	Previous     bool
	Widths       bool
	AllMembers   bool
	MemberLabels []string
}

// BlockDay keeps source-qualified identities and only the requested matches.
// A published dataset header is separate from its (possibly empty) data.
type BlockDay struct {
	BoundLabels map[string]string `json:",omitempty"`
	Published   map[string]bool
	Blocks      map[string]BlockMembership
	Industries  map[string]IndustryMembership
	Quotes      map[string]map[string]float64
	Width       map[string]map[string]float64
	Total       map[string]float64
	PreviousUp  *float64
	Securities  map[string]bool
	Aliases     map[string]string
}

type BlockMembership struct {
	Name, Kind string
	Count      int
	Complete   bool
	Matching   map[string]bool
}

type IndustryMembership struct {
	Codes, Names [3]string
}

type BlockDataPort interface {
	LoadBlockDays(ctx context.Context, asOf time.Time, query BlockQuery) (map[time.Time]*BlockDay, error)
}

// BlockBarDatesPort supplies a date axis for board and index charts when the
// canonical equity K-line repository has no series for the instrument.
type BlockBarDatesPort interface {
	LoadBlockBarDates(ctx context.Context, req BarsRequest) (map[string][]series.Bar, error)
}
