package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lib/pq"
)

func hasRawBlockDataset(dataset string) bool {
	switch dataset {
	case "szse_margin_name", "bak_daily_name", "bak_basic", BaoClose, ShanghaiClose, CSI300Close, "cyq_perf", "margin_detail", "limit_list_d", "top_list", "tdx_index", "tdx_member", "tdx_daily", "sw_daily", "index_daily_major", "index_member_all", "index_weight", "index_weight_month":
		return true
	}
	return false
}

// SaveIndustryCatalogue clocks the observation in the same database used to
// publish revisions. The vendor provides effective dates but no release time.
func (s *Store) SaveIndustryCatalogue(ctx context.Context, rows []map[string]any) error {
	var observed time.Time
	if err := s.lock.QueryRowContext(ctx, `SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date`).Scan(&observed); err != nil {
		return err
	}
	return s.Save(ctx, "index_member_all", observed, rows)
}

type BlockPoint struct {
	Date   string
	Cutoff time.Time
}

type BlockObservation struct {
	Date, Dataset, Code string
	Payload             json.RawMessage
}

// BlockObservations reads a bundle of same-day or effective catalogue data
// against the same revision frontier. It groups membership at the database,
// carrying counts for validation and only returning the requested members.
func BlockObservations(ctx context.Context, db ObservationReader, snapshot int64, points []BlockPoint, datasets, symbols []string, allMembers bool, labels []string) ([]BlockObservation, error) {
	dates, cutoffs := blockPointParams(points)
	rows, err := db.QueryContext(ctx, `
		WITH points AS MATERIALIZED (
		  SELECT * FROM unnest($2::date[],$3::timestamptz[]) p(day,cutoff)
		), chosen AS MATERIALIZED (
		  SELECT p.day,d.dataset,r.id
		  FROM points p CROSS JOIN unnest($4::text[]) d(dataset)
		  JOIN LATERAL (
		    SELECT id,(withdrawn OR revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision
		    WHERE source='daoshare' AND dataset=d.dataset AND id<=$1 AND visible_at<=p.cutoff
		      AND trade_date<=p.day AND (trade_date=p.day OR dataset IN ('index_member_all','stock_basic'))
		    ORDER BY trade_date DESC,visible_at DESC,id DESC LIMIT 1
		  ) r ON NOT r.withdrawn
		), board_names AS MATERIALIZED (
		  SELECT c.day,c.dataset,o.object_code,o.payload->>'name' AS name
		  FROM chosen c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		  WHERE c.dataset IN ('tdx_index','dc_index') AND $6
		), memberships AS MATERIALIZED (
		  SELECT c.day,c.dataset,o.object_code,CASE WHEN count(*)=count(DISTINCT o.payload->>'con_code') THEN count(*) ELSE -1 END AS members,
		    array_agg(DISTINCT o.payload->>'con_code') FILTER (
		      WHERE (o.payload->>'con_code')=ANY($5) OR ($6 AND (o.object_code=ANY($7) OR label.name=ANY($7)))) AS matching
		  FROM chosen c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		  LEFT JOIN board_names label ON label.day=c.day AND label.object_code=o.object_code AND ((c.dataset='tdx_member' AND label.dataset='tdx_index') OR (c.dataset='dc_member' AND label.dataset='dc_index'))
		  WHERE c.dataset IN ('tdx_member','dc_member','index_weight') GROUP BY c.day,c.dataset,o.object_code
		)
		SELECT day::text,dataset,'',NULL::jsonb FROM chosen
		UNION ALL
		SELECT c.day::text,c.dataset,o.object_code,o.payload
		FROM chosen c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		WHERE c.dataset IN ('tdx_index','dc_index','bao_index_close','bao_index_close/000001.SH','bao_index_close/000300.SH','index_daily','index_daily_major','tdx_daily','sw_daily')
		UNION ALL
		SELECT day::text,dataset,object_code,jsonb_build_object('count',members,'matching',matching)
		FROM memberships
		UNION ALL
		SELECT c.day::text,c.dataset,o.object_code,o.payload
		FROM chosen c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		WHERE c.dataset='index_member_all' AND (o.object_code=ANY($5) OR ($6 AND
		  ARRAY[o.payload->>'l1_code',o.payload->>'l2_code',o.payload->>'l3_code',
		        o.payload->>'l1_name',o.payload->>'l2_name',o.payload->>'l3_name'] && $7::text[]))
		  AND (o.payload->>'in_date')::date<=c.day
		  AND ((o.payload->>'out_date') IS NULL OR (o.payload->>'out_date')::date>c.day)
		UNION ALL
		SELECT c.day::text,'industry_count',industry.code,jsonb_build_object('count',count(DISTINCT o.object_code))
		FROM chosen c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		CROSS JOIN LATERAL (VALUES (o.payload->>'l1_code'),(o.payload->>'l2_code'),(o.payload->>'l3_code')) industry(code)
		WHERE c.dataset='index_member_all' AND industry.code IS NOT NULL
		  AND (o.payload->>'in_date')::date<=c.day
		  AND ((o.payload->>'out_date') IS NULL OR (o.payload->>'out_date')::date>c.day)
		GROUP BY c.day,industry.code
		UNION ALL
		SELECT c.day::text,'industry_catalogue',industry.code,jsonb_build_object('name',min(industry.name))
		FROM chosen c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		CROSS JOIN LATERAL (VALUES (o.payload->>'l1_code',o.payload->>'l1_name'),(o.payload->>'l2_code',o.payload->>'l2_name'),
		                           (o.payload->>'l3_code',o.payload->>'l3_name')) industry(code,name)
		WHERE c.dataset='index_member_all' AND industry.code IS NOT NULL
		  AND (o.payload->>'in_date')::date<=c.day
		  AND ((o.payload->>'out_date') IS NULL OR (o.payload->>'out_date')::date>c.day)
		GROUP BY c.day,industry.code
		UNION ALL
		SELECT c.day::text,c.dataset,o.object_code,o.payload
		FROM chosen c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		WHERE c.dataset='stock_basic' AND o.payload->>'list_status' IN ('L','P')
		  AND (o.payload->>'list_date')::date<=c.day
		  AND ((o.payload->>'delist_date') IS NULL OR (o.payload->>'delist_date')::date>c.day)
		`, snapshot, pq.Array(dates), pq.Array(cutoffs), pq.Array(datasets), pq.Array(symbols), allMembers, pq.Array(labels))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlockObservation
	for rows.Next() {
		var item BlockObservation
		var raw []byte
		if err := rows.Scan(&item.Date, &item.Dataset, &item.Code, &raw); err != nil {
			return nil, err
		}
		item.Payload = raw
		out = append(out, item)
	}
	return out, rows.Err()
}

