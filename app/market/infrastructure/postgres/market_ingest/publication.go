package marketingest

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/lib/pq"
)

const DailySource = "daoshare"

// A snapshot is an immutable publication frontier for a single source. The
// ingestion lock serializes committed revisions, so every ID at or below the
// frontier was committed before that snapshot. Zero pins the empty frontier.
type SnapshotReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func LatestSnapshot(ctx context.Context, db SnapshotReader, source string) (int64, error) {
	var frontier int64
	err := db.QueryRowContext(ctx, `SELECT COALESCE(max(id),0) FROM market_ingest.daily_revision WHERE source=$1`, source).Scan(&frontier)
	return frontier, err
}

func ResolveSnapshot(ctx context.Context, db SnapshotReader, source, raw string) (int64, error) {
	if raw == "" {
		return LatestSnapshot(ctx, db, source)
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("invalid daily snapshot ID")
	}
	if n > 0 {
		var found bool
		err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM market_ingest.daily_revision WHERE source=$1 AND id=$2)`, source, n).Scan(&found)
		if err != nil {
			return 0, err
		}
		if !found {
			return 0, errors.New("daily snapshot does not belong to this source")
		}
	}
	return n, nil
}

// MatchesRevision verifies a complete JSONB batch against the ingestion fingerprint.
func MatchesRevision(payload []byte, want string) bool {
	var rows []map[string]any
	if json.Unmarshal(payload, &rows) != nil || len(rows) == 0 {
		return false
	}
	_, got, err := revisionPayload(rows)
	return err == nil && got == want
}

func revisionPayload(rows []map[string]any) ([]byte, string, error) {
	ordered := make([]string, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			return nil, "", errors.New("nil observation")
		}
		b, err := json.Marshal(row)
		if err != nil {
			return nil, "", err
		}
		ordered = append(ordered, string(b))
	}
	sort.Strings(ordered)
	raw := make([]json.RawMessage, len(ordered))
	for i, row := range ordered {
		raw[i] = json.RawMessage(row)
	}
	b, err := json.Marshal(raw)
	return b, fmt.Sprintf("%x", sha256.Sum256(b)), err
}

func publishDailyRevision(ctx context.Context, tx *sql.Tx, source, dataset string, date time.Time, visibleAt *time.Time, rows []map[string]any, withdrawn bool) error {
	payload, fingerprint, err := revisionPayload(rows)
	if err != nil {
		return err
	}
	var latest struct {
		hash      string
		version   int
		visible   time.Time
		withdrawn bool
		scope     string
		now       time.Time
	}
	err = tx.QueryRowContext(ctx, `
		SELECT fingerprint, field_version, visible_at, withdrawn, revision_scope, clock_timestamp() FROM market_ingest.daily_revision
		WHERE source=$1 AND dataset=$2 AND trade_date=$3 ORDER BY id DESC LIMIT 1`,
		source, dataset, date.Format(time.DateOnly)).Scan(&latest.hash, &latest.version, &latest.visible, &latest.withdrawn, &latest.scope, &latest.now)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	version := fieldVersion(dataset)
	if err == nil && visibleAt != nil && visibleAt.After(latest.now) {
		return errors.New("publication time is in the future")
	}
	same := latest.hash == fingerprint && latest.version == version && latest.withdrawn == withdrawn && latest.scope == "full"
	if same && (visibleAt == nil || !visibleAt.Before(latest.visible)) {
		return nil
	}
	if !withdrawn && err == nil && !same {
		if latest.withdrawn {
			return errors.New("cannot refresh a withdrawn publication")
		}
		var stale bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM market_ingest.daily_revision
 WHERE source=$1 AND dataset=$2 AND trade_date=$3 AND fingerprint=$4 AND field_version=$5 AND NOT withdrawn)`, source, dataset, date.Format(time.DateOnly), fingerprint, version).Scan(&stale); err != nil {
			return err
		}
		if stale {
			return errors.New("cannot replay a superseded publication")
		}
	}
	if visibleAt != nil && !errors.Is(err, sql.ErrNoRows) {
		if latest.withdrawn || latest.scope != "full" || (!same && !visibleAt.After(latest.visible)) {
			return errors.New("publication conflicts with current revision")
		}
		if same {
			var changed bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM market_ingest.daily_revision
 WHERE source=$1 AND dataset=$2 AND trade_date=$3 AND
 (withdrawn OR revision_scope<>'full' OR fingerprint<>$4 OR field_version<>$5))`,
				source, dataset, date.Format(time.DateOnly), fingerprint, version).Scan(&changed); err != nil {
				return err
			}
			if changed {
				return errors.New("cannot backdate a corrected version")
			}
		}
	}
	var id int64
	err = tx.QueryRowContext(ctx, `
		WITH clock AS (SELECT clock_timestamp() AS observed)
		INSERT INTO market_ingest.daily_revision
		  (source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,withdrawn)
		SELECT $1,$2,$3,$4,COALESCE($5::timestamptz,observed),observed,$6,$7,$8 FROM clock
		RETURNING id`, source, dataset, date.Format(time.DateOnly), version, visibleAt, len(rows), fingerprint, withdrawn).Scan(&id)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload)
		SELECT $1,r.ordinality,COALESCE(r.value->>'ts_code',''),r.value
		FROM jsonb_array_elements($2::jsonb) WITH ORDINALITY r`, id, string(payload))
	return err
}

