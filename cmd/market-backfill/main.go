// market-backfill stages DaoShare observations in the market database.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	_ "github.com/lib/pq"
)

const (
	endpoint             = "https://teajoin.com"
	defaultBackfillStart = "2020-01-01"
)

var indexCodes = []string{"000001.SH", "000300.SH", "399001.SZ", "399006.SZ"}
var supplementalIndexCodes = []string{"000688.SH", "899050.BJ", "399107.SZ", "399102.SZ"}

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	last := now
	if now.Hour() < 19 {
		last = last.AddDate(0, 0, -1)
	}
	window := flag.String("history-window", "", "scheduled history guard: chart or market")
	mode := flag.String("mode", "incremental", "backfill, incremental, forward-calendar or coverage")
	startArg := flag.String("start", "", "first calendar date, YYYY-MM-DD (backfill defaults to "+defaultBackfillStart+")")
	endArg := flag.String("end", last.Format(time.DateOnly), "last calendar date, YYYY-MM-DD")
	requested := flag.String("datasets", "daily,index_daily,daily_basic,fund_daily,etf_share_size,dc_daily,dc_index,dc_member,stock_basic,etf_basic,moneyflow_mkt_dc,moneyflow_ind_dc,moneyflow_dc,bak_daily,stk_limit,stock_st,suspend_d", "comma-separated API names")
	maxSessions := flag.Int("max-sessions", 0, "historical batch size per dataset; 0 processes the whole range")
	repairDays := flag.Int("repair-days", 45, "look back this many calendar days for missing incremental batches")
	refresh := flag.Int("refresh-days", 7, "recent calendar days refreshed by incremental runs")
	interval := flag.Duration("request-interval", 300*time.Millisecond, "minimum interval between calls")
	budget := flag.Int("daily-request-budget", 7800, "persisted daily request budget for this loader")
	timeout := flag.Duration("timeout", 12*time.Hour, "whole job timeout")
	asOfCoverage := flag.String("coverage-as-of", "", "visibility cutoff (RFC3339 or YYYY-MM-DD); defaults to now")
	snapshotCoverage := flag.String("coverage-snapshot", "", "fixed daily snapshot ID; defaults to latest")
	afterCoverage := flag.String("coverage-after", "", "return dates strictly after this date")
	limitCoverage := flag.Int("coverage-limit", 100, "maximum number of dates per dataset")
	addBreadth := flag.Bool("breadth-indices", false, "also refresh CSI 500 and CSI 1000 daily prices and constituents")
	repair := flag.Bool("repair-factor", false, "verify and append one corrected daily factor revision")
	appendOnly := flag.Bool("append-session", false, "only missing execution evidence on a single existing open date")
	archiveDir := flag.String("archive-dir", "", "stage missing dates without changing live revisions")
	monthly := flag.Bool("formula-monthly", false, "refresh the full month preceding the 45-day repair window")
	reportLimit := flag.Int("report-symbols", 120, "max securities per report queue run, 1..120")
	flag.Parse()
	if *reportLimit < 1 || *reportLimit > 120 {
		return errors.New("invalid report-symbols")
	}
	if *monthly {
		if *requested != "formula_daily" || *mode != "incremental" || *startArg != "" {
			return errors.New("monthly refresh requires formula_daily incremental")
		}
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -2, 0)
		*startArg = first.Format(time.DateOnly)
		*endArg = first.AddDate(0, 1, -1).Format(time.DateOnly)
	}
	formulaMode := *requested == "formula_daily" || *requested == "formula_reports"
	if formulaMode {
		*budget = min(*budget, 6500)
		if *mode == "backfill" {
			if *maxSessions == 0 {
				*maxSessions = 120
			}
			*maxSessions = min(*maxSessions, 120)
		}
	}
	if *addBreadth || *requested == "formula_daily" {
		enableBreadthIndices()
	}
	audit := os.Getenv("CHART_AUDIT_ONLY")
	revision := os.Getenv("CHART_REPAIR_REVISION")
	if audit != "" || revision != "" {
		if *mode != "incremental" || *startArg == "" || *addBreadth || *appendOnly || *archiveDir != "" || !marketingest.RepairDataset(*requested) || (audit != "" && (audit != "1" || revision != "")) || (revision != "" && *startArg != *endArg) {
			return errors.New("invalid chart audit or single-day repair selection")
		}
	}
	if *repair && (*mode != "backfill" || *requested != "adj_factor" || *startArg == "" || *startArg != *endArg || *appendOnly || *archiveDir != "" || *addBreadth || *window != "") {
		return errors.New("repair requires one adj_factor date in backfill mode")
	}
	if *mode == "coverage" {
		return showCoverage(*requested, *startArg, *endArg, *asOfCoverage, *snapshotCoverage, *afterCoverage, *limitCoverage, now)
	}

	end, err := time.Parse(time.DateOnly, *endArg)
	if err != nil || end.Format(time.DateOnly) > last.Format(time.DateOnly) {
		return errors.New("invalid end date or end exceeds the publication cutoff")
	}
	var start time.Time
	switch *mode {
	case "backfill":
		start, err = time.Parse(time.DateOnly, defaultBackfillStart)
	case "forward-calendar":
		start = end
	case "incremental":
		if *refresh < 1 || *repairDays < *refresh {
			return errors.New("repair-days must be at least refresh-days, and refresh-days must be positive")
		}
		start = end.AddDate(0, 0, 1-*refresh)
	default:
		return errors.New("mode must be backfill or incremental")
	}
	if *startArg != "" {
		start, err = time.Parse(time.DateOnly, *startArg)
	}
	if err != nil || start.After(end) || *budget < 1 || *interval < 200*time.Millisecond || *timeout <= 0 || *maxSessions < 0 || (*maxSessions > 0 && *mode != "backfill") {
		return errors.New("invalid sync arguments")
	}
	if *window != "" {
		if *mode != "backfill" || *maxSessions < 1 || *maxSessions > 120 || *budget > 6500 {
			return errors.New("invalid scheduled history limits")
		}
		if err := checkWindow(*window, now); err != nil {
			return err
		}
	}
	archiveClose := *requested == marketingest.BaoClose
	if archiveClose && (*window != "" || *maxSessions != 0 || *addBreadth || *archiveDir != "" || *repair || *appendOnly || *startArg == "") {
		return errors.New("close archive requires an explicit uncapped session range")
	}
	apis, err := parseDatasets(*requested)
	if err != nil {
		return err
	}
	key, dsn := os.Getenv("DAOSHARE_API_KEY"), os.Getenv("MARKET_SYNC_DSN")
	if (key == "" && audit == "" && !archiveClose) || dsn == "" {
		return errors.New("DAOSHARE_API_KEY and MARKET_SYNC_DSN are required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("invalid market database connection")
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	if err := db.PingContext(ctx); err != nil {
		return errors.New("cannot connect to market database")
	}
	open := marketingest.Open
	if audit != "" || revision != "" {
		open = marketingest.OpenExisting
	}
	if *repair || *appendOnly || *archiveDir != "" {
		if *mode != "backfill" || (*archiveDir == "" && !start.Equal(end)) || (*appendOnly && *archiveDir != "") || *window != "" || *addBreadth {
			return errors.New("single history date required")
		}
		for _, a := range apis {
			if a != "stk_limit" && a != "suspend_d" && a != "adj_factor" {
				return errors.New("not execution evidence")
			}
		}
		open = marketingest.OpenExisting
	}
	store, err := open(ctx, db, "daoshare")
	if err != nil {
		return err
	}
	defer store.Close()
	if archiveClose {
		return publishArchive(ctx, db, store, start, end)
	}
	if audit != "" {
		return auditChartDays(ctx, store, *requested, start, end, os.Stdout)
	}
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	client, err := tushare.NewClient(key,
		tushare.WithEndpoint(endpoint), tushare.WithHTTPClient(httpClient),
		tushare.WithRequestInterval(*interval),
		tushare.WithBeforeRequest(func(ctx context.Context) error {
			if formulaMode {
				if err := checkFormulaDisk(); err != nil {
					cancel()
					return err
				}
			}
			if *window != "" {
				if err := checkHistoryResources(*window); err != nil {
					// Halt the entire run without marking a provider failure or consuming quota.
					cancel()
					return err
				}
			}
			return store.Reserve(ctx, *budget)
		}),
	)
	if err != nil {
		return err
	}

	if *mode == "forward-calendar" {
		return (source{client: client}).schedule(ctx, store, now)
	}
	refreshStart := start
	if *mode == "incremental" && *startArg == "" {
		start = end.AddDate(0, 0, 1-*repairDays)
		lastLoaded, err := store.LastLoadedDates(ctx, end)
		if err != nil {
			return err
		}
		for _, api := range apis {
			if api == "index_weight" {
				api = "index_weight_month"
			}
			if date, ok := lastLoaded[api]; !formulaMode && ok && date.AddDate(0, 0, 1).Before(start) {
				start = date.AddDate(0, 0, 1)
			}
		}
	}
	provider := source{client: client, formula: formulaMode, reportLimit: *reportLimit}
	if revision != "" {
		id, e := strconv.ParseInt(revision, 10, 64)
		if e != nil || id < 0 {
			return errors.New("invalid chart repair revision")
		}
		if e = repairChartDay(ctx, provider, store, *requested, start, id); e != nil {
			return errors.New(strings.ReplaceAll(e.Error(), key, "[redacted]"))
		}
		return nil
	}
	if *repair {
		rows, err := provider.onDay(ctx, "adj_factor", start)
		if err != nil {
			return err
		}
		changed, err := verifyFactorRepair(ctx, db, start, rows)
		if err != nil {
			return err
		}
		if !changed {
			log.Print("factor revision unchanged")
			return nil
		}
		return store.Save(ctx, "adj_factor", start, rows)
	}
	if *archiveDir != "" {
		return archiveDays(ctx, db, provider, *archiveDir, start, end, apis)
	}
	if *appendOnly {
		for _, api := range apis {
			var missing bool
			err = db.QueryRowContext(ctx, `SELECT is_open AND NOT EXISTS(SELECT FROM market_ingest.daily_revision WHERE source='daoshare' AND trade_date=$1 AND dataset=$2)
 AND NOT EXISTS(SELECT FROM market_ingest.batch WHERE source='daoshare' AND trade_date=$1 AND dataset=$2)
 FROM trading_calendar WHERE trade_date=$1`, start, api).Scan(&missing)
			if err != nil {
				return err
			}
			if !missing {
				continue
			}
			rows, e := provider.onDay(ctx, api, start)
			if e != nil {
				return e
			}
			if api != "suspend_d" && len(rows) < 3000 {
				return errors.New("incomplete market session")
			}
			if e = store.Save(ctx, api, start, rows); e != nil {
				return e
			}
			log.Printf("appended %s %s rows=%d", api, start.Format(time.DateOnly), len(rows))
		}
		return nil
	}
	if *mode == "incremental" && *startArg == "" {
		provider.periodsFrom = end.AddDate(0, -7, 0)
	}
	err = synchronize(ctx, provider, store, apis, start, end, refreshStart, *mode == "backfill", *maxSessions)
	if *mode == "backfill" && *maxSessions > 0 && errors.Is(err, marketingest.ErrBudget) {
		log.Print("historical request budget reached; completed sessions will be skipped on the next run")
		return nil
	}
	if err != nil {
		// No response body or database connection string should be able to
		// expose the key if an upstream service echoes request data.
		return errors.New(strings.ReplaceAll(err.Error(), key, "[redacted]"))
	}
	return nil
}

func parseDatasets(list string) ([]string, error) {
	if list == marketingest.BaoClose {
		return []string{list}, nil
	}
	if list == "formula_daily" {
		list = "index_daily_major,index_daily,tdx_index,tdx_member,tdx_daily,sw_daily,index_weight,namechange,bak_basic,dividend_v2,dividend,formula_reports"
	}
	var apis []string
	seen := make(map[string]bool)
	for _, value := range strings.Split(list, ",") {
		api := strings.TrimSpace(value)
		if api != "formula_reports" && api != "trade_cal" && api != "namechange" && api != "index_member_all" && api != "index_weight" && api != "dividend" && api != "dividend_v2" && !companyReportDataset.MatchString(api) && dailyFields[api] == "" && referenceFields[api] == "" {
			return nil, fmt.Errorf("unknown dataset %q", api)
		}
		if !seen[api] {
			seen[api] = true
			apis = append(apis, api)
		}
	}
	return apis, nil
}

// These are the first available sessions verified against this source.
var firstFundSession = map[string]string{
	"dc_index":   "2024-12-20",
	"dc_member":  "2024-12-20",
	"tdx_member": "2025-03-28",
	"tdx_index":  "2025-03-28", "tdx_daily": "2025-03-28",
	"moneyflow_mkt_dc": "2023-07-03",
	"moneyflow_ind_dc": "2023-09-12",
	"moneyflow_dc":     "2023-09-11",
}

func synchronize(ctx context.Context, provider source, store *marketingest.Store, apis []string, start, end, refreshStart time.Time, backfill bool, maxSessions int) error {
	var days []time.Time
	var calendarLoaded, calendarFailed bool
	var failures []error
	for _, api := range apis {
		if api == "formula_reports" {
			if err := syncReportQueue(ctx, provider, store, start, end, backfill, maxSessions); err != nil {
				failures = append(failures, err)
			}
			continue
		}
		if companyReportDataset.MatchString(api) {
			if err := syncCompanyReports(ctx, provider, store, api, start, end, backfill, maxSessions); err != nil {
				if errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
					return err
				}
				failures = append(failures, fmt.Errorf("%s: %w", api, err))
			}
			continue
		}
		if api == "index_weight" {
			if err := syncIndexWeights(ctx, provider, store, start, end, refreshStart, backfill, maxSessions); err != nil {
				if errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
					return err
				}
				failures = append(failures, fmt.Errorf("%s: %w", api, err))
			}
			continue
		}
		if api == "index_member_all" {
			if err := syncIndustryCatalogue(ctx, provider, store); err != nil {
				if errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
					return err
				}
				failures = append(failures, fmt.Errorf("%s: %w", api, err))
			}
			continue
		}
		if api == "namechange" {
			if err := syncNameHistory(ctx, provider, store, start, end, refreshStart, backfill, maxSessions); err != nil {
				if errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
					return err
				}
				failures = append(failures, fmt.Errorf("%s: %w", api, err))
			}
			continue
		}
		if referenceFields[api] != "" {
			rows, err := provider.references(ctx, api)
			if err == nil {
				err = store.SaveReferences(ctx, api, rows)
			}
			if err != nil {
				if errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
					return err
				}
				failures = append(failures, fmt.Errorf("%s: %w", api, err))
			} else {
				log.Printf("dataset=%s reference_rows=%d", api, len(rows))
			}
			continue
		}
		if calendarFailed {
			continue
		}
		if !calendarLoaded {
			var err error
			days, err = provider.tradingDays(ctx, start, end)
			if err != nil {
				if !provider.formula || errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
					return fmt.Errorf("trade_cal: %w", err)
				}
				// Disclosures, index weights and name announcements have independent
				// calendars. Keep those queues running without inventing sessions.
				calendarFailed = true
				failures = append(failures, fmt.Errorf("trade_cal: %w", err))
				continue
			}
			if err := store.SaveCalendar(ctx, start, end, days); err != nil {
				return fmt.Errorf("store trade_cal: %w", err)
			}
			calendarLoaded = true
		}
		if api == "trade_cal" {
			log.Printf("dataset=trade_cal open_days=%d", len(days))
			continue
		}
		eligibleDays := days
		if api == "dividend" || api == "dividend_v2" {
			// An empty same-day response is only usable after the source's closing update window.
			now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
			if now.Hour() < 21 && len(days) > 0 && days[len(days)-1].Format(time.DateOnly) == now.Format(time.DateOnly) {
				eligibleDays = days[:len(days)-1]
			}
		}
		var pending []time.Time
		missing := map[string]bool{}
		if provider.formula && (api == "index_daily_major" || api == "index_daily") {
			codes := indexCodes
			if api == "index_daily_major" {
				codes = supplementalIndexCodes
			}
			var err error
			missing, err = store.MissingIndexCodes(ctx, api, start, end, codes)
			if err != nil {
				return err
			}
		}
		if backfill && maxSessions > 0 {
			attempts, err := store.HistoricalAttempts(ctx, api, start, end)
			if err != nil {
				return err
			}
			for date := range missing {
				if attempts[date] == "complete" {
					attempts[date] = "retry"
				}
			}
			eligible := historyAt(eligibleDays, attempts, firstFundSession[api], maxSessions, end)
			pending = eligible
		} else {
			complete, err := store.CompleteDates(ctx, api, start, end)
			if err != nil {
				return err
			}
			manualSectorProbe := backfill && maxSessions == 0 && (api == "dc_index" || api == "dc_member")
			for _, day := range eligibleDays {
				tradeDate := day.Format(time.DateOnly)
				if (tradeDate >= firstFundSession[api] || manualSectorProbe) && (missing[tradeDate] || !complete[tradeDate] || (!backfill && !day.Before(refreshStart))) {
					pending = append(pending, day)
				}
			}
		}
		if len(pending) == 0 {
			log.Printf("dataset=%s pending=0", api)
			continue
		}
		// Trade direction may be published after the closing prices. Empty days
		// stay pending for repair without failing the closing-price refresh.
		requireComplete := !backfill && api != "bak_daily"
		if err := syncDays(ctx, provider, store, api, pending, requireComplete); err != nil {
			if errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
				return err
			}
			failures = append(failures, fmt.Errorf("%s: %w", api, err))
		}
	}
	return errors.Join(failures...)
}

