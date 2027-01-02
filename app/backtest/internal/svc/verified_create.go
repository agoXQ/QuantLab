package svc

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/google/uuid"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// Web and automatic creates have no preview credential. Build the same strict
// evidence from a single read view and bind it to the job before enqueueing.
func verifiedCreator(market, dst *sql.DB, adjustment string, source library.IndicatorSource) func(context.Context, *job.BacktestJob) error {
	return func(ctx context.Context, j *job.BacktestJob) error {
		reject := func(detail string) error {
			return bterr.Newf(bterr.ErrInvalidFormula.Code, "DEPENDENCY_UNVERIFIED %s", detail)
		}
		if market == nil || dst == nil {
			return reject("行情快照暂不可用")
		}
		view, err := market.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return err
		}
		defer view.Rollback()
		if err = filterDirect(ctx, view, j); err != nil {
			return err
		}
		r, why, err := PrepareSnapshot(ctx, view, j, adjustment, source)
		if err != nil {
			return err
		}
		if why != "" || !r.Ready {
			for _, i := range r.Issues {
				if i.Detail != "" {
					return reject(i.Detail)
				}
			}
			return reject(why)
		}
		if err := VerifyAccount(ctx, view, j, true); err != nil {
			return reject("账户历史数据不可用")
		}
		ctx = replaydata.With(ctx, j.Config.ReplayData)
		p, err := frozen.Prepare(ctx, market, view, Coverage(j), true)
		if err != nil {
			return err
		}
		defer p.Close()
		c := p.Coverage
		if !c.Ready {
			return reject(c.Reason)
		}
		if c.SessionsProof == nil || c.SessionsProof.Opening == nil || c.SessionsProof.Opening.Unknown > 0 || c.SessionsProof.Opening.Checked == 0 {
			return reject("OPENING_EVIDENCE_MISSING")
		}
		j.Config.Sessions = c.SessionsProof
		j.Config.WarmupStart = c.WarmupStart
		j.Config.CoverageDigest = c.Fingerprint
		if err = p.Build(ctx, j); err != nil {
			return err
		}
		if err = view.Commit(); err != nil {
			return err
		}
		tx, err := dst.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		key := uuid.NewString()
		if err = p.Publish(ctx, tx, j, key); err != nil {
			return err
		}
		if err = pg.InsertJob(ctx, tx, j); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `update replay_ref set kind='job',subject_id=$2 where kind='preview' and subject_id=$1`, key, strconv.FormatInt(j.ID, 10))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return reject("行情快照关联失败")
		}
		return tx.Commit()
	}
}
