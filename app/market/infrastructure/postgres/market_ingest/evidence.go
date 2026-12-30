package marketingest

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// DecisionCutoff keeps explicit midnight distinct from a civil date.
func DecisionCutoff(day time.Time, exact *time.Time, index bool) time.Time {
	y, m, d := day.Date()
	limit := VisibilityCutoff(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
	if index {
		limit = time.Date(y, m, d, 7, 0, 0, 0, time.UTC)
	}
	if exact != nil && exact.Before(limit) {
		return *exact
	}
	return limit
}

// No row of a full publication can be consumed before the last proven row.
func batchVisibility(rows []time.Time) *time.Time {
	var last time.Time
	for _, at := range rows {
		if at.IsZero() {
			return nil
		}
		if at.After(last) {
			last = at
		}
	}
	if last.IsZero() {
		return nil
	}
	last = last.UTC().Truncate(time.Microsecond)
	return &last
}

// Only the paginated company adapter binds actual disclosure and original
// segments. A notice date alone (including imp_ann_date) cannot prove a version.
func originalDisclosure(source, dataset string, day time.Time, rows []map[string]any) *time.Time {
	if source != DailySource || !companyDataset.MatchString(dataset) || len(rows) != 1 {
		return nil
	}
	var x struct {
		Code     string   `json:"ts_code"`
		Complete []string `json:"complete_segments"`
		Original string   `json:"original_sha256"`
		Actual   string   `json:"actual_date"`
		Ann      string   `json:"ann_date"`
		Segments []struct {
			Code   string `json:"ts_code"`
			Period string `json:"end_date"`
			Flag   string `json:"update_flag"`
			Kind   string `json:"segment_type"`
			Item   string `json:"bz_item"`
		} `json:"segments"`
	}
	raw, err := json.Marshal(rows[0])
	if err != nil || json.Unmarshal(raw, &x) != nil || dataset != "fina_mainbz/"+x.Code || len(x.Segments) == 0 {
		return nil
	}
	// The calendar proves a date, not the version of a downloaded segment.
	digest, e := hex.DecodeString(x.Original)
	if e != nil || len(digest) != 32 || !slices.Equal(x.Complete, []string{"I", "P", "D"}) {
		return nil
	}
	date, err := time.Parse(time.DateOnly, x.Actual)
	if err != nil || x.Actual <= day.Format(time.DateOnly) {
		return nil
	}
	if x.Ann != "" {
		if _, err := time.Parse(time.DateOnly, x.Ann); err != nil || x.Ann > x.Actual {
			return nil
		}
	}
	for _, seg := range x.Segments {
		if seg.Code != x.Code || seg.Period != day.Format("20060102") || seg.Flag != "0" || seg.Item == "" || (seg.Kind != "I" && seg.Kind != "P" && seg.Kind != "D") {
			return nil
		}
	}
	return batchVisibility([]time.Time{VisibilityCutoff(date)})
}

// SaveDisclosure is for complete, validated responses. Later versions without
// their own independent publication evidence always use the database clock.
func (s *Store) SaveDisclosure(ctx context.Context, dataset string, day time.Time, rows []map[string]any) error {
	if !companyDataset.MatchString(dataset) || len(rows) != 1 {
		return errors.New("incomplete disclosure")
	}
	if at := originalDisclosure(s.source, dataset, day, rows); at != nil {
		var exists bool
		if err := s.lock.QueryRowContext(ctx, `select exists(select from market_ingest.daily_revision where source=$1 and dataset=$2 and trade_date=$3)`, s.source, dataset, day.Format(time.DateOnly)).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return s.SaveWithVisibility(ctx, dataset, day, *at, rows)
		}
	}
	return s.Save(ctx, dataset, day, rows)
}

// RecheckDisclosures reuses only intact, never superseded original batches.
// The store holds the ingestion writer lock. A restart skips completed keys.
func (s *Store) RecheckDisclosures(ctx context.Context, dataset string, start, end time.Time) (int, error) {
	if !companyDataset.MatchString(dataset) || start.IsZero() || end.Before(start) {
		return 0, errors.New("invalid disclosure range")
	}
	rows, err := s.lock.QueryContext(ctx, `select r.dataset,r.trade_date,r.visible_at,r.fingerprint,jsonb_agg(o.payload order by o.ordinal)
 from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id
 where r.source=$1 and r.dataset=$3 and r.trade_date between $4 and $5 and r.revision_scope='full' and not r.withdrawn
 and r.field_version=$2 and r.row_count=1 and not exists(select from market_ingest.daily_revision h
 where h.source=r.source and h.dataset=r.dataset and h.trade_date=r.trade_date and h.id<>r.id)
 group by r.id having count(*)=1 order by r.id`, s.source, fieldVersion(dataset), dataset, start.Format(time.DateOnly), end.Format(time.DateOnly))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type candidate struct {
		dataset string
		day, at time.Time
		data    []map[string]any
	}
	var pending []candidate
	for rows.Next() {
		var c candidate
		var current time.Time
		var fingerprint string
		var raw []byte
		if err := rows.Scan(&c.dataset, &c.day, &current, &fingerprint, &raw); err != nil {
			return 0, err
		}
		if !MatchesRevision(raw, fingerprint) || json.Unmarshal(raw, &c.data) != nil {
			return 0, errors.New("disclosure fingerprint mismatch")
		}
		if at := originalDisclosure(s.source, c.dataset, c.day, c.data); at != nil && at.Before(current) {
			c.at = *at
			pending = append(pending, c)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for i, c := range pending {
		if err := s.SaveWithVisibility(ctx, c.dataset, c.day, c.at, c.data); err != nil {
			return i, err
		}
	}
	return len(pending), nil
}
