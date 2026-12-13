package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

const disclosureFields = "ts_code,end_date,ann_date,actual_date"
const segmentFields = "ts_code,end_date,bz_item,bz_sales,bz_profit,bz_cost,curr_type,update_flag"

var companyReportDataset = regexp.MustCompile(`^fina_mainbz/[0-9]{6}\.(SH|SZ|BJ)$`)

type actualDisclosure struct {
	Period, Actual, LatestAnnouncement time.Time
}

func (s source) disclosures(ctx context.Context, code string, first, last time.Time) ([]actualDisclosure, error) {
	rows, err := s.pages(ctx, "disclosure_date", disclosureFields, map[string]any{"ts_code": code}, func(row map[string]any) (string, error) {
		period, err := companyDate(row["end_date"], false)
		if err != nil || row["ts_code"] != code || !isQuarterEnd(period) {
			return "", fmt.Errorf("invalid disclosure report period or security")
		}
		if period.Before(first) || period.After(last) {
			return "", errSkipSourceRow
		}
		actual, err := companyDate(row["actual_date"], true)
		if err != nil || (!actual.IsZero() && !actual.After(period)) {
			return "", fmt.Errorf("invalid actual disclosure date for %s", code)
		}
		if _, err := companyDate(row["ann_date"], true); err != nil {
			return "", fmt.Errorf("invalid latest disclosure notice date for %s", code)
		}
		return period.Format(time.DateOnly), nil
	})
	if err != nil {
		return nil, err
	}
	var periods []actualDisclosure
	for _, row := range rows {
		period, _ := companyDate(row["end_date"], false)
		actual, _ := companyDate(row["actual_date"], true)
		latest, _ := companyDate(row["ann_date"], true)
		periods = append(periods, actualDisclosure{period, actual, latest})
	}
	sort.Slice(periods, func(i, j int) bool { return periods[i].Period.After(periods[j].Period) })
	return periods, nil
}

func isQuarterEnd(day time.Time) bool {
	return day.Month()%3 == 0 && day.AddDate(0, 0, 1).Month() != day.Month()
}

func companyDate(raw any, optional bool) (time.Time, error) {
	text, ok := raw.(string)
	if optional && (raw == nil || ok && text == "") {
		return time.Time{}, nil
	}
	return time.Parse(marketDate, text)
}

func (s source) companySegments(ctx context.Context, code string, disclosure actualDisclosure) ([]map[string]any, error) {
	var segments []map[string]any
	for _, typ := range []string{"I", "P", "D"} {
		rows, err := s.pages(ctx, "fina_mainbz", segmentFields,
			map[string]any{"ts_code": code, "period": disclosure.Period.Format(marketDate), "type": typ},
			func(row map[string]any) (string, error) {
				name, _ := row["bz_item"].(string)
				name = strings.TrimSpace(name)
				if name == "" || row["ts_code"] != code || row["end_date"] != disclosure.Period.Format(marketDate) {
					return "", fmt.Errorf("invalid business segment for %s", code)
				}
				for _, key := range []string{"bz_sales", "bz_profit", "bz_cost"} {
					if _, err := nullableNumber(row[key]); err != nil {
						return "", fmt.Errorf("invalid %s for %s", key, code)
					}
				}
				currency, _ := row["curr_type"].(string)
				row["bz_item"], row["segment_type"] = name, typ
				return name + "\x1f" + currency, nil
			})
		if err != nil {
			return nil, err
		}
		segments = append(segments, rows...)
	}
	return segments, nil
}

func nullableNumber(raw any) (float64, error) {
	if raw == nil || raw == "" {
		return 0, nil
	}
	if v, ok := raw.(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		return v, nil
	}
	return 0, errors.New("invalid number")
}