func blockPointParams(points []BlockPoint) ([]string, []time.Time) {
	dates, cutoffs := make([]string, len(points)), make([]time.Time, len(points))
	for i, point := range points {
		dates[i], cutoffs[i] = point.Date, point.Cutoff
	}
	return dates, cutoffs
}

type ObservationReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// MarketObservations derives daily breadth from full published batches. Index
// counts require an exact, complete member batch and a quote for every member.
func MarketObservations(ctx context.Context, db ObservationReader, snapshot int64, points []BlockPoint, limits, previous, widths bool) ([]BlockObservation, error) {
	dates, cutoffs := blockPointParams(points)
	rows, err := db.QueryContext(ctx, `
		WITH points AS MATERIALIZED (
		  SELECT * FROM unnest($2::date[],$3::timestamptz[]) p(day,cutoff)
		), required_days AS MATERIALIZED (
		  SELECT day AS requested,day,cutoff,false AS previous FROM points
		  UNION ALL
		  SELECT p.day,cal.trade_date,LEAST(p.cutoff,((cal.trade_date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')-interval '1 microsecond'),true
		  FROM points p JOIN LATERAL (
		    WITH calendar AS (
		      SELECT c.trade_date,(o.payload->>'is_open')::boolean AS is_open
		      FROM (
		        SELECT DISTINCT ON (r.trade_date) r.id,r.trade_date,(r.withdrawn OR r.revision_scope<>'full') AS withdrawn
		        FROM market_ingest.daily_revision r
		        WHERE r.source='daoshare' AND r.dataset='trade_cal' AND r.id<=$1 AND r.visible_at<=p.cutoff
		          AND r.trade_date<p.day AND r.trade_date>=p.day-30
		        ORDER BY r.trade_date,r.visible_at DESC,r.id DESC
		      ) c JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		      WHERE NOT c.withdrawn
		    ), last_open AS (SELECT max(trade_date) AS day FROM calendar WHERE is_open)
		    SELECT last_open.day AS trade_date FROM last_open WHERE
		      (SELECT count(*) FROM calendar WHERE trade_date>=last_open.day)=p.day-last_open.day
		  ) cal ON cal.trade_date IS NOT NULL
		  WHERE $5
		), prices AS MATERIALIZED (
		  SELECT p.requested,p.day,p.cutoff,p.previous,o.object_code,
		    (o.payload->>'pct_chg')::numeric AS pct,(o.payload->>'amount')::numeric AS amount,
		    (o.payload->>'close')::numeric AS close
		  FROM required_days p JOIN LATERAL (
		    SELECT id,(withdrawn OR revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision
		    WHERE source='daoshare' AND dataset='daily' AND trade_date=p.day AND id<=$1 AND visible_at<=p.cutoff
		    ORDER BY visible_at DESC,id DESC LIMIT 1
		  ) d ON NOT d.withdrawn
		  JOIN market_ingest.daily_revision_row o ON o.revision_id=d.id
		  WHERE o.object_code ~ '^((60|68)[0-9]{4}\.SH|(00|30)[0-9]{4}\.SZ|[0-9]{6}\.BJ)$'
		    AND (o.payload->>'close')::numeric>0 AND (o.payload->>'vol')::numeric>0
		), daily_inputs AS MATERIALIZED (
		  SELECT p.*, (l.payload->>'up_limit')::numeric AS upper, (l.payload->>'down_limit')::numeric AS lower
		  FROM prices p
		  LEFT JOIN LATERAL (
		    SELECT id,(withdrawn OR revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision
		    WHERE source='daoshare' AND dataset='stk_limit' AND trade_date=p.day AND id<=$1 AND visible_at<=p.cutoff
		    ORDER BY visible_at DESC,id DESC LIMIT 1
		  ) r ON $4 AND NOT p.previous AND NOT r.withdrawn
		  LEFT JOIN market_ingest.daily_revision_row l ON l.revision_id=r.id AND l.object_code=p.object_code
		), selected_weights AS MATERIALIZED (
		  SELECT p.day,o.object_code,o.payload->>'con_code' AS member
		  FROM points p JOIN LATERAL (
		    SELECT id,(withdrawn OR revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision
		    WHERE source='daoshare' AND dataset='index_weight' AND trade_date=p.day AND id<=$1 AND visible_at<=p.cutoff
		    ORDER BY visible_at DESC,id DESC LIMIT 1
		  ) w ON $6 AND NOT w.withdrawn
		  JOIN market_ingest.daily_revision_row o ON o.revision_id=w.id
		)
		SELECT requested::text,CASE WHEN previous THEN 'market_previous' ELSE 'market_total' END,'',
		  jsonb_build_object(
		    'up',CASE WHEN count(pct)=count(*) THEN count(*) FILTER (WHERE pct>0) END,
		    'down',CASE WHEN count(pct)=count(*) THEN count(*) FILTER (WHERE pct<0) END,
		    'upper',CASE WHEN count(upper)=count(*) THEN count(*) FILTER (WHERE upper>0 AND close=upper) END,
		    'lower',CASE WHEN count(lower)=count(*) THEN count(*) FILTER (WHERE lower>0 AND close=lower) END,
		    'amount',CASE WHEN count(amount)=count(*) THEN sum(amount)/100000 END)
		FROM daily_inputs GROUP BY requested,previous
		UNION ALL
		SELECT w.day::text,'index_width',w.object_code,
		  jsonb_build_object('count',count(*),'classified',count(distinct w.member) filter(where p.pct is not null),
		    'up',count(*) FILTER (WHERE p.pct>0),'down',count(*) FILTER (WHERE p.pct<0))
		FROM selected_weights w LEFT JOIN prices p ON p.requested=w.day AND NOT p.previous AND p.object_code=w.member
		GROUP BY w.day,w.object_code
		`, snapshot, pq.Array(dates), pq.Array(cutoffs), limits, previous, widths)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlockObservation
	for rows.Next() {
		var item BlockObservation
		var raw []byte
		if err := rows.Scan(&item.Date, &item.Dataset, &item.Code, &raw); err != nil {
			return nil, err
		}
		item.Payload = raw
		out = append(out, item)
	}
	return out, rows.Err()
}

