package postgres

import (
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"fmt"
	"hash"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/lib/pq"
)

// CheckResearchCoverage uses the same calendar and versioned day bars as
// the runner. Missing rows alone are never evidence of a suspension.
func CheckResearchCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*pb.CoverageResult, error) {
	report, err := CheckResearchCoverageWithDetails(ctx, db, q)
	if err != nil {
		return nil, err
	}
	return report.CoverageResult, nil
}

type GapExample struct {
	Symbol string `json:"symbol"`
	Date   string `json:"date"`
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type CoverageDetails struct {
	TradingDigest string `json:"-"`
	*pb.CoverageResult
	SessionsProof *replaydata.Sessions `json:"-"`
	// These sets can overlap. Research exclusions must remove all missing
	// codes before testing tradability in the requested (non-warmup) range.
	MissingCodes  []string     `json:"-"`
	TradableCodes []string     `json:"-"`
	Examples      []GapExample `json:"examples,omitempty"`
}

// CheckResearchCoverageWithDetails samples at most eight missing security-days
// from the same repeatable-read snapshot as the counts. No second market scan.
func CheckResearchCoverageWithDetails(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*CoverageDetails, error) {
	return checkCoverage(ctx, db, q, false, false, false)
}
func checkCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest, verified, withOpening, strict bool) (*CoverageDetails, error) {
	return scanSnapshot(ctx, db, q, verified, withOpening, strict, nil)
}
func scanSnapshot(ctx context.Context, db *sql.DB, q *pb.CoverageRequest, verified, withOpening, strict bool, cache *previewSlot) (*CoverageDetails, error) {
	return scanWithView(ctx, db, q, verified, withOpening, strict, cache, nil, nil)
}

// CoverageRows receives the stored day bars, before any session filtering or synthesis.
type CoverageRows interface {
	BeginDays(warmupStart string) error
	StoreDay(code string, daySince2000 int, numericFields string) error
	// OpeningPrices replays the raw opening text by disjoint date ranges.
	OpeningPrices(ctx context.Context, visit func(codes []string, daysSince2000 []int64, prices []string) error) error
}

// PreviewInView uses the reference reader's MVCC snapshot. A cached coverage
// report cannot be paired with a separately loaded batch of bars.
func PreviewInView(ctx context.Context, db *sql.DB, tx *sql.Tx, q *pb.CoverageRequest, strict bool) (*CoverageDetails, error) {
	return PreviewWithRows(ctx, db, tx, q, strict, nil)
}

