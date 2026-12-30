package svc

import (
	"context"
	"database/sql"
	"errors"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"reflect"
	"slices"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/formula/application/tradingrules"
	"github.com/agoXQ/QuantLab/app/formula/research"
	vo "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	mp "github.com/agoXQ/QuantLab/app/market/pb"
)

func Adjustment(raw string) string {
	a := vo.Adjustment(raw)
	if !a.IsValid() {
		a = vo.AdjustmentPre
	}
	return string(a)
}
func PrepareCoverage(ctx context.Context, j *job.BacktestJob, adjustment string) string {
	_, reason := PrepareResearch(ctx, j, adjustment)
	return reason
}
func PrepareResearch(ctx context.Context, j *job.BacktestJob, adjustment string) (research.Report, string) {
	return snapshotPolicy(research.AnalyzeThrough).prepareResearch(ctx, j, adjustment, false)
}

type snapshotPolicy func(context.Context, string, []research.Rule, time.Time) research.Report

func (policy snapshotPolicy) prepareResearch(ctx context.Context, j *job.BacktestJob, adjustment string, legacy bool) (research.Report, string) {
	c := &j.Config
	if err := tradingrules.CheckRules(j.Formula, c.RankingRule, c.BuyRule, c.SellRule, c.RiskRule, c.PositionRule, c.RebalanceRule, c.TradingPlan); err != nil {
		return research.Report{}, "CONTEXT_NOT_ALLOWED"
	}
	rules := research.Rules(j.Formula, c.BuyRule, c.SellRule, c.RiskRule, c.RebalanceRule, c.PositionRule, c.RankingRule, c.TradingPlan)
	analyze := policy
	if legacy {
		analyze = research.AnalyzeLegacyThrough
	}
	r := analyze(ctx, j.FormulaProfile, rules, j.Range.End)
	if !legacy && r.RunFilter {
		c.FilterMode = "run_start_v1"
		c.FilterBars = r.FilterBars
		if c.RequiredBars == 0 {
			c.LookbackBars = max(1, r.Bars)
		}
		if !j.Range.Start.IsZero() {
			c.FilterStart = j.Range.Start.Format(time.DateOnly)
		}
	}
	if !r.Ready {
		switch r.Issues[0].Reason {
		case "PROFILE_RETIRED", "FORMULA_INVALID":
			return r, r.Issues[0].Reason
		default:
			return r, "DEPENDENCY_UNVERIFIED"
		}
	}
	c.Adjustment = Adjustment(adjustment)
	c.DependencyDigest = r.Digest
	c.RequiresAmount = slices.Contains(r.Fields, "amount")
	c.LookbackBars = max(c.LookbackBars, r.Bars)
	return r, ""
}
func Coverage(j *job.BacktestJob) *mp.CoverageRequest {
	q := &mp.CoverageRequest{Codes: j.Universe, Start: j.Range.Start.Format(time.DateOnly), End: j.Range.End.Format(time.DateOnly), Warmup: int32(j.Config.LookbackBars), DataVersion: j.DataVersion, Required: []string{"price", "volume"}}
	if j.Config.FilterMode == "run_start_v1" && q.Warmup > 0 {
		q.Warmup--
	}
	if d := j.Config.ReplayData; d != nil && len(d.HistoryStart) > 0 {
		q.Warmup = int32(d.Warmup)
	}
	if j.DataVersion == "tushare-daily-raw-v1" && j.Config.Adjustment != string(vo.AdjustmentNone) {
		q.Required = append(q.Required, "adjustment")
	}
	if j.Config.RequiresAmount {
		q.Required = append(q.Required, "amount")
	}
	return q
}
func VerifyCoverage(db *sql.DB, adjustment string, resultDB ...*sql.DB) func(context.Context, *job.BacktestJob) error {
	return func(ctx context.Context, j *job.BacktestJob) error {
		if err := VerifyAccount(ctx, db, j, false); err != nil {
			return err
		}
		if j.Config.SnapshotFormat != 0 || j.Config.SnapshotID != "" {
			var dst *sql.DB
			if len(resultDB) > 0 {
				dst = resultDB[0]
			}
			return (store.Store{DB: dst}).Verify(ctx, j)
		}
		if db == nil || j.Config.Adjustment != Adjustment(adjustment) {
			return errors.New("research adjustment unavailable")
		}
		if j.Config.ReplayData != nil {
			candidate := *j
			candidate.Universe = OriginalPool(j)
			report, reason, err := snapshotPolicy(research.AnalyzeLegacyThrough).prepareSnapshot(ctx, db, &candidate, adjustment, true)
			if err != nil {
				return err
			}
			if reason != "" || !reflect.DeepEqual(candidate.Config.ReplayData, j.Config.ReplayData) || report.Digest != j.Config.DependencyDigest {
				return errors.New("research reference snapshot unavailable")
			}
		}
		ok, e := VerifyFrozenCoverage(ctx, db, j)
		if e != nil {
			return errors.New("MARKET_DATA_READ_FAILED")
		}
		if !ok {
			return errors.New("INPUT_SNAPSHOT_CHANGED")
		}
		return nil
	}
}
