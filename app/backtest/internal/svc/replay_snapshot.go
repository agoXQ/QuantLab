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
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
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

func PrepareSnapshot(ctx context.Context, db snapshotReader, j *job.BacktestJob, adjustment string, sources ...library.IndicatorSource) (research.Report, string, error) {
	return snapshotPolicy(research.AnalyzeThrough).prepare(ctx, db, j, adjustment, sources...)
}
func (policy snapshotPolicy) prepare(ctx context.Context, db snapshotReader, j *job.BacktestJob, adjustment string, sources ...library.IndicatorSource) (research.Report, string, error) {
	j.Config.ResearchIndex = false
	original := *j
	r, why, err := policy.prepareSnapshot(ctx, db, j, adjustment, false, sources...)
	if err != nil || why != "" {
		j.Config.ReplayData = nil
	}
	if len(r.Windows) == 0 && err == nil && db != nil && (strings.HasSuffix(why, "_GAP") || strings.Contains(why, "_GAP:")) && why != "ACCOUNT_GAP" {
		r.Windows, err = policy.dependencyWindows(ctx, db, original, adjustment, why, sources...)
	}
	return r, why, err
}

// Diagnostics never authorize a shorter run. Repeat the same dependency checks
// on subranges, including their own warmup, under the caller's pinned view.
func (policy snapshotPolicy) dependencyWindows(ctx context.Context, db snapshotReader, original job.BacktestJob, adjustment, reason string, sources ...library.IndicatorSource) ([]research.DependencyWindow, error) {
	rows, err := db.QueryContext(ctx, `select trade_date from trading_calendar where is_open and trade_date between $1 and $2 order by trade_date`, original.Range.Start.Format(time.DateOnly), original.Range.End.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var days []time.Time
	for rows.Next() {
		var day time.Time
		if err := rows.Scan(&day); err != nil {
			return nil, err
		}
		days = append(days, day)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []research.DependencyWindow
	budget := 64
	var visit func([]time.Time, string) error
	visit = func(span []time.Time, why string) error {
		if len(span) == 0 {
			return nil
		}
		first, last := span[0], span[len(span)-1]
		if why == "" {
			if budget == 0 {
				why = "UNCHECKED"
			} else {
				budget--
				c := original
				c.Range.Start, c.Range.End = first, last
				_, why, err = policy.prepareSnapshot(ctx, db, &c, adjustment, false, sources...)
				if err != nil {
					return err
				}
			}
		}
		if why != "" && why != "UNCHECKED" && len(span) > 1 {
			mid := len(span) / 2
			if e := visit(span[:mid], ""); e != nil {
				return e
			}
			return visit(span[mid:], "")
		}
		if n := len(out); n > 0 && out[n-1].Reason == why {
			out[n-1].End = last.Format(time.DateOnly)
		} else {
			out = append(out, research.DependencyWindow{Start: first.Format(time.DateOnly), End: last.Format(time.DateOnly), Reason: why})
		}
		return nil
	}
	err = visit(days, reason)
	return out, err
}

func (policy snapshotPolicy) prepareSnapshot(ctx context.Context, db snapshotReader, j *job.BacktestJob, adjustment string, legacy bool, sources ...library.IndicatorSource) (research.Report, string, error) {
	j.Config.ReplayData = nil
	r, reason := policy.prepareResearch(ctx, j, adjustment, legacy)
	if r.RunFilter && db != nil && !j.Range.Start.IsZero() {
		var first sql.NullString
		if err := db.QueryRowContext(ctx, "select min(trade_date)::text from trading_calendar where is_open and trade_date between $1 and $2", j.Range.Start.Format(time.DateOnly), j.Range.End.Format(time.DateOnly)).Scan(&first); err != nil {
			return r, "", err
		}
		if !first.Valid {
			r.Ready = false
			return r, "DEPENDENCY_UNVERIFIED", nil
		}
		j.Config.FilterStart = first.String
	}
	needsStart, _, why := requiredInputs(r, reason)
	if why != "" {
		return r, why, nil
	}
	if r.RunFilter && !needsStart {
		_, width, err := filterPrefix(ctx, db, j.Config.FilterStart, j.Universe, r.Bars)
		if err != nil {
			return r, "", err
		}
		j.Config.LookbackBars = max(j.Config.LookbackBars, width)
	}
	return loadExecutionSnapshot(ctx, db, j, adjustment, r, needsStart, false, legacy, sources...)
}
func requiredInputs(r research.Report, reason string) (bool, bool, string) {
	needsStart, needsFields := false, false
	if reason != "" && len(r.Issues) == 0 {
		return false, false, reason
	}
	for _, field := range r.Fields {
		if strings.HasPrefix(field, "snapshot:") {
			needsFields = true
		}
	}
	for _, issue := range r.Issues {
		if issue.Reason == "STATE_HISTORY_REQUIRED" && research.CapabilityFor(issue.Function).Backtest {
			needsStart = true
			continue
		}
		if issue.Deferred || issue.Reason != "DEPENDENCY_UNVERIFIED" || !needsFields || research.CapabilityFor(issue.Function).Requires != "verified_daily_inputs" {
			return false, false, reason
		}
	}
	return needsStart, needsFields, ""
}
func loadExecutionSnapshot(ctx context.Context, db snapshotReader, j *job.BacktestJob, adjustment string, r research.Report, needsStart, forwardDay, legacy bool, sources ...library.IndicatorSource) (research.Report, string, error) {
	_, needsFields, _ := requiredInputs(r, "")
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
	if !needsFields && !needsStart && len(r.References) == 0 {
		return r, "", nil
	}
	if db == nil || j.DataVersion == "" || len(j.Universe) == 0 {
		return deny("DEPENDENCY_UNVERIFIED")
	}
	data := &replaydata.Snapshot{Version: j.DataVersion}
	start, end := j.Range.Start.Format(time.DateOnly), j.Range.End.Format(time.DateOnly)
	var err error
	j.Config.Adjustment = Adjustment(adjustment)
	j.Config.RequiresAmount = slices.Contains(r.Fields, "amount")
	j.Config.DependencyDigest = r.Digest
	j.Config.LookbackBars = max(j.Config.LookbackBars, r.Bars)
	if needsStart {
		ids, err := snapshotListings(ctx, db, j.Universe, frontier, start, legacy)
		if err != nil {
			return r, "", err
		}
		data.HistoryStart = map[string]string{}
		data.Identity = map[string]int64{}
		earliest := start
		for _, code := range j.Universe {
			id, ok := ids[code]
			if !ok || id.first == "" || id.first > end {
				if forwardDay {
					return deny("HISTORY_START:" + code)
				}
				return deny("DEPENDENCY_UNVERIFIED")
			}
			data.HistoryStart[code] = id.first
			if id.last != "" {
				if data.HistoryEnd == nil {
					data.HistoryEnd = map[string]string{}
				}
				data.HistoryEnd[code] = id.last
			}
			data.Identity[code] = id.revision
			earliest = min(earliest, id.first)
		}
		var verified int
		var missingCode string
		codes, dates := []string{}, []string{}
		for code, day := range data.HistoryStart {
			codes = append(codes, code)
			dates = append(dates, day)
		}
		if err = db.QueryRowContext(ctx, `select count(distinct b.stock_code),coalesce(min(t.code) filter(where b.stock_code is null),'') from unnest($1::text[],$2::date[]) t(code,d)
 left join trading_calendar c on c.trade_date=t.d and c.is_open left join market_bar b on b.trade_date=c.trade_date and b.stock_code=t.code and b.period='day' and b.data_version=$3 and b.volume>0`, pq.Array(codes), pq.Array(dates), j.DataVersion).Scan(&verified, &missingCode); err != nil {
			return r, "", err
		}
		prefixSize := 0
		if verified != len(j.Universe) {
			if needsFields || len(r.References) > 0 || j.Config.Adjustment != "none" {
				return deny("DEPENDENCY_UNVERIFIED")
			}
			var valid bool
			earliest, prefixSize, valid, err = attachPrefix(ctx, db, data, ids, start)
			if err != nil {
				return r, "", err
			}
			if !valid {
				if forwardDay {
					return deny("HISTORY_START:" + missingCode)
				}
				return deny("DEPENDENCY_UNVERIFIED")
			}
		}
		var prior, span int
		err = db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE trade_date<$2::date),count(*) FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $3`, earliest, start, end).Scan(&prior, &span)
		if err != nil {
			return r, "", err
		}
		if span <= 0 || span+prefixSize > 10000 {
			return deny("DEPENDENCY_UNVERIFIED")
		}
		// Keep the entire proved prefix across replay chunks. Request only the
		// pre-start portion from coverage, never post-start bars as warmup.
		j.Config.LookbackBars = max(span+prefixSize, r.Bars)
		data.Warmup = prior

	}
	var targets []string
	for _, field := range r.Fields {
		if strings.HasPrefix(field, "snapshot:extended:") {
			var why string
			targets, why, err = freezeExtended(ctx, db, j, data, &r, r.Bars, frontier, legacy)
			if err != nil {
				return r, "", err
			}
			if why != "" {
				return deny(why)
			}
			break
		}
	}
	for _, f := range r.Fields {
		if len(targets) > 0 || strings.HasPrefix(f, "snapshot:CALCSTOCKINDEX:") {
			why, e := freezeIndicators(ctx, db, j, data, frontier, r.Bars, sources, targets)
			if e != nil {
				return r, "", e
			}
			if why != "" {
				return deny(why)
			}
			break
		}
	}
	if needsFields {
		data.Adjustment = j.Config.Adjustment
		why, e := freezeInputs(ctx, db, j, data, r.Fields, r.Bars, frontier)
		if e != nil {
			return r, "", e
		}
		if why != "" {
			return deny(why)
		}
	}
	if len(r.References) > 0 {
		var err error
		warmup := j.Config.LookbackBars
		if forwardDay {
			warmup = max(0, warmup-1)
		} // The reference query includes today separately.
		if needsStart {
			warmup = data.Warmup
		} else if r.Version == "daily-dependencies-v8" {
			// Bars includes the decision day. Keep the base strategy's broader
			// lookback independent from the reference input window.
			warmup = max(0, r.Bars-1)
			if r.RunFilter {
				warmup = max(warmup, j.Config.LookbackBars-1)
			}
		}
		data.References = map[string]map[string]float64{}
		data.Adjustment = j.Config.Adjustment
		for _, key := range r.References {
			var quotes map[string]float64
			exclusions := map[string]string{}
			factors := map[string]float64{}
			if strings.HasPrefix(key, "index:") {
				if frontier == 0 {
					if legacy {
						return deny("REFERENCE_UNVERIFIED")
					}
					// No published version exists to check individual quotes.
					// Preserve the preflight contract and identify the requested interval.
					detail := key + " · " + start + " 至 " + end + " 缺可核验的指数行情版本，请补齐后重试"
					r.Issues = append(r.Issues, research.Issue{Function: "INDEX_CLOSE", Reason: "REFERENCE_UNVERIFIED", Detail: detail})
					return deny("DEPENDENCY_UNVERIFIED")
				}
				quotes, err = loadIndex(ctx, db, frontier, strings.TrimPrefix(key, "index:"), start, end, warmup, exclusions, j.Config.ResearchIndex, legacy)
				if err == nil && !legacy && len(exclusions) > 0 {
					windows, failure := referenceWindows(quotes, exclusions, start, r.Bars, needsStart)
					if failure != "" {
						if !needsFields && !needsStart && len(r.References) == 1 {
							r.Windows = windows
						}
						missing := ""
						for d, why := range exclusions {
							if why != "MARKET_CLOSED" && (missing == "" || d < missing) {
								missing = d
							}
						}
						if missing == "" {
							missing = start
						}
						detail := key + " · " + missing + " 缺有效指数报价，请补齐后重试"
						r.Issues = append(r.Issues, research.Issue{Function: "INDEX_CLOSE", Reason: failure + ":" + key, Detail: detail})
						if forwardDay {
							return deny("REFERENCE_GAP:" + detail)
						}
						return deny(failure)
					}
				}
				if err == nil && legacy && j.Config.ResearchIndex {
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
				qualified := strings.TrimPrefix(key, "equity:")
				code, _, _ := strings.Cut(qualified, ".")
				ids, e := snapshotListings(ctx, db, []string{code}, frontier, start, legacy)
				if e != nil {
					return r, "", e
				}
				id, ok := ids[code]
				if !ok || id.symbol != qualified {
					return deny("REFERENCE_GAP")
				}
				if data.Identity == nil {
					data.Identity = map[string]int64{}
				}
				data.Identity[code] = id.revision
				quotes, err = loadEquity(ctx, db, qualified, start, end, warmup, j.DataVersion, j.Config.Adjustment, exclusions, factors, id)
			}
			if forwardDay && (errors.Is(err, errMissingReference) || (err == nil && len(quotes) == 0)) {
				return deny("REFERENCE_GAP:" + key)
			}
			if errors.Is(err, errMissingReference) {
				var gap *referenceGap
				if errors.As(err, &gap) {
					r.Issues = append(r.Issues, research.Issue{Function: "SECURITY", Reason: "REFERENCE_GAP", Detail: key + " · " + gap.day + " 缺有效历史行情，补齐后重新预检"})
				}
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
		// A single forward session may be legitimately suppressed (e.g. suspension).
		// Missing observations already failed in loadIndex/loadEquity.
		if !usable && !forwardDay {
			return deny("REFERENCE_GAP")
		}
		if !needsStart && prior < r.Bars-1 {
			if forwardDay {
				return deny("REFERENCE_GAP:" + strings.Join(r.References, "、") + " 预热窗口不足")
			}
			return deny("REFERENCE_WARMUP_GAP")
		}
	}
	r.Ready = true
	r.Issues = []research.Issue{}
	j.Config.ReplayData = data
	return r, "", nil
}

// Evaluate all trading days in one pass. The execution adapter aligns the
// extra leading bar, but an N-bar decision requires only N-1 prior quotes.
func referenceWindows(quotes map[string]float64, exclusions map[string]string, start string, bars int, fromListing bool) ([]research.DependencyWindow, string) {
	days := make([]string, 0, len(quotes))
	for day := range quotes {
		days = append(days, day)
	}
	slices.Sort(days)
	var out []research.DependencyWindow
	failure := ""
	prior := 0
	broken := false
	for _, day := range days {
		reason := exclusions[day]
		if reason == "MARKET_CLOSED" {
			continue
		}
		why := ""
		if reason != "" {
			why = "REFERENCE_" + reason + "_GAP"
			prior = 0
			broken = true
		} else {
			if prior < bars-1 || (fromListing && broken) {
				why = "REFERENCE_WARMUP_GAP"
			}
			prior++
		}
		if day < start {
			continue
		}
		if failure == "" && why != "" {
			failure = why
		}
		if n := len(out); n > 0 && out[n-1].Reason == why {
			out[n-1].End = day
		} else {
			out = append(out, research.DependencyWindow{Start: day, End: day, Reason: why})
		}
	}
	return out, failure
}

var errMissingReference = errors.New("missing index observation")

func loadIndex(ctx context.Context, db snapshotReader, frontier int64, code, start, end string, warmup int, exclusions map[string]string, research, legacy bool) (map[string]float64, error) {
	cutoff := "23:59:59.999999"
	if legacy {
		cutoff = "15:00"
	}
	var explicit *time.Time
	if exact, ok := domain.DailyCutoff(ctx); ok {
		explicit = &exact
	}
	rows, err := db.QueryContext(ctx, `
 WITH prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 days AS (SELECT trade_date FROM prior UNION ALL SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $2),
 published AS (
 SELECT DISTINCT ON(r.trade_date,r.dataset) r.trade_date,r.dataset,r.id,r.withdrawn,r.revision_scope
 FROM market_ingest.daily_revision r JOIN days d ON d.trade_date=r.trade_date
 WHERE r.source='daoshare' AND (r.dataset IN ('index_daily','index_daily_major') OR ($8 AND r.dataset IN ('bao_index_close','bao_index_close/'||$5))) AND r.id<=$4
 AND r.visible_at<=least((r.trade_date+$7::time) AT TIME ZONE 'Asia/Shanghai',$9::timestamptz)
 ORDER BY r.trade_date,r.dataset,r.visible_at DESC,r.id DESC)
 SELECT to_char(d.trade_date,'YYYY-MM-DD'),bool_or(p.withdrawn),bool_or(p.revision_scope<>'full'),min((o.payload->>'close')::float8),max((o.payload->>'close')::float8),
 EXISTS (SELECT 1 FROM market_ingest.daily_revision r JOIN market_ingest.daily_revision_row x ON x.revision_id=r.id
 WHERE r.trade_date=d.trade_date AND r.source='daoshare' AND r.id<=$4 AND NOT r.withdrawn AND (r.dataset IN ('index_daily','index_daily_major') OR ($8 AND r.dataset IN ('bao_index_close','bao_index_close/'||$5)))
 AND x.object_code=$5 AND r.visible_at>least((r.trade_date+$7::time) AT TIME ZONE 'Asia/Shanghai',$9::timestamptz)),
 (SELECT NOT r.withdrawn AND r.revision_scope='full' AND (SELECT x.payload->'is_open'='false'::jsonb FROM market_ingest.daily_revision_row x WHERE x.revision_id=r.id AND x.object_code=$6) FROM market_ingest.daily_revision r
 WHERE r.trade_date=d.trade_date AND r.source='daoshare' AND r.id<=$4 AND r.dataset='trade_cal'
 AND r.visible_at<=least((r.trade_date+$7::time) AT TIME ZONE 'Asia/Shanghai',$9::timestamptz) ORDER BY r.visible_at DESC,r.id DESC LIMIT 1)
 FROM days d LEFT JOIN published p ON p.trade_date=d.trade_date
 LEFT JOIN market_ingest.daily_revision_row o ON o.revision_id=p.id AND NOT p.withdrawn AND p.revision_scope='full' AND o.object_code=$5
 GROUP BY d.trade_date ORDER BY d.trade_date`, start, end, warmup, frontier, code, map[string]string{"SH": "SSE", "SZ": "SZSE"}[strings.Split(code, ".")[1]], cutoff, !legacy, explicit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	quotes := map[string]float64{}
	for rows.Next() {
		var date string
		var lo, hi sql.NullFloat64
		var late bool
		var closed, withdrawn, partial sql.NullBool
		if err := rows.Scan(&date, &withdrawn, &partial, &lo, &hi, &late, &closed); err != nil {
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
		if !legacy && (!lo.Valid || !hi.Valid || lo.Float64 != hi.Float64 || lo.Float64 <= 0 || math.IsInf(lo.Float64, 0)) {
			reason := "MISSING"
			switch {
			case lo.Valid:
				reason = "SOURCE_CONFLICT"
			case withdrawn.Bool:
				reason = "WITHDRAWN"
			case partial.Bool:
				reason = "PARTIAL"
			case late:
				reason = "NOT_PUBLISHED"
			}
			exclusions[date] = reason
			quotes[date] = 0
			continue
		}
		if !lo.Valid && (withdrawn.Bool || partial.Bool) {
			return nil, errMissingReference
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
type referenceGap struct{ day string }

func (g *referenceGap) Error() string { return errMissingReference.Error() + " " + g.day }
func (g *referenceGap) Unwrap() error { return errMissingReference }

func loadEquity(ctx context.Context, db snapshotReader, qualified, start, end string, warmup int, version, adjustment string, exclusions map[string]string, factors map[string]float64, id listing) (map[string]float64, error) {
	code, exchange, _ := strings.Cut(qualified, ".")
	canonical := map[string]string{"SH": "SSE", "SZ": "SZSE", "BJ": "BSE"}[exchange]
	if canonical == "" {
		return nil, errMissingReference
	}
	listing, err := listingCTE(ctx, db)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, listing+`
 , prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 days AS (SELECT trade_date FROM prior UNION ALL SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN $1 AND $2)
 SELECT to_char(d.trade_date,'YYYY-MM-DD'),b.close_price,b.volume,b.adj_factor
 FROM days d JOIN listed s ON s.stock_code=$4 AND s.exchange IN ($5,$6)
 LEFT JOIN market_bar b ON b.stock_code=s.stock_code AND b.trade_date=d.trade_date AND b.period='day' AND b.data_version=$7
 AND d.trade_date>=$8::date AND (nullif($9,'') IS NULL OR d.trade_date<nullif($9,'')::date)
 ORDER BY d.trade_date`, start, end, warmup, code, canonical, exchange, version, id.first, id.last)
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
			return nil, &referenceGap{d}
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

// Execution planning and snapshot admission use the same dependency rules.
func executionRequirements(ctx context.Context, j *job.BacktestJob, adjustment string) (research.Report, bool, string) {
	r, reason := PrepareResearch(ctx, j, adjustment)
	history, _, why := requiredInputs(r, reason)
	if why != "" {
		return r, false, why
	}
	j.Config.Adjustment = Adjustment(adjustment)
	j.Config.RequiresAmount = slices.Contains(r.Fields, "amount")
	j.Config.DependencyDigest = r.Digest
	return r, history, ""
}
