package evaluator

import (
	"context"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
)

type AccountDataPort interface {
	LoadAccountData(ctx context.Context, owner int64, revision *int64, cutoffs []time.Time) ([]*accountdata.Data, int64, error)
}

type AccountCodePort interface {
	ResolveAccountCodes(context.Context, []string) (map[string]string, error)
}

type AccountSnapshotSource interface {
	LatestAccountSnapshot(ctx context.Context, owner int64) (string, error)
}

// AccountScope belongs to one evaluation tree, including nested indicators.
type AccountScope struct {
	Owner    int64
	Revision *int64
}

type accountScopeKey struct{}

func WithAccountScope(ctx context.Context, scope *AccountScope) context.Context {
	return context.WithValue(ctx, accountScopeKey{}, scope)
}

func AccountScopeFrom(ctx context.Context) *AccountScope {
	scope, _ := ctx.Value(accountScopeKey{}).(*AccountScope)
	return scope
}