// PreviewWithRows streams the same source rows used by the fingerprint.
// The caller owns the read-only transaction and must discard the stream on error.
func PreviewWithRows(ctx context.Context, db *sql.DB, tx *sql.Tx, q *pb.CoverageRequest, strict bool, sink CoverageRows) (*CoverageDetails, error) {
	ctx, e := historyContext(ctx, q, strict)
	if e != nil {
		return nil, e
	}
	return scanWithView(ctx, db, q, true, true, strict, nil, tx, sink)
}
func scanWithView(ctx context.Context, db *sql.DB, q *pb.CoverageRequest, verified, withOpening, strict bool, cache *previewSlot, view *sql.Tx, sink CoverageRows) (*CoverageDetails, error) {
	out := &CoverageDetails{CoverageResult: &pb.CoverageResult{Suggestion: "核对交易日历、历史行情与预热区间后重新预检"}}
	start, e := time.Parse(time.DateOnly, q.Start)
	end, err := time.Parse(time.DateOnly, q.End)
	if db == nil || e != nil || err != nil || start.After(end) || len(q.Codes) == 0 || q.DataVersion == "" || q.Warmup < 0 {
		out.Reason = "INVALID_COVERAGE"
		return out, nil
	}
	for _, dep := range q.Required {
		if !slices.Contains([]string{"price", "volume", "amount", "adjustment"}, dep) {
			out.Reason = "DEPENDENCY_UNVERIFIED"
			return out, nil
		}
	}
	// Calendar, pool, bars and sparse-calendar evidence must agree even while
	// ingest is revising the data. Read all inputs in this transaction.
	tx := view
	if view == nil {
		tx, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
	}
	var token cacheToken
	if cache != nil && len(q.Codes) >= 1000 && q.DataVersion == "tushare-daily-raw-v1" {
		var hit *CoverageDetails
		token, hit = loadPreview(ctx, tx, q, strict)
		if hit != nil {
			return hit, nil
		}
	}
	var enough, calendarOK bool
	var dates, stampDates []string
	err = tx.QueryRowContext(ctx, `
 WITH prior AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date<$1::date ORDER BY trade_date DESC LIMIT $3),
 bounds AS (SELECT coalesce(min(trade_date),$1::date) lo,count(*) n FROM prior)
 SELECT to_char(lo,'YYYY-MM-DD'), n=$3, count(c.trade_date)=($2::date-lo+1),
 array_agg(to_char(c.trade_date,'YYYY-MM-DD') ORDER BY c.trade_date) FILTER(WHERE c.is_open),
 array_agg(c.trade_date::text ORDER BY c.trade_date) FILTER(WHERE c.is_open),
 count(*) FILTER(WHERE c.is_open AND c.trade_date>=$1)
 FROM bounds LEFT JOIN trading_calendar c ON c.trade_date BETWEEN lo AND $2::date GROUP BY lo,n`,
		q.Start, q.End, q.Warmup).Scan(&out.WarmupStart, &enough, &calendarOK, pq.Array(&dates), pq.Array(&stampDates), &out.Sessions)
	if err != nil {
		return nil, err
	}
	if enough && !calendarOK && out.Sessions > 0 {
		calendarOK, err = verifySparseCalendar(ctx, tx, out.WarmupStart, q.End)
		if err != nil {
			return nil, err
		}
	}
	if verified && len(dates) > 0 {
		out.SessionsProof, err = supplement(ctx, tx, q, out.WarmupStart)
		if err != nil {
			return nil, err
		}
	}
	v := timeline(ctx)
	if v != nil {
		if out.SessionsProof == nil {
			out.SessionsProof = &replaydata.Sessions{}
		}
		out.SessionsProof.History = &replaydata.History{SHA: v.digest}
		if sha := retiredScope(ctx); sha != "" {
			out.SessionsProof.Retired = &replaydata.Retirement{SHA: sha, Policy: "zero_recovery_stress_v1"}
		}
	}
	var stamp string
	if cache != nil && len(q.Codes) >= 1000 && out.SessionsProof != nil {
		// Future-dated revisions can become visible without a new transaction.
		err = tx.QueryRowContext(ctx, `select case when pg_is_in_recovery() or exists (
 select 1 from market_ingest.daily_revision where source='daoshare' and dataset in ('trade_cal','stk_limit','suspend_d') and visible_at>now())
 then '' else json_build_array(pg_current_snapshot()::text,pg_postmaster_start_time(),current_database(),current_user,current_schemas(true),current_setting('TimeZone'),current_setting('DateStyle'))::text end`).Scan(&stamp)
		if err != nil {
			return nil, err
		}
		if stamp != "" {
			stamp = fmt.Sprintf("%p/%s/%s", db, stamp, historyDigest(ctx))
			if v != nil {
				stamp += "/timeline-v1/" + seriesSHA(ctx)
			}
			if hit := cache.get(stamp, q, strict); hit != nil {
				return hit, nil
			}
		}
	}
	wide := withOpening && len(q.Codes) >= 1000
	// Reject a blocked strict sample before computing execution evidence.
	deferLimits := wide && strict
	var book limitBook
	if wide && !deferLimits {
		book, err = readLimits(ctx, tx, q, cache != nil)
		if err != nil {
			return nil, err
		}
	}
	if book != nil {
		if out.SessionsProof == nil {
			out.SessionsProof = &replaydata.Sessions{}
		}
		out.SessionsProof.Opening = &replaydata.Opening{}
		if digest := historyDigest(ctx); digest != "" {
			if err = attachHistory(ctx, tx, q, book, digest); err != nil {
				return nil, err
			}
			out.SessionsProof.Opening.HistorySHA = digest
		}
	}
	long := !wide && out.SessionsProof == nil && int64(len(dates))*int64(len(q.Codes)) > 2000000
	if long && sink == nil {
		err = scanLongCoverage(ctx, tx, q, out)
	} else {
		err = scanCoverageRows(ctx, tx, q, out, dates, stampDates, book, cache != nil, sink)
		// The legacy wide-in-time query does not emit a trading-only proof.
		if long {
			out.TradingDigest = ""
		}
	}
	if err != nil {
		return nil, err
	}
	if withOpening && len(dates) > 0 && book == nil && !(deferLimits && (out.Missing > 0 || !calendarOK || !enough)) {
		if err = opening(ctx, tx, q, out, sink); err != nil {
			return nil, err
		}
	}
	if err = sessionDigest(out); err != nil {
		return nil, err
	}
	if view == nil {
		err = tx.Commit()
	}
	if err != nil {
		return nil, err
	}
	switch {
	case !enough || !calendarOK || out.Sessions == 0:
		out.Reason = "CALENDAR_GAP"
		out.Examples = nil
	case out.Missing > 0:
		out.Reason = "PRICE_GAP"
	case len(out.TradableCodes) == 0:
		out.Reason = "NO_TRADABLE_SAMPLE"
	default:
		out.Ready = true
		out.Suggestion = ""
	}
	token.save(ctx, db, out)
	if stamp != "" {
		cache.put(stamp, q, strict, out)
	}
	return out, nil
}

