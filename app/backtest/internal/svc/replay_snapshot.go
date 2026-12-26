package svc

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/formula/research"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// PrepareSnapshot only accepts evidence obtained from the server-side market
// database. Coverage subsequently verifies every security day, including warmup.
type snapshotReader interface {
	ingest.SnapshotReader
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func PrepareSnapshot(ctx context.Context, db snapshotReader, j *job.BacktestJob, adjustment string) (research.Report, string, error) {
	j.Config.ReplayData = nil
	r, reason := PrepareResearch(ctx, j, adjustment)
	needsStart := len(r.Issues) > 0
	for _, issue := range r.Issues {
		if issue.Function != "FILTER" || issue.Reason != "STATE_HISTORY_REQUIRED" {
			return r, reason, nil
		}
	}
	if !needsStart && reason != "" {
		return r, reason, nil
	}
	deny := func(code string) (research.Report, string, error) { r.Ready = false; return r, code, nil }
	// ResolveInputs can precede the market transaction. Confirm an existing
	// frontier in this view even for price-only formulas. Never select a new one.
	var frontier int64
	if id := j.DailySnapshotID; id != "" && id != "0" {
		if db == nil {
			return deny("DEPENDENCY_UNVERIFIED")
		}
		var err error
		frontier, err = ingest.ResolveSnapshot(ctx, db, ingest.DailySource, id)
		if err != nil {
			return r, "", err
		}
	}
	if !needsStart && len(r.References) == 0 {
		return r, reason, nil
	}
	if db == nil || j.DataVersion == "" || len(j.Universe) == 0 {
		return deny("DEPENDENCY_UNVERIFIED")
	}
	data := &replaydata.Snapshot{Version: j.DataVersion}
	start, end := j.Range.Start.Format(time.DateOnly), j.Range.End.Format(time.DateOnly)
	if needsStart {
		rows, err := db.QueryContext(ctx, `
 SELECT s.stock_code,to_char(s.listing_date,'YYYY-MM-DD')
 FROM security s JOIN trading_calendar c ON c.trade_date=s.listing_date AND c.is_open
 JOIN market_bar b ON b.stock_code=s.stock_code AND b.trade_date=s.listing_date AND b.period='day' AND b.data_version=$2 AND b.volume>0
 WHERE s.stock_code=ANY($1) AND s.listing_date <= $3::date`, pq.Array(j.Universe), j.DataVersion, end)
		if err != nil {
			return r, "", err
		}
		data.HistoryStart = map[string]string{}
		earliest := start
		for rows.Next() {
			var code, day string
			if err := rows.Scan(&code, &day); err != nil {
				rows.Close()
				return r, "", err
			}
			data.HistoryStart[code] = day
			earliest = min(earliest, day)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return r, "", err
		}
		if len(data.HistoryStart) != len(j.Universe) {
			return deny("DEPENDENCY_UNVERIFIED")
		}
		var prior, span int
		err = db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE trade_date<$2::date),count(*) FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $3`, earliest, start, end).Scan(&prior, &span)
		if err != nil {
			return r, "", err
		}
		if span <= 0 || span > 10000 {
			return deny("DEPENDENCY_UNVERIFIED")
		}
		// Keep the entire proved prefix across replay chunks. Request only the
		// pre-start portion from coverage, never post-start bars as warmup.
		j.Config.LookbackBars = span
		data.Warmup = prior
		r.Ready = true
		r.Issues = []research.Issue{}
		j.Config.Adjustment = Adjustment(adjustment)
		j.Config.RequiresAmount = slices.Contains(r.Fields, "amount")
		j.Config.DependencyDigest = r.Digest
	}
	if len(r.References) > 0 {
		var err error
		warmup := j.Config.LookbackBars
		if needsStart {
			warmup = data.Warmup
		}
		data.References = map[string]map[string]float64{}
		data.Adjustment = j.Config.Adjustment
		for _, key := range r.References {
			var quotes map[string]float64
			exclusions := map[string]string{}
			factors := map[string]float64{}
			if strings.HasPrefix(key, "index:") {
				if frontier == 0 {
					return deny("REFERENCE_UNVERIFIED")
				}
				quotes, err = loadIndex(ctx, db, frontier, strings.TrimPrefix(key, "index:"), start, end, warmup, exclusions, j.Config.ResearchIndex)
				if err == nil && j.Config.ResearchIndex {
					var proof map[string]int64
					proof, err = reconstructIndex(ctx, db, frontier, strings.TrimPrefix(key, "index:"), quotes, exclusions)
					if len(proof) > 0 {
						if data.IndexEvidence == nil {
							data.IndexEvidence = map[string]map[string]int64{}
						}
						data.IndexEvidence[key] = proof
					}
				}
			} else {
				quotes, err = loadEquity(ctx, db, strings.TrimPrefix(key, "equity:"), start, end, warmup, j.DataVersion, j.Config.Adjustment, exclusions, factors)
			}
			if errors.Is(err, errMissingReference) {
				return deny("REFERENCE_GAP")
			}
			if err != nil {
				return r, "", err
			}
			if len(quotes) == 0 {
				return deny("REFERENCE_GAP")
			}
			if len(exclusions) > 0 {
				if data.Exclusions == nil {
					data.Exclusions = map[string]map[string]string{}
				}
				data.Exclusions[key] = exclusions
			}
			if len(factors) > 0 {
				if data.Factors == nil {
					data.Factors = map[string]map[string]float64{}
				}
				data.Factors[key] = factors
			}
			data.References[key] = quotes
		}
		// A closed or unpublished day suppresses the signal. Even with
		// complete warmup, never approve an entirely suppressed sample.
		prior, usable := 0, false
		for day := range data.References[r.References[0]] {
			common := true
			for _, quotes := range data.References {
				if !(quotes[day] > 0) {
					common = false
					break
				}
			}
			if !common {
				continue
			}
			if day < start {
				prior++
			} else if day <= end {
				usable = true
			}
		}
		if !usable {
			return deny("REFERENCE_GAP")
		}
		if !needsStart && prior < r.Bars-1 {
			return deny("REFERENCE_WARMUP_GAP")
		}
	}
	j.Config.ReplayData = data
	return r, "", nil
}

var errMissingReference = errors.New("missing index observation")

func loadIndex(ctx context.Context, db snapshotReader, frontier int64, code, start, end string, warmup int, exclusions map[string]string, research bool) (map[string]float64, error) {
	rows, err := db.QueryContext(ctx, `
 WITH prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 days AS (SELECT trade_date FROM prior UNION ALL SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $2),
 published AS (
 SELECT DISTINCT ON(r.trade_date,r.dataset) r.trade_date,r.dataset,r.id,r.withdrawn
 FROM market_ingest.daily_revision r JOIN days d ON d.trade_date=r.trade_date
 WHERE r.source='daoshare' AND r.dataset IN ('index_daily','index_daily_major') AND r.id<=$4
 AND r.visible_at<=((r.trade_date+time '15:00') AT TIME ZONE 'Asia/Shanghai')
 ORDER BY r.trade_date,r.dataset,r.visible_at DESC,r.id DESC)
 SELECT to_char(d.trade_date,'YYYY-MM-DD'),min((o.payload->>'close')::float8),max((o.payload->>'close')::float8),
 EXISTS (SELECT 1 FROM market_ingest.daily_revision r JOIN market_ingest.daily_revision_row x ON x.revision_id=r.id
 WHERE r.trade_date=d.trade_date AND r.source='daoshare' AND r.id<=$4 AND NOT r.withdrawn AND r.dataset IN ('index_daily','index_daily_major')
 AND x.object_code=$5 AND r.visible_at>((r.trade_date+time '15:00') AT TIME ZONE 'Asia/Shanghai')),
 (SELECT NOT r.withdrawn AND x.payload->'is_open'='false'::jsonb FROM market_ingest.daily_revision r JOIN market_ingest.daily_revision_row x ON x.revision_id=r.id
 WHERE r.trade_date=d.trade_date AND r.source='daoshare' AND r.id<=$4 AND r.dataset='trade_cal' AND x.object_code=$6
 AND r.visible_at<=((r.trade_date+time '15:00') AT TIME ZONE 'Asia/Shanghai') ORDER BY r.visible_at DESC,r.id DESC LIMIT 1)
 FROM days d LEFT JOIN published p ON p.trade_date=d.trade_date AND NOT p.withdrawn
 LEFT JOIN market_ingest.daily_revision_row o ON o.revision_id=p.id AND o.object_code=$5
 GROUP BY d.trade_date ORDER BY d.trade_date`, start, end, warmup, frontier, code, map[string]string{"SH": "SSE", "SZ": "SZSE"}[strings.Split(code, ".")[1]])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	quotes := map[string]float64{}
	for rows.Next() {
		var date string
		var lo, hi sql.NullFloat64
		var late bool
		var closed sql.NullBool
		if err := rows.Scan(&date, &lo, &hi, &late, &closed); err != nil {
			return nil, err
		}
		if closed.Bool {
			if lo.Valid {
				return nil, errMissingReference
			}
			exclusions[date] = "MARKET_CLOSED"
			quotes[date] = 0
			continue
		}
		if !lo.Valid && late {
			exclusions[date] = "NOT_PUBLISHED"
			quotes[date] = 0
			continue
		}
		if research && code == "000300.SH" && !lo.Valid && !hi.Valid && !late {
			exclusions[date] = "NO_FEED"
			quotes[date] = 0
			continue
		}
		if !lo.Valid || !hi.Valid || lo.Float64 != hi.Float64 || lo.Float64 <= 0 || math.IsInf(lo.Float64, 0) {
			return nil, errMissingReference
		}
		quotes[date] = lo.Float64
	}
	return quotes, rows.Err()
}

// loadEquity checks the canonical security identity before using the same
// versioned close series used by the equity replay adapter. No live lookup
// is needed by the evaluator after the job starts.
func loadEquity(ctx context.Context, db snapshotReader, qualified, start, end string, warmup int, version, adjustment string, exclusions map[string]string, factors map[string]float64) (map[string]float64, error) {
	code, exchange, _ := strings.Cut(qualified, ".")
	canonical := map[string]string{"SH": "SSE", "SZ": "SZSE", "BJ": "BSE"}[exchange]
	if canonical == "" {
		return nil, errMissingReference
	}
	rows, err := db.QueryContext(ctx, `
 WITH prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 days AS (SELECT trade_date FROM prior UNION ALL SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $2)
 SELECT to_char(d.trade_date,'YYYY-MM-DD'),b.close_price,b.volume,b.adj_factor
 FROM days d JOIN security s ON s.stock_code=$4 AND s.exchange IN ($5,$6) AND s.asset_type='STOCK'
 LEFT JOIN market_bar b ON b.stock_code=s.stock_code AND b.trade_date=d.trade_date AND b.period='day' AND b.data_version=$7
 AND d.trade_date>=s.listing_date AND (s.delisting_date IS NULL OR d.trade_date<s.delisting_date)
 ORDER BY d.trade_date`, start, end, warmup, code, canonical, exchange, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var d string
		var price, volume, factor sql.NullFloat64
		if err := rows.Scan(&d, &price, &volume, &factor); err != nil {
			return nil, err
		}
		if !price.Valid || !(price.Float64 > 0) || math.IsInf(price.Float64, 0) || !volume.Valid || volume.Float64 < 0 || math.IsNaN(price.Float64) {
			return nil, errMissingReference
		}
		if _, exists := out[d]; exists {
			return nil, errMissingReference
		}
		if volume.Float64 == 0 {
			out[d] = 0
			exclusions[d] = "SUSPENDED"
			continue
		}
		if adjustment == "pre" || adjustment == "post" {
			if !factor.Valid || !(factor.Float64 > 0) || math.IsInf(factor.Float64, 0) {
				return nil, errMissingReference
			}
			factors[d] = factor.Float64
		}
		out[d] = price.Float64
	}
	return out, rows.Err()
}
