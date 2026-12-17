package evaluator

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// An explicit zero represents a confirmed closed or suspended market.
// Absence is never silently interpreted as a holiday.
func alignReferences(ctx context.Context, root ast.Node, bars map[string][]series.Bar, asOf time.Time, version string) (map[string][]series.Bar, error) {
	var keys []string
	var err error
	filter := false
	walkAST(root, func(n ast.Node) {
		if call, ok := n.(*ast.FunctionCall); ok && call.Name == "FILTER" {
			filter = true
		}
		if call, ok := n.(*ast.FunctionCall); ok && function.IsReference(call.Name) && err == nil {
			var key string
			key, err = function.ReferenceKey(call)
			keys = append(keys, key)
		}
	})
	snap := replaydata.Get(ctx)
	if err != nil || len(keys) == 0 && (!filter || snap == nil || len(snap.HistoryStart) == 0) {
		return bars, err
	}
	if snap == nil || snap.Version != version {
		return nil, fmt.Errorf("REFERENCE_UNVERIFIED")
	}
	aligned := make(map[string][]series.Bar, len(bars))
	date := asOf.Format(time.DateOnly)
	for code, rows := range bars {
		for _, b := range rows {
			d := b.Timestamp.Format(time.DateOnly)
			if d > date || b.Volume <= 0 {
				continue
			}
			common := true
			for _, k := range keys {
				x, ok := snap.References[k][d]
				if !ok || x < 0 {
					return nil, fmt.Errorf("REFERENCE_GAP: %s %s", k, d)
				}
				if x == 0 {
					common = false
				}
			}
			if common {
				aligned[code] = append(aligned[code], b)
			}
		}
		if filter && len(aligned[code]) > 0 && snap.HistoryStart[code] != aligned[code][0].Timestamp.Format(time.DateOnly) {
			return nil, fmt.Errorf("STATE_HISTORY_REQUIRED: %s", code)
		}
		if rows := aligned[code]; len(rows) == 0 || rows[len(rows)-1].Timestamp.Format(time.DateOnly) != date {
			delete(aligned, code)
		}
	}
	return aligned, nil
}
func evalReference(c *stockContext, call *ast.FunctionCall) (value, error) {
	key, err := function.ReferenceKey(call)
	if err != nil {
		return value{}, err
	}
	snap := replaydata.Get(c.runtime.ctx)
	if snap == nil {
		return value{}, fmt.Errorf("REFERENCE_UNVERIFIED")
	}
	v := make([]float64, len(c.bars))
	for i, b := range c.bars {
		day := b.Timestamp.Format(time.DateOnly)
		v[i] = snap.References[key][day]
		if strings.HasPrefix(key, "equity:") && (snap.Adjustment == "pre" || snap.Adjustment == "post") {
			f := snap.Factors[key][day]
			if !(f > 0) || math.IsInf(f, 0) {
				return value{}, fmt.Errorf("REFERENCE_FACTOR_GAP: %s %s", key, day)
			}
			if snap.Adjustment == "pre" {
				anchor := snap.Factors[key][c.runtime.request.AsOfDate.Format(time.DateOnly)]
				if !(anchor > 0) || math.IsInf(anchor, 0) {
					return value{}, fmt.Errorf("REFERENCE_FACTOR_GAP: %s", key)
				}
				f /= anchor
			}
			v[i] *= f
		}
		if !(v[i] > 0) || math.IsInf(v[i], 0) {
			return value{}, fmt.Errorf("REFERENCE_GAP: %s", key)
		}
	}
	s, err := series.NewSeries(c.timestamps(), v)
	return seriesValue(s), err
}
