package evaluator

import (
	"context"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// IndicatorResolver supplies the version visible to the current caller.
// Evaluation selects the requested line and verifies the resulting graph.
type IndicatorResolver func(ctx context.Context, name string) (*compiler.ExecutionPlan, error)

type indicatorResolverKey struct{}

func WithIndicatorResolver(ctx context.Context, resolve IndicatorResolver) context.Context {
	return context.WithValue(ctx, indicatorResolverKey{}, resolve)
}

func ResolveIndicator(ctx context.Context, name string) (*compiler.ExecutionPlan, error) {
	if resolve, ok := ctx.Value(indicatorResolverKey{}).(IndicatorResolver); ok {
		return resolve(ctx, name)
	}
	return nil, nil
}

type CrossBarsPort interface {
	LoadCrossBars(ctx context.Context, req BarsRequest) (map[string][]series.Bar, error)
}

type CrossFieldPoint struct {
	Code, Date string
}

type CrossFieldsPort interface {
	LoadCrossFields(ctx context.Context, asOf time.Time, points []CrossFieldPoint, fields []string) (map[CrossFieldPoint]map[string]float64, error)
}
