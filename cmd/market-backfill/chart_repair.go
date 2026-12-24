package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

func auditChartDays(ctx context.Context, s *marketingest.Store, api string, start, end time.Time, out io.Writer) error {
	enc := json.NewEncoder(out)
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		open, err := s.ChartSession(ctx, day)
		if err != nil {
			return err
		}
		if !open {
			continue
		}
		a, e := s.AuditChartDay(ctx, api, day)
		if e != nil {
			return fmt.Errorf("resume audit at %s: %w", day.Format(time.DateOnly), e)
		}
		if e = enc.Encode(a); e != nil {
			return e
		}
	}
	return nil
}

func repairChartDay(ctx context.Context, provider source, s *marketingest.Store, api string, day time.Time, expected int64) error {
	open, err := s.ChartSession(ctx, day)
	if err != nil {
		return err
	}
	if !open {
		return fmt.Errorf("closed session %s", day.Format(time.DateOnly))
	}
	a, err := s.AuditChartDay(ctx, api, day)
	if err != nil {
		return err
	}
	if a.Revision != expected {
		return fmt.Errorf("%s %s revision changed to %d; audit again", api, a.Date, a.Revision)
	}
	if a.Gap == "" {
		log.Printf("already complete %+v", a)
		return nil
	}
	if err = syncDays(ctx, provider, s, api, []time.Time{day}, true); err != nil {
		return fmt.Errorf("pending %+v: %w", a, err)
	}
	result, err := s.AuditChartDay(ctx, api, day)
	if err != nil {
		return err
	}
	if result.Gap != "" || result.Revision == expected {
		return fmt.Errorf("unresolved %+v", result)
	}
	log.Printf("verified %+v previous=%d", result, expected)
	return nil
}
