package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	formulapg "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/postgres"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	backtestpg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

type originalArchive struct {
	sourceID int64
	path     string
	sha256   string
}

func migrateBacktests(ctx context.Context, db *sql.DB, write bool, limit int, archive originalArchive) error {
	if !write {
		var ready bool
		if err := db.QueryRowContext(ctx, "SELECT to_regclass('backtest_replay_migration') IS NOT NULL AND to_regclass('backtest_replay_archive') IS NOT NULL").Scan(&ready); err != nil {
			return err
		}
		query := `SELECT j.status,CASE WHEN j.status='CANCELLED' THEN 'cancelled' WHEN COALESCE(j.user_id,0)<=0 THEN 'missing_original_input' ELSE 'snapshot_unverifiable' END,count(*) FROM backtest_job j`
		if ready {
			query = `SELECT j.status,CASE WHEN m.target_job_id IS NOT NULL THEN 'target_created'
 WHEN j.status='CANCELLED' THEN 'cancelled' WHEN COALESCE(j.user_id,0)<=0 THEN 'missing_original_input'
 WHEN a.source_job_id IS NULL THEN 'snapshot_unverifiable' ELSE COALESCE(NULLIF(m.reason,''),'pending_verification') END,count(*)
 FROM backtest_job j LEFT JOIN backtest_replay_migration m ON m.source_job_id=j.id LEFT JOIN backtest_replay_archive a ON a.source_job_id=j.id`
		}
		rows, err := db.QueryContext(ctx, query+` WHERE j.formula_profile IN ('','quantlab_v1') GROUP BY 1,2 ORDER BY 1,2`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var status, reason string
			var count int
			if err := rows.Scan(&status, &reason, &count); err != nil {
				return err
			}
			fmt.Printf("backtest status=%s migration=%s count=%d\n", status, reason, count)
		}
		return rows.Err()
	}
	repo := backtestpg.NewJobRepository(db)
	if archive.path != "" {
		if err := importArchive(ctx, repo, archive); err != nil {
			return err
		}
		return migrateBacktest(ctx, db, repo, archive.sourceID)
	}
	if archive.sourceID > 0 {
		return migrateBacktest(ctx, db, repo, archive.sourceID)
	}
	for {
		ids, err := repo.PendingReplaySources(ctx, limit)
		if err != nil || len(ids) == 0 {
			return err
		}
		started := time.Now()
		for _, id := range ids {
			if err := migrateBacktest(ctx, db, repo, id); err != nil {
				return fmt.Errorf("backtest %d: %w", id, err)
			}
		}
		fmt.Printf("backtest inspected=%d cursor=%d elapsed=%s\n", len(ids), ids[len(ids)-1], time.Since(started))
	}
}

func importArchive(ctx context.Context, repo *backtestpg.JobRepository, source originalArchive) error {
	if source.sourceID <= 0 || source.sha256 == "" {
		return fmt.Errorf("a retained archive requires -source-job and its recorded -archive-sha256")
	}
	raw, err := os.ReadFile(source.path)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != source.sha256 {
		return fmt.Errorf("archive SHA-256 does not match the recorded digest")
	}
	var archive backtestjob.ReplayArchive
	if err := json.Unmarshal(raw, &archive); err != nil {
		return err
	}
	job, err := repo.Get(ctx, source.sourceID)
	if err != nil {
		return err
	}
	return repo.RecordReplayArchive(ctx, job, archive)
}

