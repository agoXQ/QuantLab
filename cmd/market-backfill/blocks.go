package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

const industryFields = "l1_code,l1_name,l2_code,l2_name,l3_code,l3_name,ts_code,in_date,out_date,is_new"

func (s source) industryCatalogue(ctx context.Context) ([]map[string]any, error) {
	var all []map[string]any
	seen := make(map[string]string)
	conflicts := make(map[string]bool)
	for _, status := range []string{"Y", "N"} {
		rows, err := s.pages(ctx, "index_member_all", industryFields, map[string]any{"is_new": status}, func(r map[string]any) (string, error) {
			code, _ := r["ts_code"].(string)
			if !fullCode.MatchString(code) || r["is_new"] != status {
				return "", fmt.Errorf("invalid industry member or status")
			}
			for _, prefix := range []string{"l1", "l2", "l3"} {
				id, _ := r[prefix+"_code"].(string)
				name, _ := r[prefix+"_name"].(string)
				if !strings.HasSuffix(id, ".SI") || !fullCode.MatchString(id) || name == "" {
					return "", fmt.Errorf("invalid %s industry identity", prefix)
				}
			}
			in, _ := r["in_date"].(string)
			start, err := time.Parse(marketDate, in)
			if err != nil {
				return "", fmt.Errorf("invalid industry entry date")
			}
			r["in_date"] = start.Format(time.DateOnly)
			out, _ := r["out_date"].(string)
			if out == "" && status == "Y" && (r["out_date"] == nil || r["out_date"] == "") {
				r["out_date"] = nil
			} else {
				end, err := time.Parse(marketDate, out)
				if err != nil || !end.After(start) {
					return "", fmt.Errorf("invalid industry exit date")
				}
				r["out_date"] = end.Format(time.DateOnly)
			}
			key := code + ":" + r["l3_code"].(string) + ":" + in
			if seen[key] != "" && seen[key] != status {
				conflicts[code] = true
			}
			seen[key] = status
			return key, nil
		})
		if err != nil {
			return nil, err
		}
		if status == "Y" && len(rows) == 0 {
			return nil, fmt.Errorf("empty current industry catalogue")
		}
		all = append(all, rows...)
	}
	if len(conflicts) > 0 {
		// Neither snapshot wins when entry dates conflict. Keep the affected
		// security out of this catalogue, including its other intervals.
		clean := all[:0]
		current := 0
		for _, row := range all {
			if conflicts[row["ts_code"].(string)] {
				continue
			}
			clean = append(clean, row)
			if row["is_new"] == "Y" {
				current++
			}
		}
		if current == 0 {
			return nil, fmt.Errorf("no unambiguous current industry entries")
		}
		log.Printf("index_member_all: omitted %d securities with conflicting entry dates", len(conflicts))
		all = clean
	}
	return all, nil
}

var maintainedWeightCodes = map[string]int{
	"000300.SH": 300, "399001.SZ": 500, "399006.SZ": 100, "000688.SH": 50, "899050.BJ": 50,
}

func (s source) weightsIn(ctx context.Context, start, end time.Time) (map[string][]map[string]any, error) {
	const fields = "index_code,con_code,trade_date,weight"
	byDate := make(map[string][]map[string]any)
	from, until := start.Format(marketDate), end.Format(marketDate)
	for _, code := range weightOrder {
		counts := make(map[string]int)
		params := map[string]any{"index_code": code, "start_date": from, "end_date": until}
		rows, err := s.pages(ctx, "index_weight", fields, params, func(r map[string]any) (string, error) {
			member, _ := r["con_code"].(string)
			date, _ := r["trade_date"].(string)
			day, dateErr := time.Parse(marketDate, date)
			weight, ok := r["weight"].(float64)
			if r["index_code"] != code || dateErr != nil || date < from || date > until ||
				!fullCode.MatchString(member) || !ok || weight <= 0 || math.IsInf(weight, 0) || math.IsNaN(weight) {
				return "", fmt.Errorf("invalid index weight for %s", code)
			}
			counts[date]++
			if counts[date] > maintainedWeightCodes[code] {
				return "", fmt.Errorf("too many constituents for %s on %s", code, date)
			}
			r["trade_date"] = day.Format(time.DateOnly)
			r["ts_code"] = code
			return member + ":" + date, nil
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			date := row["trade_date"].(string)
			byDate[date] = append(byDate[date], row)
		}
	}
	return byDate, nil
}

func syncIndexWeights(ctx context.Context, provider source, store *marketingest.Store, start, end, refreshStart time.Time, backfill bool, limit int) error {
	complete, err := store.CompleteDates(ctx, "index_weight_month", start, end)
	if err != nil {
		return err
	}
	for end.After(start) || end.Equal(start) {
		first := time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, time.UTC)
		next := first.AddDate(0, 1, 0)
		last := next.AddDate(0, 0, -1)
		if end.Before(last) {
			last = end
		}
		if !complete[last.Format(time.DateOnly)] || !backfill && !last.Before(refreshStart) {
			from := first
			if from.Before(start) {
				from = start
			}
			rows, err := provider.weightsIn(ctx, from, last)
			if err != nil {
				return err
			}
			if err := store.SaveIndexWeightMonth(ctx, from, last, rows); err != nil {
				return err
			}
			if limit > 0 {
				limit--
				if limit == 0 {
					return nil
				}
			}
		}
		end = first.AddDate(0, 0, -1)
	}
	return nil
}

func syncIndustryCatalogue(ctx context.Context, provider source, store *marketingest.Store) error {
	rows, err := provider.industryCatalogue(ctx)
	if err != nil {
		return err
	}
	return store.SaveIndustryCatalogue(ctx, rows)
}

var weightOrder = []string{"000300.SH", "399001.SZ", "399006.SZ", "000688.SH", "899050.BJ"}

func enableBreadthIndices() {
	for _, code := range []string{"000905.SH", "000852.SH"} {
		if _, exists := maintainedWeightCodes[code]; exists {
			continue
		}
		indexCodes = append(indexCodes, code)
		weightOrder = append(weightOrder, code)
		maintainedWeightCodes[code] = map[string]int{"000905.SH": 500, "000852.SH": 1000}[code]
	}
}
