package evaluator

import (
	"context"
	"time"
)

type CompanyPoint struct {
	Code string
	Day  time.Time
}

type CompanyQuery struct {
	MergedEvents             bool
	Points                   []CompanyPoint
	Reports, Events, Factors bool
	IncludeEarlierEvents     bool
}

type CompanyData struct {
	Reports      map[CompanyPoint]string
	Factors      map[CompanyPoint]float64
	Calendar     map[string][]CompanySession
	Events       map[string][]DividendRevision
	Aliases      map[string]string
	AnchorCutoff time.Time
	EventStart   string
}

type DividendRevision struct {
	VisibleAt    time.Time
	Withdrawn    bool
	Entitlements map[string]Dividend
}

type Dividend struct {
	Unresolved  bool `json:",omitempty"`
	Stock, Cash float64
}

type CompanyDataPort interface {
	LoadCompanyData(ctx context.Context, asOf time.Time, query CompanyQuery) (*CompanyData, error)
}

type AdjustmentModePort interface {
	PriceAdjustmentMode() string
}

type CompanySession struct {
	VisibleAt       time.Time
	Open, Withdrawn bool
}
