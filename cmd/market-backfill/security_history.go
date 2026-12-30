package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

var errNameConflict = errors.New("conflicting name versions")

const nameHistoryFields = "ts_code,name,start_date,end_date,ann_date,change_reason"

func (s source) nameHistory(ctx context.Context, from, to time.Time) (map[string][]map[string]any, error) {
	params := map[string]any{"start_date": from.Format(marketDate), "end_date": to.Format(marketDate)}
	records := make(map[string]map[string]any)
	rows, err := s.pages(ctx, "namechange", nameHistoryFields, params, func(row map[string]any) (string, error) {
		code, _ := row["ts_code"].(string)
		name, _ := row["name"].(string)
		if !fullCode.MatchString(code) || strings.TrimSpace(name) == "" {
			return "", fmt.Errorf("namechange has an invalid code or name")
		}
		for _, field := range []string{"start_date", "end_date", "ann_date"} {
			raw, _ := row[field].(string)
			if raw == "" && row[field] != nil && row[field] != "" {
				return "", fmt.Errorf("namechange has invalid %s", field)
			}
			if raw == "" && field != "start_date" {
				row[field] = nil
				continue
			}
			day, err := time.Parse(marketDate, raw)
			if err != nil {
				return "", fmt.Errorf("namechange has invalid %s", field)
			}
			row[field] = day.Format(time.DateOnly)
		}
		start := row["start_date"].(string)
		if end, ok := row["end_date"].(string); ok && end < start {
			return "", fmt.Errorf("namechange end precedes its effective date")
		}
		if ann, ok := row["ann_date"].(string); ok && (ann < from.Format(time.DateOnly) || ann > to.Format(time.DateOnly)) {
			return "", fmt.Errorf("namechange returned an announcement outside its requested range")
		}
		id := fmt.Sprintf("%s/%s/%v", code, start, row["ann_date"])
		if previous, exists := records[id]; exists {
			currentEnd, _ := row["end_date"].(string)
			previousEnd, _ := previous["end_date"].(string)
			if previous["name"] != name || (currentEnd != "" && previousEnd != "" && previousEnd != currentEnd) {
				return "", fmt.Errorf("namechange returned conflicting data for %s: %w", id, errNameConflict)
			}
			if previousEnd == "" && currentEnd != "" {
				previous["end_date"] = currentEnd
			}
			oldReason, _ := previous["change_reason"].(string)
			newReason, _ := row["change_reason"].(string)
			if newReason = strings.TrimSpace(newReason); newReason != "" {
				reasons := strings.FieldsFunc(oldReason, func(r rune) bool { return r == '、' })
				if !slices.Contains(reasons, newReason) {
					reasons = append(reasons, newReason)
					slices.Sort(reasons)
					previous["change_reason"] = strings.Join(reasons, "、")
				}
			}
			return "", errSkipSourceRow
		}
		records[id] = row
		return id, nil
	})
	if err != nil {
		return nil, err
	}
	byAnnouncement := make(map[string][]map[string]any)
	for _, row := range rows {
		// Without an announcement date the response cannot establish historical visibility.
		if ann, ok := row["ann_date"].(string); ok {
			byAnnouncement[ann] = append(byAnnouncement[ann], row)
		}
	}
	return byAnnouncement, nil
}

func syncNameHistory(ctx context.Context, provider source, store *marketingest.Store, start, end, refreshStart time.Time, backfill bool, limit int) error {
	complete, err := store.CompleteDates(ctx, "namechange", start, end)
	if err != nil {
		return err
	}
	var conflicts []error
	for last := end; !last.Before(start); {
		if complete[last.Format(time.DateOnly)] && (backfill || last.Before(refreshStart)) {
			last = last.AddDate(0, 0, -1)
			continue
		}
		first := last
		for days := 1; days < 31 && (limit == 0 || days < limit); days++ {
			prior := first.AddDate(0, 0, -1)
			if prior.Before(start) || (complete[prior.Format(time.DateOnly)] && (backfill || prior.Before(refreshStart))) {
				break
			}
			first = prior
		}
		rows, err := provider.nameHistory(ctx, first, last)
		// Narrow a conflicting range down to one announcement day. Never
		// interpret the failed day as an empty set or split network failures.
		for errors.Is(err, errNameConflict) && first.Before(last) {
			first = first.AddDate(0, 0, (int(last.Sub(first).Hours()/24)+1)/2)
			rows, err = provider.nameHistory(ctx, first, last)
		}
		if errors.Is(err, errNameConflict) {
			if e := store.RecordPending(ctx, "namechange", last, "failed", "conflicting name versions"); e != nil {
				return errors.Join(e, err)
			}
			conflicts = append(conflicts, fmt.Errorf("%s: %w", last.Format(time.DateOnly), err))
			if limit > 0 {
				limit--
				if limit == 0 {
					break
				}
			}
			last = last.AddDate(0, 0, -1)
			continue
		}
		if err != nil {
			if !errors.Is(err, marketingest.ErrBudget) && ctx.Err() == nil {
				err = errors.Join(err, store.RecordPending(ctx, "namechange", last, "failed", "announcement range request or validation failed"))
			}
			return fmt.Errorf("announcements %s to %s: %w", first.Format(time.DateOnly), last.Format(time.DateOnly), err)
		}
		if err := store.SaveNameHistory(ctx, first, last, rows); err != nil {
			if ctx.Err() == nil {
				err = errors.Join(err, store.RecordPending(ctx, "namechange", last, "failed", "announcement range publication failed"))
			}
			return fmt.Errorf("announcements %s to %s: %w", first.Format(time.DateOnly), last.Format(time.DateOnly), err)
		}
		if limit > 0 {
			limit -= int(last.Sub(first)/(24*time.Hour)) + 1
			if limit <= 0 {
				break
			}
		}
		last = first.AddDate(0, 0, -1)
	}
	return errors.Join(conflicts...)
}