// Scan only stored bars. The indexed lateral lookup suits narrow pools.
// For broad pools aggregate the whole range once to avoid random reads.
// One aggregate per security avoids sorting and materializing a Cartesian
// product of all days and names. Preserve PostgreSQL's numeric text (including
// scale), record quoting for arbitrary codes, and the original SQL code order.
const packedCoverage = `coalesce(string_agg((b.trade_date-date '2000-01-01')::text||'|'||
 CASE WHEN (b.open_price>0) IS NOT TRUE THEN 'open'
 WHEN (b.close_price>0) IS NOT TRUE THEN 'close'
 WHEN (b.low_price>0) IS NOT TRUE THEN 'low'
 WHEN (b.high_price>=b.low_price) IS NOT TRUE THEN 'high'
 WHEN (b.volume>=0) IS NOT TRUE THEN 'volume'
 WHEN $5 AND (b.adj_factor>0) IS NOT TRUE THEN 'adj_factor'
 WHEN $6 AND b.amount IS NULL THEN 'amount' ELSE '' END||'|'||
 CASE WHEN b.volume=0 THEN '1' ELSE '0' END||
 CASE WHEN b.amount IS NULL THEN '1' ELSE '0' END||
 substr(row(b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,b.adj_factor)::text,2),';'),'')`
const coveragePool = `WITH pool AS (
 SELECT c.code,s.id IS NOT NULL AS known,
 coalesce(to_char(s.listing_date,'YYYY-MM-DD'),'') AS first_day,
 coalesce(to_char(s.delisting_date,'YYYY-MM-DD'),'') AS last_day,
 left(row(c.code)::text,-1)||',' AS prefix,
 concat(',',s.listing_date,',',s.delisting_date,',') AS suffix
 FROM unnest($1::text[]) c(code) LEFT JOIN security s ON s.stock_code=c.code
 ) `
const coverageByCode = coveragePool + `
 SELECT p.*,bars.data FROM pool p CROSS JOIN LATERAL (
 SELECT ` + packedCoverage + ` AS data
 FROM market_bar b WHERE b.stock_code=p.code AND b.trade_date BETWEEN $2::date AND $3::date
 AND b.period='day' AND b.data_version=$4
 ) bars ORDER BY p.code`

const coverageByRange = coveragePool + `
 ,bars AS (
 SELECT b.stock_code,` + packedCoverage + ` AS data
 FROM market_bar b WHERE b.trade_date BETWEEN $2::date AND $3::date
 AND b.period='day' AND b.data_version=$4 AND b.stock_code=ANY($1::text[])
 GROUP BY b.stock_code
 )
 SELECT p.*,coalesce(bars.data,'') FROM pool p LEFT JOIN bars ON bars.stock_code=p.code ORDER BY p.code`

type dayScan struct {
	digest   hash.Hash
	examples []GapExample
	cell     string
}