// VisibilityCutoff interprets a date-only request as the end of the local
// trading day. An explicitly timed request keeps its own instant.
func VisibilityCutoff(asOf time.Time) time.Time {
	if h, m, s := asOf.Clock(); h == 0 && m == 0 && s == 0 && asOf.Nanosecond() == 0 {
		y, m, d := asOf.Date()
		shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
		return time.Date(y, m, d+1, 0, 0, 0, 0, shanghai).Add(-time.Microsecond)
	}
	return asOf
}

type CoverageQuery struct {
	Source, Dataset string
	Start, End      time.Time
	AsOf            time.Time
	Snapshot        int64
	After           time.Time
	Limit           int
}

type CoverageDay struct {
	Date         string     `json:"trade_date"`
	State        string     `json:"state"`
	Revision     int64      `json:"revision_id,omitempty"`
	FieldVersion int        `json:"field_version,omitempty"`
	Rows         int        `json:"rows"`
	VisibleAt    *time.Time `json:"visible_at,omitempty"`
	Attempt      string     `json:"latest_attempt,omitempty"`
}

// Coverage separates snapshot-visible coverage from the loader's latest
// attempt status. Expected open days with no observations appear as gaps.
func Coverage(ctx context.Context, db *sql.DB, q CoverageQuery) ([]CoverageDay, error) {
	if q.Source == "" || q.Dataset == "" || q.Start.IsZero() || q.End.Before(q.Start) || q.Snapshot < 0 || q.AsOf.IsZero() || q.Limit < 1 || q.Limit > 1000 {
		return nil, errors.New("invalid coverage query")
	}
	rows, err := db.QueryContext(ctx, `
		WITH calendar AS (
		  SELECT DISTINCT ON (r.trade_date) r.trade_date,NOT r.withdrawn AND r.revision_scope='full' AND (o.payload->>'is_open')::boolean AS is_open
		  FROM market_ingest.daily_revision r LEFT JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id
		  WHERE r.source=$1 AND r.dataset='trade_cal' AND r.id<=$6 AND r.visible_at<=$5 AND r.trade_date BETWEEN $3 AND $4
		  ORDER BY r.trade_date,r.visible_at DESC,r.id DESC
		), report_periods AS (
		  SELECT (q.start + interval '3 months - 1 day')::date AS trade_date
		  FROM generate_series(date_trunc('quarter',$3::date),date_trunc('quarter',$4::date),'3 months') q(start)
		  WHERE $2 LIKE 'fina_mainbz/%'
		), days AS (
		  SELECT trade_date FROM report_periods WHERE trade_date BETWEEN $3 AND $4
		  UNION SELECT trade_date FROM calendar WHERE is_open AND $2 NOT IN ('stock_basic','namechange','index_member_all','index_weight','index_weight_month') AND $2 NOT LIKE 'fina_mainbz/%'
		  UNION SELECT generate_series($3::date,$4::date,'1 day'::interval)::date WHERE $2='namechange'
		  UNION SELECT trade_date FROM market_ingest.daily_revision
		    WHERE source=$1 AND dataset=$2 AND id<=$6 AND trade_date BETWEEN $3 AND $4
		)
		SELECT d.trade_date::text,
		  CASE WHEN r.withdrawn THEN 'withdrawn' WHEN r.revision_scope<>'full' THEN 'partial' WHEN r.id IS NOT NULL THEN 'published'
		       WHEN EXISTS (SELECT 1 FROM market_ingest.daily_revision p
		         WHERE p.source=$1 AND p.dataset=$2 AND p.trade_date=d.trade_date AND p.id<=$6)
		       THEN 'not_visible' ELSE 'gap' END,
		  COALESCE(r.id,0), COALESCE(r.field_version,0), COALESCE(r.row_count,0), r.visible_at,
		  COALESCE(b.status,'')
		FROM days d
		LEFT JOIN LATERAL (
		  SELECT * FROM market_ingest.daily_revision r WHERE r.source=$1 AND r.dataset=$2
		    AND r.trade_date=d.trade_date AND r.id<=$6 AND r.visible_at<=$5
		  ORDER BY r.visible_at DESC, r.id DESC LIMIT 1
		) r ON true
		LEFT JOIN market_ingest.batch b ON (b.source,b.dataset,b.trade_date)=($1,$2,d.trade_date)
		WHERE d.trade_date>$7::date ORDER BY d.trade_date LIMIT $8`,
		q.Source, q.Dataset, q.Start.Format(time.DateOnly), q.End.Format(time.DateOnly), q.AsOf, q.Snapshot,
		q.After.Format(time.DateOnly), q.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CoverageDay, 0, q.Limit)
	for rows.Next() {
		var d CoverageDay
		if err := rows.Scan(&d.Date, &d.State, &d.Revision, &d.FieldVersion, &d.Rows, &d.VisibleAt, &d.Attempt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type DailyObservation struct {
	Code, Date, Dataset string
	Published           bool
	Payload             json.RawMessage
}

// DailyObservations returns one header per requested day and dataset even
// for a valid empty batch, followed by its matching objects. An unpublished
// or withdrawn day has no header. Codes are vendor-qualified.
func DailyObservations(ctx context.Context, db *sql.DB, source string, snapshot int64, cutoff time.Time, datasets, dates, codes []string) ([]DailyObservation, error) {
	rows, err := db.QueryContext(ctx, `
		WITH chosen AS MATERIALIZED (
		  SELECT DISTINCT ON (r.dataset,r.trade_date) r.id,r.dataset,r.trade_date,(r.withdrawn OR r.revision_scope<>'full') AS withdrawn
		  FROM market_ingest.daily_revision r
		  WHERE r.source=$1 AND r.id<=$2 AND r.visible_at<=$3
		    AND r.trade_date<=($3::timestamptz AT TIME ZONE 'Asia/Shanghai')::date
		    AND r.dataset=ANY($4) AND r.trade_date=ANY($5::date[])
		    AND (r.dataset<>'stock_st' OR r.visible_at<((r.trade_date+1)::timestamp AT TIME ZONE 'Asia/Shanghai'))
		  ORDER BY r.dataset,r.trade_date,r.visible_at DESC,r.id DESC
		)
		SELECT '',trade_date::text,dataset,true,NULL::jsonb FROM chosen WHERE NOT withdrawn
		UNION ALL
		SELECT o.object_code,r.trade_date::text,r.dataset,false,o.payload
		FROM chosen r JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id
		WHERE NOT r.withdrawn AND o.object_code=ANY($6)`, source, snapshot, cutoff, pq.Array(datasets), pq.Array(dates), pq.Array(codes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DailyObservation
	for rows.Next() {
		var item DailyObservation
		var payload []byte
		if err := rows.Scan(&item.Code, &item.Date, &item.Dataset, &item.Published, &payload); err != nil {
			return nil, err
		}
		item.Payload = payload
		out = append(out, item)
	}
	return out, rows.Err()
}

func publishCalendar(ctx context.Context, tx *sql.Tx, source string, data []byte) error {
	_, err := tx.ExecContext(ctx, `
		WITH clock AS (SELECT clock_timestamp() AS observed), changed AS MATERIALIZED (
		  SELECT x.trade_date,x.is_open FROM jsonb_to_recordset($2::jsonb) x(trade_date date,is_open boolean)
		  LEFT JOIN LATERAL (
		    SELECT fingerprint FROM market_ingest.daily_revision
		    WHERE source=$1 AND dataset='trade_cal' AND trade_date=x.trade_date ORDER BY id DESC LIMIT 1
		  ) previous ON true
		  WHERE previous.fingerprint IS DISTINCT FROM x.is_open::text
		), published AS (
		  INSERT INTO market_ingest.daily_revision
		    (source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint)
		  SELECT $1,'trade_cal',c.trade_date,1,observed,observed,1,c.is_open::text FROM changed c CROSS JOIN clock
		  RETURNING id,trade_date
		)
		INSERT INTO market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload)
		SELECT p.id,1,'',jsonb_build_object('is_open',c.is_open)
		FROM published p JOIN changed c USING (trade_date)`, source, string(data))
	return err
}

// Withdraw invalidates the day in newer snapshots while allowing existing
// fixed snapshots and legacy consumers to continue using their original data.
func (s *Store) Withdraw(ctx context.Context, dataset string, date time.Time) error {
	if _, ok := datasets[dataset]; !ok && !hasRawBlockDataset(dataset) && !isCompanyDataset(dataset) {
		return errors.New("unsupported daily dataset for withdrawal")
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.lock.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := publishDailyRevision(ctx, tx, s.source, dataset, date, nil, nil, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, recordBatch, s.source, dataset, date, "failed", 0, "withdrawn", fieldVersion(dataset)); err != nil {
		return err
	}
	return tx.Commit()
}
