package dataport

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

func (p *RepositoryDataPort) PriceAdjustmentMode() string { return string(p.adjustment) }

type companyPointKey struct{ code, date string }

func (p *RepositoryDataPort) LoadCompanyData(ctx context.Context, asOf time.Time, q domain.CompanyQuery) (*domain.CompanyData, error) {
	_, cutoff := dailyQueryTime(ctx, asOf)
	result := &domain.CompanyData{Reports: make(map[domain.CompanyPoint]string), Factors: make(map[domain.CompanyPoint]float64),
		Calendar: make(map[string][]domain.CompanySession), Events: make(map[string][]domain.DividendRevision), AnchorCutoff: cutoff}
	id := domain.DailySnapshot(ctx)
	if id == "" || id == "0" || p.publishedDB() == nil || len(q.Points) == 0 {
		return result, nil
	}
	frontier, err := market.ResolveSnapshot(ctx, p.publishedDB(), market.DailySource, id)
	if err != nil {
		return nil, err
	}
	symbolSet := make(map[string]bool)
	for _, point := range q.Points {
		symbolSet[point.Code] = true
	}
	symbols := make([]string, 0, len(symbolSet))
	for c := range symbolSet {
		symbols = append(symbols, c)
	}
	vendor, aliases, err := p.blockCodes(ctx, symbols)
	if err != nil {
		return nil, err
	}
	result.Aliases = aliases
	pointKeys := make(map[companyPointKey][]domain.CompanyPoint)
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	endDate := cutoff.In(shanghai).Format(time.DateOnly)
	startDate := endDate
	type request struct {
		point market.BlockPoint
		code  string
	}
	var data []request
	for _, key := range q.Points {
		code := strings.ToUpper(key.Code)
		if alias := aliases[code]; alias != "" {
			code = alias
		}
		if !isSecuritySymbol(code) || !strings.Contains(code, ".") {
			continue
		}
		date, visible := endDate, cutoff
		if !key.Day.IsZero() {
			date = key.Day.In(shanghai).Format(time.DateOnly)
			if date > endDate {
				continue
			}
			if date < endDate {
				y, m, d := key.Day.In(shanghai).Date()
				visible = market.VisibilityCutoff(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
			}
		}
		if date < startDate {
			startDate = date
		}
		pair := companyPointKey{code, date}
		if len(pointKeys[pair]) == 0 {
			data = append(data, request{market.BlockPoint{Date: date, Cutoff: visible}, code})
		}
		pointKeys[pair] = append(pointKeys[pair], key)
	}
	if q.Reports || q.Factors {
		const batchSize = 1024
		for i := 0; i < len(data); i += batchSize {
			group := data[i:min(i+batchSize, len(data))]
			points := make([]market.BlockPoint, len(group))
			codes := make([]string, len(group))
			for j, item := range group {
				points[j], codes[j] = item.point, item.code
			}
			observations, err := market.CompanyPoints(ctx, p.publishedDB(), frontier, points, codes, q.Reports, q.Factors)
			if err != nil {
				return nil, err
			}
			for _, item := range observations {
				keys := pointKeys[companyPointKey{item.Code, item.Date}]
				if item.Dataset == "adj_factor" {
					var payload struct {
						Factor float64 `json:"adj_factor"`
					}
					if err := json.Unmarshal(item.Payload, &payload); err != nil {
						return nil, err
					}
					if payload.Factor > 0 && !math.IsInf(payload.Factor, 0) {
						for _, key := range keys {
							result.Factors[key] = payload.Factor
						}
					}
				} else {
					display, err := MainBusinessDisplay(item.Payload)
					if err != nil {
						return nil, err
					}
					if display != "" {
						for _, key := range keys {
							result.Reports[key] = display
						}
					}
				}
			}
		}
	}
	if q.Events && len(vendor) > 0 {
		load := market.CompanyEventWindow
		if q.MergedEvents {
			load = market.MergedEventWindow
		}
		events, err := load(ctx, p.publishedDB(), frontier, startDate, endDate, cutoff, vendor, q.IncludeEarlierEvents)
		if err != nil {
			return nil, err
		}
		if err := readCompanyEvents(result, events); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// MainBusinessDisplay uses the same segment priority for direct and research replays.
func MainBusinessDisplay(raw []byte) (string, error) {
	var payload struct {
		Segments []struct {
			Name string `json:"bz_item"`
			Kind string `json:"segment_type"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	for _, kind := range []string{"I", "P", "D"} {
		set := make(map[string]bool)
		for _, row := range payload.Segments {
			if row.Kind == kind && row.Name != "" {
				set[row.Name] = true
			}
		}
		if len(set) > 0 {
			names := make([]string, 0, len(set))
			for name := range set {
				names = append(names, name)
			}
			sort.Strings(names)
			return strings.Join(names, "、"), nil
		}
	}
	return "", nil
}

func readCompanyEvents(out *domain.CompanyData, observations []market.CompanyEventObservation) error {
	lastIDs := make(map[string]int64)
	for _, row := range observations {
		if row.Dataset == "trade_cal" {
			var cal struct {
				Open bool `json:"is_open"`
			}
			if len(row.Payload) > 0 {
				if err := json.Unmarshal(row.Payload, &cal); err != nil {
					return err
				}
			}
			out.Calendar[row.Date] = append(out.Calendar[row.Date], domain.CompanySession{
				VisibleAt: row.VisibleAt, Open: cal.Open, Withdrawn: row.Withdrawn})
			continue
		}
		if out.EventStart == "" || row.Date < out.EventStart {
			out.EventStart = row.Date
		}
		revisions := out.Events[row.Date]
		if len(revisions) == 0 || lastIDs[row.Date] != row.Revision {
			revisions = append(revisions, domain.DividendRevision{VisibleAt: row.VisibleAt, Withdrawn: row.Withdrawn, Entitlements: make(map[string]domain.Dividend)})
			lastIDs[row.Date] = row.Revision
			out.Events[row.Date] = revisions
		}
		if len(row.Payload) == 0 {
			continue
		}
		var item struct {
			Unresolved   bool    `json:"unresolved"`
			Announcement string  `json:"imp_ann_date"`
			Stock        float64 `json:"stock_per_share"`
			Cash         float64 `json:"cash_per_share"`
		}
		if err := json.Unmarshal(row.Payload, &item); err != nil {
			return err
		}
		rev := revisions[len(revisions)-1]
		if row.Dataset == "dividend_v2" {
			_, dup := rev.Entitlements[row.Code]
			if item.Unresolved || dup || item.Announcement == "" {
				rev.Entitlements[row.Code] = domain.Dividend{Unresolved: true}
				continue
			}
		}
		if item.Announcement != "" {
			ann, err := time.Parse(time.DateOnly, item.Announcement)
			if err != nil || ann.Format(time.DateOnly) > row.Date {
				rev.Withdrawn = true
				revisions[len(revisions)-1] = rev
				continue
			}
		}
		prev := rev.Entitlements[row.Code]
		rev.Entitlements[row.Code] = domain.Dividend{Stock: prev.Stock + item.Stock, Cash: prev.Cash + item.Cash}
	}
	return nil
}