func checkHistoryResources(kind string) error {
	if err := checkWindow(kind, time.Now()); err != nil {
		return err
	}
	return checkFormulaDisk()
}
func checkFormulaDisk() error {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(".", &disk); err != nil {
		return err
	}
	if disk.Bavail*uint64(disk.Bsize) < 10<<30 {
		return errors.New("history paused: less than 10 GiB free")
	}
	return nil
}

// Check at startup and again before each upstream request, even on a delayed timer.
func checkWindow(kind string, now time.Time) error {
	t := now.In(time.FixedZone("Asia/Shanghai", 8*3600))
	minute := t.Hour()*60 + t.Minute()
	if (kind == "chart" && minute >= 10 && minute < 60) || (kind == "market" && minute >= 75 && minute < 13*60+15) {
		return nil
	}
	return errors.New("outside scheduled history window")
}

// Keep a batch within the recent year until eligible gaps are exhausted.
func historyAt(days []time.Time, attempts map[string]string, earliest string, limit int, end time.Time) []time.Time {
	boundary := end.AddDate(-1, 0, 0).Format(time.DateOnly)
	pending := make([]time.Time, 0, min(limit, len(days)))
	for _, recent := range []bool{true, false} {
		for _, eligible := range []string{"", "retry"} {
			for i := len(days) - 1; i >= 0 && len(pending) < limit; i-- {
				day := days[i]
				date := day.Format(time.DateOnly)
				if (date > boundary) == recent && date >= earliest && attempts[date] == eligible {
					pending = append(pending, day)
				}
			}
		}
		if len(pending) > 0 {
			break
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].Before(pending[j]) })
	return pending
}

