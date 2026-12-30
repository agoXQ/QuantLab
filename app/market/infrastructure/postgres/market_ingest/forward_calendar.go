package marketingest

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

// Publish a validated continuous segment atomically, preserving unchanged revisions.
func (s *Store) SaveForwardCalendar(ctx context.Context, start, end time.Time, days map[string]bool) error {
	if s.source != DailySource || start.After(end) || len(days) == 0 || len(days) > 732 {
		return fmt.Errorf("invalid forward calendar")
	}
	for date := start; !date.After(end); date = date.AddDate(0, 0, 1) {
		if _, ok := days[date.Format(time.DateOnly)]; !ok {
			return fmt.Errorf("calendar missing %s", date.Format(time.DateOnly))
		}
	}
	if len(days) != int(end.Sub(start).Hours()/24)+1 {
		return fmt.Errorf("calendar outside requested range")
	}
	data, err := json.Marshal(days)
	if err != nil {
		return err
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	_, err = s.lock.ExecContext(ctx, `insert into market_ingest.forward_calendar as f(source,exchange,trade_date,is_open,batch)
 select $1,'SSE',key::date,value::boolean,$3 from jsonb_each_text($2::jsonb)
 on conflict(source,exchange,trade_date) do update set is_open=excluded.is_open,batch=excluded.batch,
 fetched_at=clock_timestamp(),revision=f.revision+1 where f.is_open<>excluded.is_open`, s.source, string(data), fmt.Sprintf("%x", sha256.Sum256(data)))
	return err
}
