package evaluator

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

type screenReferenceSource interface {
	LoadScreenReferences(context.Context, time.Time, []string, []string) (map[string]map[string]float64, error)
}

func withScreenReferences(ctx context.Context, deps any, keys []string, bars map[string][]series.Bar, asOf time.Time, version string) (context.Context, error) {
	source, ok := deps.(screenReferenceSource)
	if !ok {
		return ctx, fmt.Errorf("REFERENCE_UNVERIFIED")
	}
	seen := map[string]bool{}
	var dates []string
	cutoff := asOf.Format(time.DateOnly)
	for _, rows := range bars {
		for _, b := range rows {
			if b.Volume <= 0 {
				continue
			}
			d := b.Timestamp.Format(time.DateOnly)
			if d <= cutoff && !seen[d] {
				seen[d] = true
				dates = append(dates, d)
			}
		}
	}
	sort.Strings(dates)
	quotes, err := source.LoadScreenReferences(ctx, asOf, keys, dates)
	if err != nil {
		return ctx, err
	}
	return replaydata.With(ctx, &replaydata.Snapshot{Version: version, References: quotes}), nil
}

func referenceDependencies(root ast.Node, run bool) ([]string, bool, error) {
	var keys []string
	var err error
	filter := false
	walkAST(root, func(n ast.Node) {
		if call, ok := n.(*ast.FunctionCall); ok {
			name := strings.ToUpper(call.Name)
			if function.ReplayHistory(name) && !(name == "FILTER" && run) {
				filter = true
			}
			i := len(call.Args) - 1
			if name == "LAST" || name == "EXISTR" {
				i--
			}
			if i >= 0 && (function.TDXZeroWindow(name) || name == "MULAR" || name == "LAST" || name == "EXISTR") {
				if v, ok := call.Args[i].(*ast.NumberLiteral); ok && v.Value == 0 {
					filter = true
				}
			}
		}
		if call, ok := n.(*ast.FunctionCall); ok && function.IsReference(call.Name) && err == nil {
			var key string
			key, err = function.ReferenceKey(call)
			if !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	})
	return keys, filter, err
}

// An explicit zero represents a confirmed closed or suspended market.
// Absence is never silently interpreted as a holiday.
func alignReferences(ctx context.Context, keys []string, filter bool, bars map[string][]series.Bar, asOf time.Time, version string) (map[string][]series.Bar, error) {
	snap := replaydata.Get(ctx)
	if len(keys) == 0 && (!filter || snap == nil || len(snap.HistoryStart) == 0) {
		return bars, nil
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
