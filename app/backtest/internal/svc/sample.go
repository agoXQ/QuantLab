package svc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

const QualityWarning = "研究模式按整个区间（含预热期）排除有缺口的证券。结果存在事后选样偏差，不能代表原股票池。持仓证券退市时按零回收压力假设处理，不增加现金，不代表真实结算。"

func poolHash(pool []string) string {
	b, _ := json.Marshal(pool)
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b))
}

// FilterSample never relaxes calendar, reference, history or strategy checks.
// Both missing and tradable sets come from the statement that froze the bars.
func FilterSample(pool []string, c *market.CoverageDetails) ([]string, *job.SampleSelection, string) {
	if c == nil || c.CoverageResult == nil || (!c.Ready && c.Reason == "") || (c.Ready && c.Reason != "") {
		return nil, nil, "INVALID_COVERAGE"
	}
	if !c.Ready && c.Reason != "PRICE_GAP" {
		return nil, nil, c.Reason
	}
	if len(pool) == 0 || !slices.IsSorted(pool) || c.Fingerprint == "" {
		return nil, nil, "INVALID_UNIVERSE"
	}
	bad := make(map[string]bool, len(c.MissingCodes))
	for _, code := range c.MissingCodes {
		bad[code] = true
	}
	if c.Missing < int64(len(bad)) || (c.Missing > 0) != (len(bad) > 0) || (c.Missing > 0) != (c.Reason == "PRICE_GAP") {
		return nil, nil, "PRICE_GAP"
	}
	tradable := make(map[string]bool, len(c.TradableCodes))
	for _, code := range c.TradableCodes {
		tradable[code] = true
	}
	selection := &job.SampleSelection{RequestedCount: len(pool), RequestedDigest: poolHash(pool), Missing: c.Missing, Excluded: make([]string, 0, len(bad))}
	effective := make([]string, 0, len(pool))
	liquid := false
	for i, s := range pool {
		if i > 0 && s == pool[i-1] {
			return nil, nil, "INVALID_UNIVERSE"
		}
		if bad[s] {
			selection.Excluded = append(selection.Excluded, s)
			continue
		}
		effective = append(effective, s)
		if tradable[s] {
			liquid = true
		}
	}
	if len(selection.Excluded) != len(bad) {
		return nil, nil, "PRICE_GAP"
	}
	if !liquid || len(effective) == 0 {
		return effective, selection, "NO_COMPLETE_SAMPLE"
	}
	return effective, selection, ""
}

func OriginalPool(j *job.BacktestJob) []string {
	if j.Config.Sample == nil {
		return j.Universe
	}
	pool := append(slices.Clone(j.Universe), j.Config.Sample.Excluded...)
	slices.Sort(pool)
	return pool
}

// VerifyFrozenCoverage checks the full requested pool, including removed symbols.
// A correction to even one excluded bar invalidates the original confirmation.
func VerifyFrozenCoverage(ctx context.Context, db *sql.DB, j *job.BacktestJob) (bool, error) {
	if s := j.Config.Sessions; s != nil && s.History != nil {
		var err error
		ctx, err = market.FrozenHistory(ctx, s.History.SHA)
		if err == nil && s.Retired != nil {
			ctx, err = market.FrozenRetired(ctx, s.Retired.SHA)
		}
		if err != nil {
			return false, err
		}
	}
	ctx = market.WithFrozenVenues(ctx, j.Config.Sessions)
	ctx = replaydata.With(ctx, j.Config.ReplayData)
	q := Coverage(j)
	q.Codes = OriginalPool(j)
	scan := market.CheckResearchCoverageWithDetails
	if j.Config.Sessions != nil {
		scan = market.CheckVerifiedCoverage
		if j.Config.Sessions.Opening != nil {
			scan = market.CheckOpeningCoverage
		}
	}
	var c *market.CoverageDetails
	var err error
	if s := j.Config.Sessions; s != nil && s.Opening != nil && s.Opening.HistorySHA != "" {
		c, err = market.VerifyPacked(ctx, db, q, s.Opening.HistorySHA)
	} else {
		c, err = scan(ctx, db, q)
	}
	if err != nil {
		return false, err
	}
	if !reflect.DeepEqual(c.SessionsProof, j.Config.Sessions) || c.Fingerprint != j.Config.CoverageDigest || c.WarmupStart != j.Config.WarmupStart {
		return false, nil
	}
	s := j.Config.Sample
	if s == nil {
		return c.Ready, nil
	}
	effective, again, reason := FilterSample(q.Codes, c)
	return reason == "" && again != nil && slices.Equal(effective, j.Universe) && slices.Equal(s.Excluded, again.Excluded) && s.Missing == again.Missing && s.RequestedCount == again.RequestedCount && s.RequestedDigest == again.RequestedDigest, nil
}
