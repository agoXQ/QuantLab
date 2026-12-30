package marketingest

import (
	"context"
	"regexp"
	"time"

	"github.com/lib/pq"
)

var companyDataset = regexp.MustCompile(`^fina_mainbz/[0-9]{6}\.(SH|SZ|BJ)$`)

func isCompanyDataset(dataset string) bool {
	return dataset == "adj_factor" || dataset == "dividend" || dataset == "dividend_v2" || companyDataset.MatchString(dataset)
}

// CompanyPoints selects exact daily factors and the latest disclosed report
// known at each point. A withdrawal supersedes earlier versions of its period.
func CompanyPoints(ctx context.Context, db ObservationReader, snapshot int64, points []BlockPoint, codes []string, reports, factors bool) ([]BlockObservation, error) {
	dates, cutoffs := blockPointParams(points)
	rows, err := db.QueryContext(ctx, `
		WITH points AS MATERIALIZED (
		  SELECT DISTINCT * FROM unnest($2::date[],$3::timestamptz[],$4::text[]) p(day,cutoff,code)
		), factor_times AS MATERIALIZED (
		  SELECT DISTINCT day,cutoff FROM points WHERE $6
		), factor_batches AS MATERIALIZED (
		  SELECT p.day,p.cutoff,r.id FROM factor_times p JOIN LATERAL (
		    SELECT id,(withdrawn OR revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision r
		    WHERE source='daoshare' AND dataset='adj_factor' AND trade_date=p.day AND id<=$1 AND visible_at<=p.cutoff
		    ORDER BY visible_at DESC,id DESC LIMIT 1
		  ) r ON NOT r.withdrawn
		)
		SELECT p.day::text,'adj_factor',p.code,o.payload
		FROM points p JOIN factor_batches f ON f.day=p.day AND f.cutoff=p.cutoff
		JOIN market_ingest.daily_revision_row o ON o.revision_id=f.id AND o.object_code=p.code
		UNION ALL
		SELECT p.day::text,'fina_mainbz',p.code,r.payload
		FROM points p JOIN LATERAL (
		  SELECT o.payload
		  FROM (
		    SELECT DISTINCT ON (r.trade_date) r.id,r.trade_date,(r.withdrawn OR r.revision_scope<>'full') AS withdrawn
		    FROM market_ingest.daily_revision r
		    WHERE source='daoshare' AND r.dataset='fina_mainbz/'||p.code
		      AND r.id<=$1 AND r.trade_date<=p.day AND r.visible_at<=p.cutoff
		    ORDER BY r.trade_date DESC,r.visible_at DESC,r.id DESC
		  ) candidate
		  JOIN market_ingest.daily_revision_row o ON o.revision_id=candidate.id AND o.object_code=p.code
		  WHERE NOT candidate.withdrawn AND (o.payload->>'actual_date')::date<=p.day
		    AND ((o.payload->>'actual_date')::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai' <= p.cutoff + interval '1 microsecond'
		  ORDER BY candidate.trade_date DESC LIMIT 1
		) r ON $5`, snapshot, pq.Array(dates), pq.Array(cutoffs), pq.Array(codes), reports, factors)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlockObservation
	for rows.Next() {
		var item BlockObservation
		if err := rows.Scan(&item.Date, &item.Dataset, &item.Code, &item.Payload); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type CompanyEventObservation struct {
	Date, Dataset, Code string
	Revision            int64
	VisibleAt           time.Time
	Withdrawn           bool
	Payload             []byte
}

// CompanyEventWindow keeps headers for complete days with no events and every
// revision of an ex-date visible by the request cutoff, including withdrawal.
func CompanyEventWindow(ctx context.Context, db ObservationReader, snapshot int64, start, end string, cutoff time.Time, codes []string, earlier bool) ([]CompanyEventObservation, error) {
	return distributionWindow(ctx, db, snapshot, start, end, cutoff, codes, earlier, "dividend")
}
func MergedEventWindow(ctx context.Context, db ObservationReader, snapshot int64, start, end string, cutoff time.Time, codes []string, earlier bool) ([]CompanyEventObservation, error) {
	return distributionWindow(ctx, db, snapshot, start, end, cutoff, codes, earlier, "dividend_v2")
}
func distributionWindow(ctx context.Context, db ObservationReader, snapshot int64, start, end string, cutoff time.Time, codes []string, earlier bool, dataset string) ([]CompanyEventObservation, error) {
	rows, err := db.QueryContext(ctx, `
  WITH history_start AS (
		  SELECT CASE WHEN $6 THEN LEAST($2::date, min(trade_date)) ELSE $2::date END AS day
		  FROM market_ingest.daily_revision WHERE source='daoshare' AND dataset=$7
		    AND id<=$1 AND visible_at<=$4 AND trade_date<=$3
		), calendar AS MATERIALIZED (
		  SELECT id,trade_date,visible_at,(withdrawn OR revision_scope<>'full') AS withdrawn
		  FROM market_ingest.daily_revision WHERE source='daoshare' AND dataset='trade_cal'
		    AND id<=$1 AND visible_at<=$4 AND trade_date BETWEEN (SELECT day FROM history_start) AND $3
		), distributions AS MATERIALIZED (
		  SELECT id,trade_date,visible_at,(withdrawn OR revision_scope<>'full') AS withdrawn FROM market_ingest.daily_revision
		  WHERE source='daoshare' AND dataset=$7 AND id<=$1 AND visible_at<=$4 AND trade_date BETWEEN (SELECT day FROM history_start) AND $3
		)
		SELECT c.trade_date::text,'trade_cal','',c.id,c.visible_at,c.withdrawn,o.payload
		FROM calendar c LEFT JOIN market_ingest.daily_revision_row o ON o.revision_id=c.id
		UNION ALL
		SELECT d.trade_date::text,$7::text,COALESCE(o.object_code,''),d.id,d.visible_at,d.withdrawn,o.payload
		FROM distributions d LEFT JOIN market_ingest.daily_revision_row o ON o.revision_id=d.id AND o.object_code=ANY($5)
		ORDER BY 1,2,5,4`, snapshot, start, end, cutoff, pq.Array(codes), earlier, dataset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CompanyEventObservation
	for rows.Next() {
		var item CompanyEventObservation
		if err := rows.Scan(&item.Date, &item.Dataset, &item.Code, &item.Revision, &item.VisibleAt, &item.Withdrawn, &item.Payload); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