func migrateBacktest(ctx context.Context, db *sql.DB, repo *backtestpg.JobRepository, id int64) error {
	var archived bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM backtest_replay_archive WHERE source_job_id=$1)`, id).Scan(&archived); err != nil {
		return err
	}
	var reason string
	if archived {
		job, err := repo.Get(ctx, id)
		if err != nil {
			return err
		}
		reason, err = checkFixedSnapshots(ctx, job)
		if err != nil {
			return err
		}

	}
	return repo.MigrateReplaySource(ctx, id, reason)
}

func checkFixedSnapshots(ctx context.Context, job *backtestjob.BacktestJob) (string, error) {
	compiler := migrationCompiler()
	vars := variable.NewRegistry()
	var needDaily, needAccount bool
	for i, rule := range []string{job.Formula, job.Config.BuyRule, job.Config.SellRule, job.Config.RiskRule, job.Config.PositionRule, job.Config.RebalanceRule, job.Config.RankingRule} {
		if i > 0 && strings.TrimSpace(rule) == "" {
			continue
		}
		result, err := compiler.Compile(ctx, rule)
		if err != nil {
			return "", err
		}
		if !result.Valid || result.Plan == nil {
			return "invalid_formula", nil
		}
		daily, account, cross, latest := evaluator.ReplayDependencies(result.Plan.Root, vars)
		if cross {
			revision, err := strconv.ParseInt(job.IndicatorRevision, 10, 64)
			if err != nil || revision < 0 {
				return "snapshot_unavailable", nil
			}
			dsn := os.Getenv("QUANTLAB_REPLAY_FORMULA_DSN")
			if dsn == "" {
				return "", fmt.Errorf("checking indicator revisions requires QUANTLAB_REPLAY_FORMULA_DSN")
			}
			db, err := sql.Open("postgres", dsn)
			if err != nil {
				return "", err
			}
			defer db.Close()
			if revision > 0 {
				var ok bool
				if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM saved_formula_revision WHERE revision_id=$1)", revision).Scan(&ok); err != nil {
					return "", err
				}
				if !ok {
					return "snapshot_unavailable", nil
				}
			}
			resolver := formula.FixedIndicatorResolver(compiler, formulapg.NewRepository(db), job.UserID, job.CreatedAt, job.IndicatorRevision)
			nodes, codes, err := evaluator.ReplayIndicators(ctx, result.Plan.Root, resolver)
			if err != nil {
				return "dependency_unavailable", ctx.Err()
			}
			for _, code := range codes {
				if !slices.Contains(job.Universe, code) {
					return "dependency_unavailable", nil
				}
			}
			for _, node := range nodes {
				d, a, _, l := evaluator.ReplayDependencies(node, vars)
				daily, account, latest = daily || d, account || a, latest || l
			}
			daily = true
		}
		if latest {
			return "snapshot_unverifiable", nil
		}
		needDaily = needDaily || daily
		needAccount = needAccount || account
	}
	if !needDaily && !needAccount {
		return "", nil
	}
	daily, dErr := strconv.ParseInt(job.DailySnapshotID, 10, 64)
	account, aErr := strconv.ParseInt(job.AccountSnapshotID, 10, 64)
	if needDaily && (dErr != nil || daily < 0) || needAccount && (aErr != nil || account < 0) {
		return "snapshot_unavailable", nil
	}
	if !needAccount && daily == 0 {
		return "", nil
	}
	marketDSN := os.Getenv("QUANTLAB_REPLAY_MARKET_DSN")
	if marketDSN == "" {
		return "", fmt.Errorf("checking archived dependencies requires QUANTLAB_REPLAY_MARKET_DSN")
	}
	market, err := sql.Open("postgres", marketDSN)
	if err != nil {
		return "", err
	}
	defer market.Close()
	var available bool
	if needDaily && daily > 0 {
		err = market.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM market_ingest.daily_revision WHERE source=$1 AND id=$2)`, marketingest.DailySource, daily).Scan(&available)
		if err != nil {
			return "", err
		}
		if !available {
			return "snapshot_unavailable", nil
		}
	}
	if !needAccount {
		return "", nil
	}
	_, _, err = (accountstore.Store{DB: market}).Read(ctx, job.UserID, &account, []time.Time{job.Range.End})
	if errors.Is(err, accountdata.ErrAccess) {
		return "permission_denied", nil
	}
	if err != nil {
		return "", err
	}
	return "", nil
}
