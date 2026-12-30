package main

import (
	"context"
	"fmt"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"log"
	"time"
)

func (s source) schedule(ctx context.Context, store *ingest.Store, now time.Time) error {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	limit := time.Date(start.Year()+2, 1, 1, 0, 0, 0, 0, time.UTC)
	total := 0
	for from := start; from.Before(limit); {
		end := time.Date(from.Year(), from.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		days, err := s.calendarSegment(ctx, from, end, true)
		if err != nil {
			return fmt.Errorf("trade_cal coverage through %s, open=%d, first unverified=%s: %w", from.AddDate(0, 0, -1).Format(time.DateOnly), total, from.Format(time.DateOnly), err)
		}
		segment := map[string]bool{}
		for d := from; !d.After(end); d = d.AddDate(0, 0, 1) {
			segment[d.Format(time.DateOnly)] = false
		}
		for _, d := range days {
			segment[d.Format(time.DateOnly)] = true
		}
		if err := store.SaveForwardCalendar(ctx, from, end, segment); err != nil {
			return err
		}
		total += len(days)
		from = end.AddDate(0, 0, 1)
	}
	log.Printf("trade_cal coverage through %s, open=%d", limit.AddDate(0, 0, -1).Format(time.DateOnly), total)
	if total < 3 {
		return fmt.Errorf("insufficient calendar coverage: open=%d next=%s", total, limit.Format(time.DateOnly))
	}
	return nil
}