// The previous fingerprint was md5(concat(md5(concat(md5(row::text))))).
// Keep one running digest per date and synthesize absent rows in pool order.
func scanCoverage(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, out *CoverageDetails, dates, stampDates []string, book limitBook, preview bool) error {
	return scanCoverageRows(ctx, tx, q, out, dates, stampDates, book, preview, nil)
}

func scanCoverageRows(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, out *CoverageDetails, dates, stampDates []string, book limitBook, preview bool, sink CoverageRows) error {
	if sink != nil {
		if err := sink.BeginDays(out.WarmupStart); err != nil {
			return err
		}
	}
	days := make([]dayScan, len(dates))
	byDate := make(map[string]*dayScan, len(days))
	indices := make([]int, len(days))
	v := timeline(ctx)
	for i := range days {
		parsed, e := time.Parse(time.DateOnly, dates[i])
		if e != nil {
			return e
		}
		if v != nil {
			indices[i] = v.dates[dates[i]]
		}
		days[i].digest = md5.New()
		byDate[strconv.FormatInt(parsed.Unix()/86400-10957, 10)] = &days[i]
	}
	query := coverageByCode
	// Select by pool size, never by financial values or future availability.
	if len(q.Codes) >= 1000 {
		query = coverageByRange
	}
	args := []any{pq.Array(q.Codes), out.WarmupStart, q.End, q.DataVersion, slices.Contains(q.Required, "adjustment"), slices.Contains(q.Required, "amount")}
	if preview && len(q.Codes) >= 1000 && historyPack(ctx, tx, q, out.WarmupStart) {
		query = coverageByPack
		args = args[:1]
	}
	replaymetrics.Add(ctx, "source_scans", 1)
	var sourceRows, sourceBytes int64
	defer func() {
		replaymetrics.Add(ctx, "source_rows", sourceRows)
		replaymetrics.Add(ctx, "source_bytes", sourceBytes)
	}()
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	supp, err := replaydata.Retired(retiredScope(ctx))
	if err != nil {
		return err
	}
	var buf []byte
	var encoded [md5.Size * 2]byte
	for rows.Next() {
		var code, first, last, prefix, suffix, packed string
		var known bool
		if err := rows.Scan(&code, &known, &first, &last, &prefix, &suffix, &packed); err != nil {
			return err
		}
		sourceBytes += int64(len(packed))
		var halts map[string]replaydata.Halt
		conflict := false
		member, retired := supp[code]
		var factors []float64
		var stops map[string]bool
		if v != nil {
			factors, stops = v.factors[code], v.stops[code]
		}
		// BSE membership is supplied by the dated stock_basic snapshot only.
		if retired && strings.HasPrefix(code, "92") {
			if _, overlap := v.members[code]; overlap || !known || member.Last != "" || first != "" && first != member.First || last != "" {
				return fmt.Errorf("BSE identity mismatch")
			}
			first = member.First
			if first > out.WarmupStart {
				s := out.SessionsProof
				if s.Listing == nil {
					s.Listing = map[string]string{}
				}
				s.Listing[code] = first
			}
			for _, bar := range member.Bars {
				if bar.Status != "single" {
					return fmt.Errorf("unsupported BSE supplement")
				}
			}
		} else if retired {
			x, ok := v.members[code]
			if !ok || x.first != member.First || x.last != member.Last {
				return fmt.Errorf("retired identity mismatch")
			}
			known = true
		}
		if v != nil {
			if x, ok := v.members[code]; ok {
				s := out.SessionsProof
				conflict = (first != "" && first != x.first) || (last != "" && last != x.last) || (s.Listing[code] != "" && s.Listing[code] != x.first)
				if x.first > out.WarmupStart {
					if s.Listing == nil {
						s.Listing = map[string]string{}
					}
					s.Listing[code] = x.first
				}
				first, last = x.first, x.last
				if last != "" && last <= q.End {
					if s.Delisting == nil {
						s.Delisting = map[string]string{}
					}
					s.Delisting[code] = last
				}
			}
		}
		if s := out.SessionsProof; s != nil {
			if first == "" {
				first = s.Listing[code]
			}
			halts = s.Halts[code]
		}
		for token := range strings.SplitSeq(packed, ";") {
			if token == "" {
				continue
			}
			date, cell, ok := strings.Cut(token, "|")
			if !ok {
				return fmt.Errorf("invalid coverage date")
			}
			sourceRows++
			if sink != nil {
				n, e := strconv.Atoi(date)
				_, flags, valid := strings.Cut(cell, "|")
				if e != nil || !valid || len(flags) < 3 || flags[len(flags)-1] != ')' {
					return fmt.Errorf("invalid coverage row")
				}
				if err := sink.StoreDay(code, n, flags[2:len(flags)-1]); err != nil {
					return err
				}
			}
			day := byDate[date]
			if day == nil {
				continue
			} // Closed session.
			if day.cell != "" {
				return fmt.Errorf("duplicate daily coverage bar")
			}
			day.cell = cell
		}
		hasGap, tradable := false, false
		for i := range days {
			d := &days[i]
			// Flags carry suspended and optional-missing bits, followed by seven numeric fields.
			gap, flags := "bar", "00,,,,,,)"
			if retired && d.cell == "" && halts[dates[i]].ID == 0 {
				if q, ok := member.Bars[dates[i]]; ok {
					d.cell = retiredCell(q, out.SessionsProof.Retired)
				}
			}
			if d.cell != "" {
				var ok bool
				gap, flags, ok = strings.Cut(d.cell, "|")
				if !ok || len(flags) < 3 {
					return fmt.Errorf("invalid coverage flags")
				}
				if book != nil && dates[i] >= q.Start {
					price, _, _ := strings.Cut(flags[2:], ",")
					book.observe(out.SessionsProof.Opening, dates[i], code, price)
				}
				d.cell = ""
			}
			buf = append(buf[:0], prefix...)
			buf = append(buf, stampDates[i]...)
			buf = append(buf, suffix...)
			buf = append(buf, flags[2:]...)
			stamp := md5.Sum(buf)
			hex.Encode(encoded[:], stamp[:])
			d.digest.Write(encoded[:])
			date := dates[i]
			if known && (date < first || last != "" && date >= last) {
				out.Unlisted++
				continue
			}
			if v != nil && known {
				h := out.SessionsProof.History
				if conflict {
					gap = "membership_conflict"
					h.Conflicts++
				} else if gap == "" {
					f := 0.0
					if a, j := factors, indices[i]; j > 0 && j < len(a) {
						f = a[j]
					}
					gap = reconcileDay(h, f, flags[2:], stops[date])
					if gap != "" {
						h.Conflicts++
					}
				}
			}
			if gap == "bar" && halts[date].ID > 0 {
				gap = ""
				flags = "10"
			}
			if !known {
				gap = "security"
			}
			if gap != "" {
				hasGap = true
				out.Missing++
				if len(d.examples) < 8 {
					reason := "INVALID_FIELD"
					switch gap {
					case "security":
						reason = "UNKNOWN_SECURITY"
					case "bar":
						reason = "MISSING_BAR"
					case "amount":
						reason = "MISSING_AMOUNT"
					case "adj_factor":
						reason = "INVALID_ADJUSTMENT"
					}
					d.examples = append(d.examples, GapExample{code, date, gap, reason})
				}
				continue
			}
			if flags[0] == '1' {
				out.Suspended++
			} else if date >= q.Start {
				tradable = true
			}
			if flags[1] == '1' {
				out.OptionalMissing++
			}
		}
		if hasGap {
			out.MissingCodes = append(out.MissingCodes, code)
		}
		if tradable {
			out.TradableCodes = append(out.TradableCodes, code)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	out.MissingCodes = slices.Compact(out.MissingCodes)
	out.TradableCodes = slices.Compact(out.TradableCodes)
	fingerprint := md5.New()
	trading := md5.New()
	for i, day := range days {
		hex.Encode(encoded[:], day.digest.Sum(nil))
		fingerprint.Write(encoded[:])
		if dates[i] >= q.Start {
			trading.Write([]byte(dates[i]))
			trading.Write(encoded[:])
		}
		out.Examples = append(out.Examples, day.examples[:min(8-len(out.Examples), len(day.examples))]...)
	}
	out.TradingDigest = hex.EncodeToString(trading.Sum(nil))
	out.Fingerprint = hex.EncodeToString(fingerprint.Sum(nil))
	return nil
}

// Some installations materialize only open days. Require one authoritative
// boolean per calendar date and exact agreement on all open days. Never fill
// a missing session, infer weekends, or manufacture a price bar.
func verifySparseCalendar(ctx context.Context, db *sql.Tx, start, end string) (bool, error) {
	var ok bool
	replaymetrics.Add(ctx, "supplement_queries", 1)
	err := db.QueryRowContext(ctx, `SELECT to_regclass('market_ingest.daily_revision') IS NOT NULL
 AND to_regclass('market_ingest.daily_revision_row') IS NOT NULL`).Scan(&ok)
	if err != nil || !ok {
		return false, err
	}
	if start < "2020-01-01" {
		var paired bool
		replaymetrics.Add(ctx, "supplement_queries", 1)
		if e := db.QueryRowContext(ctx, "select to_regclass('bao_history_v1.hs300_pair') is not null").Scan(&paired); e != nil {
			return false, e
		}
		if paired {
			replaymetrics.Add(ctx, "supplement_queries", 1)
			e := db.QueryRowContext(ctx, `SELECT count(*)=least($2::date,date '2019-12-31')-$1::date+1 AND
            bool_and(h.is_open=coalesce(c.is_open,false)) FROM bao_history_v1.hs300_pair h LEFT JOIN trading_calendar c USING(trade_date)
            WHERE h.trade_date BETWEEN $1::date AND least($2::date,date '2019-12-31')`, start, end).Scan(&ok)
			if e != nil {
				return false, e
			}
			if ok {
				if end < "2020-01-01" {
					return true, nil
				}
				start = "2020-01-01"
			}
		}
	}
	replaymetrics.Add(ctx, "supplement_queries", 1)
	err = db.QueryRowContext(ctx, `
 WITH latest AS MATERIALIZED (
 SELECT DISTINCT ON(trade_date) trade_date,id,withdrawn
 FROM market_ingest.daily_revision
 WHERE source='daoshare' AND dataset='trade_cal' AND visible_at<=now()
 AND trade_date BETWEEN $1::date AND $2::date
 ORDER BY trade_date,visible_at DESC,id DESC
 ), evidence AS (
 SELECT l.trade_date,l.withdrawn,o.payload->'is_open' AS opened,c.is_open
 FROM latest l
 LEFT JOIN LATERAL (SELECT payload FROM market_ingest.daily_revision_row
 WHERE revision_id=l.id LIMIT 2) o ON true
 LEFT JOIN trading_calendar c ON c.trade_date=l.trade_date
 )
 SELECT count(DISTINCT trade_date)=$2::date-$1::date+1 AND count(*)=count(DISTINCT trade_date)
 AND coalesce(bool_and(withdrawn IS FALSE AND opened IS NOT DISTINCT FROM to_jsonb(coalesce(is_open,false))),false)
 FROM evidence`, start, end).Scan(&ok)
	return ok, err
}

// Only accelerate preview. The submit verifier deliberately reads the source.
func historyPack(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, start string) bool {
	if start != "2019-10-09" || q.End != "2025-12-31" || q.DataVersion != "tushare-daily-raw-v1" || !slices.Contains(q.Required, "amount") || slices.Contains(q.Required, "adjustment") {
		return false
	}
	if _, err := tx.ExecContext(ctx, "SAVEPOINT pack_check"); err != nil {
		return false
	}
	defer tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT pack_check")
	var valid bool
	err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT FROM replay_pack.dirty) AND
 (SELECT n FROM replay_pack.ready)=(SELECT count(*) FROM replay_pack.bars)
 AND 'market_bar'::regclass='public.market_bar'::regclass
 AND (SELECT count(*) FROM pg_trigger WHERE tgrelid='public.market_bar'::regclass
 AND tgname IN ('pack_append','pack_modify','pack_remove','pack_clear') AND tgenabled IN ('O','A')
 AND tgfoid='replay_pack.expire()'::regprocedure)=4`).Scan(&valid)
	return err == nil && valid
}

const coverageByPack = coveragePool + `
 SELECT p.*,coalesce(b.data,'') FROM pool p LEFT JOIN replay_pack.bars b ON b.code=p.code ORDER BY p.code`