func (s source) exDividends(ctx context.Context, day time.Time) ([]map[string]any, error) {
	const fields = "ts_code,end_date,div_proc,stk_div,stk_bo_rate,stk_co_rate,cash_div,cash_div_tax,record_date,ex_date,imp_ann_date"
	date := day.Format(marketDate)
	events := make(map[string]map[string]any)
	return s.pages(ctx, "dividend", fields, map[string]any{"ex_date": date}, func(row map[string]any) (string, error) {
		status, ok := row["div_proc"].(string)
		if !ok || strings.TrimSpace(status) == "" {
			return "", fmt.Errorf("missing dividend status on %s", date)
		}
		if status != "实施" {
			return "", errSkipSourceRow
		}
		code, _ := row["ts_code"].(string)
		if !companyReportDataset.MatchString("fina_mainbz/"+code) || row["ex_date"] != date {
			return "", fmt.Errorf("invalid implemented dividend on %s", date)
		}
		// B-share record dates follow a different market calendar.
		if strings.HasPrefix(code, "200") && strings.HasSuffix(code, ".SZ") ||
			strings.HasPrefix(code, "900") && strings.HasSuffix(code, ".SH") {
			return "", errSkipSourceRow
		}
		for _, field := range []string{"end_date", "record_date", "imp_ann_date"} {
			raw := row[field]
			value, err := companyDate(raw, field == "imp_ann_date")
			if err != nil || (!value.IsZero() && value.After(day)) {
				return "", fmt.Errorf("invalid %s for dividend %s", field, code)
			}
			if !value.IsZero() {
				row[field] = value.Format(time.DateOnly)
			}
		}
		stock, err := nullableNumber(row["stk_div"])
		if err != nil || stock < 0 {
			return "", fmt.Errorf("invalid stock dividend for %s", code)
		}
		bonus, bonusErr := nullableNumber(row["stk_bo_rate"])
		transfer, transErr := nullableNumber(row["stk_co_rate"])
		cash, cashErr := nullableNumber(row["cash_div_tax"])
		netCash, netErr := nullableNumber(row["cash_div"])
		if netErr != nil || netCash < 0 || (cash == 0 && netCash > 0) {
			return "", fmt.Errorf("missing or invalid pretax dividend for %s", code)
		}
		if bonusErr != nil || transErr != nil || cashErr != nil || bonus < 0 || transfer < 0 || cash < 0 {
			return "", fmt.Errorf("invalid entitlement for %s", code)
		}
		if row["stk_div"] == nil || row["stk_div"] == "" {
			stock = bonus + transfer
		}
		if stock == 0 && cash == 0 {
			return "", fmt.Errorf("implemented distribution contains no known entitlement for %s", code)
		}
		row["stock_per_share"], row["cash_per_share"] = stock, cash
		id := fmt.Sprintf("%s/%s/%s", code, row["end_date"], row["record_date"])
		if previous, exists := events[id]; exists {
			if previous["stock_per_share"] != stock || previous["cash_per_share"] != cash {
				return "", fmt.Errorf("conflicting implemented dividend for %s on %s", code, date)
			}
			// Equivalent vendor rows can carry different implementation notice dates.
			oldDate, _ := previous["imp_ann_date"].(string)
			newDate, _ := row["imp_ann_date"].(string)
			if newDate != "" && (oldDate == "" || newDate < oldDate) {
				previous["imp_ann_date"] = newDate
			}
			return "", errSkipSourceRow
		}
		events[id] = row
		return id, nil
	})
}

func syncCompanyReports(ctx context.Context, provider source, store *marketingest.Store, dataset string, start, end time.Time, backfill bool, limit int) error {
	if !provider.periodsFrom.IsZero() && provider.periodsFrom.Before(start) {
		start = provider.periodsFrom
	}
	code := strings.TrimPrefix(dataset, "fina_mainbz/")
	disclosures, err := provider.disclosures(ctx, code, start, end)
	if err != nil {
		return err
	}
	complete, err := store.CompleteDates(ctx, dataset, start, end)
	if err != nil {
		return err
	}
	eligible := 0
	for _, item := range disclosures {
		day := item.Period.Format(time.DateOnly)
		if item.Actual.IsZero() || item.Actual.After(end) {
			if !complete[day] {
				if err := store.RecordPending(ctx, dataset, item.Period, "partial", "actual disclosure unavailable at requested date"); err != nil {
					return err
				}
			}
			continue
		}
		eligible++
		if complete[day] && (backfill || eligible > 2) {
			continue
		}
		segments, err := provider.companySegments(ctx, code, item)
		if err == nil && len(segments) == 0 {
			err = store.RecordPending(ctx, dataset, item.Period, "empty", "actual disclosure has no business segments")
		} else if err == nil {
			row := map[string]any{"ts_code": code, "actual_date": item.Actual.Format(time.DateOnly), "segments": segments}
			if !item.LatestAnnouncement.IsZero() {
				row["ann_date"] = item.LatestAnnouncement.Format(time.DateOnly)
			}
			err = store.Save(ctx, dataset, item.Period, []map[string]any{row})
		}
		if err != nil {
			if !errors.Is(err, marketingest.ErrBudget) && ctx.Err() == nil {
				err = errors.Join(err, store.RecordPending(ctx, dataset, item.Period, "failed", "business segment request or publication failed"))
			}
			return err
		}
		if limit > 0 {
			limit--
			if limit == 0 {
				break
			}
		}
	}
	return nil
}
