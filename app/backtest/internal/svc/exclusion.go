package svc

import (
	"context"
	"database/sql"
	"slices"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
)

const AllExcluded = "ALL_SECURITIES_EXCLUDED"

// SelectCandidates must run after historical expansion, before market reads.
func SelectCandidates(ctx context.Context, view *sql.Tx, j *job.BacktestJob) error {
	flags, err := market.BacktestExclusions(ctx, view, j.Universe)
	if err != nil {
		return err
	}
	j.ApplyBacktestExclusions(flags)
	return nil
}

// RecheckExclusions is for unsubmitted previews only. Jobs and retries use
// frozen inputs, including any research-mode daily exclusions.
func RecheckExclusions(ctx context.Context, view *sql.Tx, j *job.BacktestJob) (bool, error) {
	pool := OriginalPool(j)
	codes, ok := j.Config.BacktestExclusion.Candidates(pool)
	if !ok {
		return false, nil
	}
	copyJob := *j
	copyJob.Universe = codes
	if err := SelectCandidates(ctx, view, &copyJob); err != nil {
		return false, err
	}
	return slices.Equal(pool, copyJob.Universe), nil
}

func filterDirect(ctx context.Context, view *sql.Tx, j *job.BacktestJob) error {
	if err := SelectCandidates(ctx, view, j); err != nil {
		return bterr.Newf(bterr.ErrInvalidUniverse.Code, "回测排除名单暂不可用，请稍后重试")
	}
	if len(j.Universe) == 0 {
		return bterr.Newf(bterr.ErrInvalidUniverse.Code, "%s 股票池全部被回测名单排除", AllExcluded)
	}
	return nil
}

// Direct jobs without strategy references pin delistings instead of building
// a replay snapshot. Apply exactly the same policy in that read view.
func pinDirect(ctx context.Context, db *sql.DB, j *job.BacktestJob) error {
	if db == nil {
		return bterr.Newf(bterr.ErrInvalidUniverse.Code, "回测排除名单暂不可用")
	}
	view, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer view.Rollback()
	if err = filterDirect(ctx, view, j); err != nil {
		return err
	}
	j.Config.Sessions, err = market.WithDelistings(ctx, view, Coverage(j), nil)
	if err != nil {
		return err
	}
	return view.Commit()
}
