package dataport

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
)

func (p *RepositoryDataPort) LoadAccountData(ctx context.Context, owner int64, revision *int64, cutoffs []time.Time) ([]*accountdata.Data, int64, error) {
	if p.dailyFieldsDB == nil {
		return nil, 0, fmt.Errorf("账户公式数据源未配置")
	}
	return (accountstore.Store{DB: p.dailyFieldsDB}).Read(ctx, owner, revision, cutoffs)
}

func (p *RepositoryDataPort) LatestAccountSnapshot(ctx context.Context, owner int64) (string, error) {
	if p.dailyFieldsDB == nil {
		return "", nil
	}
	revision, err := (accountstore.Store{DB: p.dailyFieldsDB}).Latest(ctx, owner)
	return strconv.FormatInt(revision, 10), err
}

func (p *RepositoryDataPort) ResolveAccountCodes(ctx context.Context, codes []string) (map[string]string, error) {
	_, aliases, err := p.blockCodes(ctx, codes)
	return aliases, err
}

func (p *RepositoryDataPort) FixedAccount(ctx context.Context, owner, revision int64, load bool) (*accountdata.Data, error) {
	if p.dailyFieldsDB == nil {
		return nil, accountdata.ErrAccess
	}
	return accountstore.Fixed(ctx, p.dailyFieldsDB, owner, revision, false, load)
}