func syncDays(ctx context.Context, provider source, store *marketingest.Store, api string, days []time.Time, requireComplete bool) error {
	var rangeRows map[string][]map[string]any
	if api == "index_daily" || api == "index_daily_major" {
		var err error
		codes := indexCodes
		if api == "index_daily_major" {
			codes = supplementalIndexCodes
		}
		rangeRows, err = provider.indexHistory(ctx, codes, days[0], days[len(days)-1])
		if err != nil {
			return err
		}
	}
	if api == "moneyflow_mkt_dc" {
		var err error
		rangeRows, err = provider.marketFlowHistory(ctx, days[0], days[len(days)-1])
		if err != nil {
			return err
		}
	}
	waiting, failed, consecutiveErrors := 0, 0, 0
	var firstFailure error
	for _, day := range days {
		if err := ctx.Err(); err != nil {
			return err
		}
		var rows []map[string]any
		var err error
		if rangeRows != nil {
			rows = rangeRows[day.Format(marketDate)]
		} else {
			rows, err = provider.onDay(ctx, api, day)
		}
		switch {
		case err != nil:
			if errors.Is(err, marketingest.ErrBudget) || ctx.Err() != nil {
				return err
			}
			if stateErr := store.RecordPending(ctx, api, day, "failed", "request or validation error"); stateErr != nil {
				return errors.Join(err, stateErr)
			}
			failed++
			consecutiveErrors++
			if firstFailure == nil {
				firstFailure = fmt.Errorf("%s: %w", day.Format(time.DateOnly), err)
			}
			log.Printf("dataset=%s date=%s failed; left pending", api, day.Format(time.DateOnly))
			if consecutiveErrors >= 3 {
				return fmt.Errorf("aborted after %d consecutive source errors: %w", consecutiveErrors, firstFailure)
			}
			continue
		case len(rows) == 0 && api != "suspend_d" && api != "dividend" && api != "dividend_v2":
			waiting++
			if err = store.RecordPending(ctx, api, day, "empty", "no rows for open session"); err != nil {
				return err
			}
		case api == "index_daily" && len(rows) != len(indexCodes) || provider.formula && api == "index_daily_major" && len(rows) != len(supplementalIndexCodes):
			waiting++
			if err = store.RecordPending(ctx, api, day, "partial", "some configured index series missing"); err != nil {
				return err
			}
		default:
			if provider.formula && api == "tdx_member" {
				if e := store.VerifyBoardCounts(ctx, day, rows); e != nil {
					if stateErr := store.RecordPending(ctx, api, day, "partial", "membership differs from catalogue"); stateErr != nil {
						return stateErr
					}
					return e
				}
			}
			if marketingest.ChartDataset(api) {
				gap, e := store.CheckChartBatch(ctx, api, day, rows)
				if e != nil {
					return e
				}
				if gap != "" {
					waiting++
					log.Printf("dataset=%s date=%s partial: %s", api, day.Format(time.DateOnly), gap)
					if e = store.RecordPending(ctx, api, day, "partial", gap); e != nil {
						return e
					}
					consecutiveErrors = 0
					continue
				}
			}
			if err = store.SaveSession(ctx, api, day, rows); err != nil {
				stateErr := store.RecordPending(ctx, api, day, "failed", "batch validation or publication failed")
				return fmt.Errorf("%s: %w", day.Format(time.DateOnly), errors.Join(err, stateErr))
			}
		}
		consecutiveErrors = 0
	}
	log.Printf("dataset=%s complete=%d pending=%d failed=%d", api, len(days)-waiting-failed, waiting, failed)
	if firstFailure != nil {
		return fmt.Errorf("%d dates failed; completed dates are preserved: %w", failed, firstFailure)
	}
	if waiting > 0 {
		log.Printf("dataset=%s has unconfirmed coverage; empty and partial dates remain eligible for backfill", api)
		if requireComplete {
			return fmt.Errorf("%d recent trading dates are still pending", waiting)
		}
	}
	return nil
}
