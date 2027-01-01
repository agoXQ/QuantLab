package svc

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	"github.com/agoXQ/QuantLab/app/formula/research"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

type closeSessions map[string]trading.Session

func (s closeSessions) SectionDay(_ context.Context, _, _ string, codes []string) (map[string]trading.Session, error) {
	for _, code := range codes {
		if _, ok := s[code]; !ok {
			return nil, forward.Unavailable
		}
	}
	return s, nil
}

// Resolve all dependency-bearing inputs at one published database snapshot.
func forwardInputs(db *sql.DB, base executor.StrategyExecutor) forward.Inputs {
	var current publishedWindow
	return func(ctx context.Context, j *job.BacktestJob, at time.Time, consume forward.ConsumeClose) (string, error) {
		return resolveClose(ctx, db, base, &current, j, at, consume, nil)
	}
}

func finiteInputs(db *sql.DB, base executor.StrategyExecutor) forward.FiniteInputs {
	var current publishedWindow
	return func(ctx context.Context, j *job.BacktestJob, at time.Time, p forward.Protected, consume forward.ConsumeClose) (string, forward.WindowReport, error) {
		day := at.Format(time.DateOnly)
		check := &finiteCheck{roles: p, report: forward.WindowReport{Day: day, Last: day, Result: "incomplete"}}
		if p == nil || j.Execution == nil || j.Execution.History || j.Config.LookbackBars < 1 {
			return "", check.report, forward.Unavailable
		}
		evidence, err := resolveClose(ctx, db, base, &current, j, at, consume, check)
		return evidence, check.report, err
	}
}

func resolveClose(ctx context.Context, db *sql.DB, base executor.StrategyExecutor, current *publishedWindow, j *job.BacktestJob, at time.Time, consume forward.ConsumeClose, check *finiteCheck) (string, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	source := forwardMarket{db: tx}
	day := at.Format(time.DateOnly)
	if err = source.ready(ctx, at); err != nil {
		return "", err
	}
	window := j.Config.LookbackBars
	finiteFilter := j.Config.FilterMode != "" && !j.Execution.History && window > 1
	batched := finiteFilter || j.Execution.History || window > forward.MaxCachedBars
	if batched {
		window = 1
	}
	var symbols map[string]string
	if check != nil {
		symbols = map[string]string{}
	}
	bars, evidence, err := current.fetch(ctx, source, at, window, symbols)
	if err != nil {
		return "", err
	}
	if check == nil && batched && !j.Execution.History {
		// Cached windows are shared. Filter a fresh map, never mutate the cache.
		bars, err = eligibleWindow(ctx, tx, bars, day, j.Config.LookbackBars)
		if err != nil {
			return "", err
		}
	}
	if err = tx.QueryRowContext(ctx, "select version from data_version order by created_at desc limit 1").Scan(&j.DataVersion); err != nil {
		if err == sql.ErrNoRows {
			return "", forward.MissingInput{Dependency: "行情版本"}
		}
		return "", err
	}
	j.Range.Start = at
	j.Range.End = at
	if check != nil || len(j.Execution.References) > 0 || j.Execution.History || hasSnapshotFields(j.Execution.Fields) {
		frontier, err := ingest.LatestSnapshot(ctx, tx, ingest.DailySource)
		if err != nil {
			return "", err
		}
		j.DailySnapshotID = strconv.FormatInt(frontier, 10)
	}
	if check != nil {
		check.report.Source = evidence
		bars, evidence, err = check.selectBars(ctx, tx, j, day, bars, symbols, batched)
		if err != nil {
			return "", err
		}
	}
	for c := range bars {
		j.Universe = append(j.Universe, c)
	}
	sort.Strings(j.Universe)
	var extra map[string]int
	required := j.Config.LookbackBars
	if finiteFilter {
		extra, j.Config.LookbackBars, err = filterPrefix(ctx, tx, day, j.Universe, required)
		if err != nil {
			return "", err
		}
	}
	digest := j.Config.DependencyDigest
	plan := j.Execution
	report := research.Report{Bars: j.Config.LookbackBars, Fields: plan.Fields, References: plan.References, Version: plan.Analysis, Digest: digest, Ready: true}
	_, why, err := loadExecutionSnapshot(ctx, tx, j, j.Config.Adjustment, report, plan.History, true, false)
	if err != nil {
		return "", err
	}
	if why != "" {
		dep := "上市历史数据"
		if code, ok := strings.CutPrefix(why, "HISTORY_START:"); ok {
			dep = code + " 上市日期、开市日历及对应版本首日行情"
		}
		if key, ok := strings.CutPrefix(why, "REFERENCE_GAP:"); ok {
			dep = "引用行情 " + key
		}
		if len(plan.References) > 0 && j.DailySnapshotID == "0" {
			dep = "引用行情 " + strings.Join(plan.References, "、")
		}
		return "", forward.MissingInput{Dependency: dep}
	}
	if j.Execution.Sessions {
		rows, err := tx.QueryContext(ctx, `select split_part(ts_code,'.',1),up_limit from market_ingest.stock_price_limit where source='daoshare' and trade_date=$1`, day)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		sessions := closeSessions{}
		for rows.Next() {
			var code string
			var upper float64
			if err = rows.Scan(&code, &upper); err != nil {
				return "", err
			}
			if b := bars[code]; len(b) > 0 {
				last := b[len(b)-1]
				sessions[code] = trading.Session{Reference: last.PreClose, Close: last.Close, Upper: upper, Suspended: last.Halted}
			}
		}
		if err = rows.Err(); err != nil {
			return "", err
		}
		j.SectionSource = sessions
	}
	ex := base
	var history *historyExecutor
	if batched {
		if check != nil {
			history, err = buildHistory(ctx, tx, j, base, bars, check.facts, extra, required)
		} else {
			history, err = newHistoryExecutor(ctx, tx, j, base, bars)
		}
		if err != nil {
			return "", err
		}
		if finiteFilter {
			for _, code := range j.Universe {
				history.offsets[code] = len(history.dates) - required - extra[code]
			}
		}
		ex = history
	}
	if err = consume(bars, ex); err != nil {
		return "", err
	}
	if history != nil {
		if !history.checked {
			if err = history.walk(ctx, nil); err != nil {
				return "", err
			}
		}
		evidence += "/history/" + history.first + "/" + history.digest
	}
	return fmt.Sprintf("%s/data/%s/revision/%s/%s", evidence, j.DataVersion, j.DailySnapshotID, digest), tx.Commit()
}
func hasSnapshotFields(fields []string) bool {
	for _, f := range fields {
		if strings.HasPrefix(f, "snapshot:") {
			return true
		}
	}
	return false
}
