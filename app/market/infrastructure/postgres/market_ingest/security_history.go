package marketingest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// SaveNameHistory publishes a successfully paginated announcement range in one
// transaction. Initial nonempty batches have date-level announcement evidence;
// a correction to any already observed date is visible from its observation.
func (s *Store) SaveNameHistory(ctx context.Context, from, to time.Time, byAnnouncement map[string][]map[string]any) error {
	if from.IsZero() || to.Before(from) || to.After(from.AddDate(0, 0, 30)) {
		return errors.New("invalid namechange announcement range")
	}
	for date, rows := range byAnnouncement {
		if day, err := time.Parse(time.DateOnly, date); err != nil || day.Before(from) || day.After(to) {
			return errors.New("namechange announcement outside requested range")
		}
		for _, row := range rows {
			if row["ann_date"] != date {
				return errors.New("namechange row has inconsistent announcement date")
			}
		}
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.lock.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const dataset = "namechange"
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		rows := byAnnouncement[date]
		var initial bool
		var observed time.Time
		err := tx.QueryRowContext(ctx, `
			SELECT NOT EXISTS(SELECT 1 FROM market_ingest.daily_revision WHERE source=$1 AND dataset=$2 AND trade_date=$3),
			       clock_timestamp()`, s.source, dataset, date).Scan(&initial, &observed)
		if err != nil {
			return err
		}
		var visible *time.Time
		if initial && len(rows) > 0 {
			if end := VisibilityCutoff(day); !end.After(observed) {
				visible = &end
			}
		}
		if err := publishDailyRevision(ctx, tx, s.source, dataset, day, visible, rows, false); err != nil {
			return fmt.Errorf("publish namechange %s: %w", date, err)
		}
		if _, err := tx.ExecContext(ctx, recordBatch, s.source, dataset, day, "complete", len(rows), "", fieldVersion(dataset)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type SecurityNameQuery struct {
	Code, Date string
	Cutoff     time.Time
}

// SecurityNames resolves each point against the visible revisions of the
// announcement partitions. A newer replacement can remove a previous event.
// A visible catalogue can attest a listed name only on its snapshot day.
// The listing interval below independently excludes pre-IPO and delisted names.
func SecurityNames(ctx context.Context, db ObservationReader, source string, snapshot int64, queries []SecurityNameQuery) (map[int]string, error) {
	codes := make([]string, len(queries))
	dates := make([]string, len(queries))
	cutoffs := make([]time.Time, len(queries))
	for i, q := range queries {
		codes[i], dates[i], cutoffs[i] = q.Code, q.Date, q.Cutoff
	}
	rows, err := db.QueryContext(ctx, `
		WITH points AS MATERIALIZED (
		  SELECT * FROM unnest($3::text[],$4::date[],$5::timestamptz[]) WITH ORDINALITY p(code,day,cutoff,n)
		), qualified AS MATERIALIZED (
		  SELECT p.*, m.code AS ts_code FROM points p
		  CROSS JOIN LATERAL unnest(CASE WHEN strpos(p.code,'.')>0 THEN ARRAY[p.code]
		    ELSE ARRAY[p.code||'.SH',p.code||'.SZ',p.code||'.BJ'] END) m(code)
		), event_days AS MATERIALIZED (
		  SELECT DISTINCT o.object_code,r.trade_date
		  FROM (SELECT DISTINCT ts_code FROM qualified) q
		  JOIN market_ingest.daily_revision_row o ON o.object_code=q.ts_code AND o.payload ? 'ann_date'
		  JOIN market_ingest.daily_revision r ON r.id=o.revision_id
		  WHERE r.source=$1 AND r.dataset='namechange' AND r.id<=$2
		), observation_times AS (
		  SELECT DISTINCT day,cutoff FROM points
		), catalogues AS MATERIALIZED (
		  SELECT t.day,t.cutoff,r.id,r.trade_date AS snapshot_day FROM observation_times t
		  JOIN LATERAL (
		    SELECT r.id,r.trade_date,(r.withdrawn OR r.revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision r
		    WHERE r.source=$1 AND r.dataset='stock_basic' AND r.id<=$2
		      AND r.trade_date<=t.day AND r.visible_at<=t.cutoff
		    ORDER BY r.trade_date DESC,r.visible_at DESC,r.id DESC LIMIT 1
		  ) r ON NOT r.withdrawn
		), dated AS MATERIALIZED (
		  SELECT t.day,t.cutoff,r.id FROM observation_times t
		  CROSS JOIN (VALUES ('bak_basic'),('bak_daily_name'),('szse_margin_name')) src(dataset)
		  JOIN LATERAL (
		    SELECT id,withdrawn,revision_scope FROM market_ingest.daily_revision b
		    WHERE source=$1 AND b.dataset=src.dataset AND trade_date=t.day AND id<=$2 AND visible_at<=t.cutoff
		    ORDER BY visible_at DESC,id DESC LIMIT 1
		  ) r ON NOT r.withdrawn AND r.revision_scope='full'
		), snapshots AS (
		  SELECT q.n,q.ts_code,min(o.payload->>'name') AS name,
		    count(DISTINCT o.payload->>'name')>1 AS conflict
		  FROM qualified q JOIN dated dt ON dt.day=q.day AND dt.cutoff=q.cutoff
		  JOIN market_ingest.daily_revision_row o ON o.revision_id=dt.id AND o.object_code=q.ts_code
		  GROUP BY q.n,q.ts_code
		), names AS (
		  SELECT q.n, CASE WHEN snap.conflict OR event.conflict OR event.name<>snap.name THEN NULL
		    ELSE COALESCE(snap.name,event.name,CASE WHEN base.listed<=q.day AND cat.snapshot_day=q.day THEN base.name END) END AS name
		  FROM qualified q
		  LEFT JOIN LATERAL (
		    SELECT min(o.payload->>'name') AS name,count(DISTINCT o.payload->>'name')>1 AS conflict
		    FROM event_days d
		    JOIN LATERAL (
		      SELECT r.id,(r.withdrawn OR r.revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision r
		      WHERE r.source=$1 AND r.dataset='namechange' AND r.trade_date=d.trade_date
		        AND r.id<=$2 AND r.visible_at<=q.cutoff
		      ORDER BY r.visible_at DESC,r.id DESC LIMIT 1
		    ) r ON NOT r.withdrawn
		    JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id AND o.object_code=d.object_code
		    WHERE d.object_code=q.ts_code AND d.trade_date<=q.day
		      AND (o.payload->>'start_date')::date<=q.day
		      AND ((o.payload->>'end_date') IS NULL OR (o.payload->>'end_date')::date>=q.day)
		    GROUP BY (o.payload->>'start_date')::date
		    ORDER BY (o.payload->>'start_date')::date DESC
		    LIMIT 1
		  ) event ON true
		  LEFT JOIN snapshots snap ON snap.n=q.n AND snap.ts_code=q.ts_code
		  LEFT JOIN catalogues cat ON cat.day=q.day AND cat.cutoff=q.cutoff
		  LEFT JOIN LATERAL (
		    SELECT o.payload->>'name' AS name, (o.payload->>'list_date')::date AS listed,
		           (o.payload->>'delist_date')::date AS delisted
		    FROM market_ingest.daily_revision_row o
		    WHERE o.revision_id=cat.id AND o.object_code=q.ts_code
		    ORDER BY CASE o.payload->>'list_status' WHEN 'L' THEN 0 WHEN 'P' THEN 1 ELSE 2 END,o.ordinal
		    LIMIT 1
		  ) base ON true
		  WHERE (base.listed IS NULL OR base.listed<=q.day) AND (base.delisted IS NULL OR base.delisted>=q.day)
		)
		SELECT n,min(name) FROM names WHERE name IS NOT NULL AND name<>'' GROUP BY n HAVING count(*)=1`,
		source, snapshot, pq.Array(codes), pq.Array(dates), pq.Array(cutoffs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int]string)
	for rows.Next() {
		var ordinal int
		var name string
		if err := rows.Scan(&ordinal, &name); err != nil {
			return nil, err
		}
		out[ordinal-1] = name
	}
	return out, rows.Err()
}