// SaveIndexWeightMonth preserves each provider observation date. A completed
// range is separate from constituent coverage for any individual index.
func (s *Store) SaveIndexWeightMonth(ctx context.Context, from, to time.Time, byDate map[string][]map[string]any) error {
	if to.Before(from) || from.Year() != to.Year() || from.Month() != to.Month() {
		return fmt.Errorf("invalid index weight month")
	}
	s.writer.Lock()
	defer s.writer.Unlock()
	tx, err := s.lock.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		rows := byDate[date]
		if len(rows) == 0 {
			// Do not publish empty observations for the ordinary dates between
			// two monthly snapshots. Do supersede a date removed upstream.
			var published bool
			if err := tx.QueryRowContext(ctx, `
				SELECT EXISTS(SELECT 1 FROM market_ingest.daily_revision
				WHERE source=$1 AND dataset='index_weight' AND trade_date=$2)`, s.source, date).Scan(&published); err != nil {
				return err
			}
			if !published {
				continue
			}
		}
		if err := publishDailyRevision(ctx, tx, s.source, "index_weight", day, nil, rows, false); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, recordBatch, s.source, "index_weight", date, "complete", len(rows), "", fieldVersion("index_weight")); err != nil {
			return err
		}
	}
	// A clipped range must not mark the entire month complete. Subsequent
	// backfills can then fetch the remaining dates of the month.
	if from.Day() == 1 && to.AddDate(0, 0, 1).Month() != from.Month() {
		rows := []map[string]any{{"date_from": from.Format(time.DateOnly), "date_to": to.Format(time.DateOnly)}}
		if err := publishDailyRevision(ctx, tx, s.source, "index_weight_month", to, nil, rows, false); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, recordBatch, s.source, "index_weight_month", to, "complete", 1, "", fieldVersion("index_weight_month")); err != nil {
			return err
		}
	}
	return tx.Commit()
}
