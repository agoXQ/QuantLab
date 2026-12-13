package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

func showCoverage(datasetArg, startArg, endArg, asOfArg, snapshotArg, afterArg string, limit int, now time.Time) error {
	datasets, err := parseDatasets(datasetArg)
	if err != nil {
		return err
	}
	if startArg == "" {
		startArg = defaultBackfillStart
	}
	start, err := time.Parse(time.DateOnly, startArg)
	if err != nil {
		return err
	}
	end, err := time.Parse(time.DateOnly, endArg)
	if err != nil {
		return err
	}
	if end.Before(start) || limit < 1 || limit > 1000 {
		return errors.New("invalid coverage range or limit")
	}
	var after time.Time
	if afterArg != "" {
		after, err = time.Parse(time.DateOnly, afterArg)
		if err != nil {
			return err
		}
	}
	asOf := now
	if asOfArg != "" {
		asOf, err = time.Parse(time.RFC3339, asOfArg)
		if err != nil {
			asOf, err = time.Parse(time.DateOnly, asOfArg)
			if err != nil {
				return errors.New("invalid coverage visibility cutoff")
			}
			asOf = marketingest.VisibilityCutoff(asOf)
		}
	}
	dsn := os.Getenv("MARKET_SYNC_DSN")
	if dsn == "" {
		return errors.New("MARKET_SYNC_DSN is required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("invalid market database connection")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const source = marketingest.DailySource
	snapshot, err := marketingest.ResolveSnapshot(ctx, db, source, snapshotArg)
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	for _, dataset := range datasets {
		if referenceFields[dataset] != "" && dataset != "stock_basic" {
			continue
		}
		days, err := marketingest.Coverage(ctx, db, marketingest.CoverageQuery{
			Source: source, Dataset: dataset, Start: start, End: end, AsOf: asOf, Snapshot: snapshot, After: after, Limit: limit,
		})
		if err != nil {
			return err
		}
		page := struct {
			Source   string                     `json:"source"`
			Dataset  string                     `json:"dataset"`
			Snapshot string                     `json:"daily_snapshot_id"`
			Start    string                     `json:"start_date"`
			End      string                     `json:"end_date"`
			After    string                     `json:"next_after,omitempty"`
			Days     []marketingest.CoverageDay `json:"days"`
		}{Source: source, Dataset: dataset, Snapshot: strconv.FormatInt(snapshot, 10), Start: startArg, End: endArg, Days: days}
		if len(days) == limit {
			page.After = days[len(days)-1].Date
		}
		if err := out.Encode(page); err != nil {
			return err
		}
	}
	return nil
}
