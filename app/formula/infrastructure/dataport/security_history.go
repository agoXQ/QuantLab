package dataport

import (
	"context"
	"strings"
	"time"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
)

func (p *RepositoryDataPort) LoadSecurityNames(ctx context.Context, asOf time.Time, keys []domainEval.SecurityNameKey) (map[domainEval.SecurityNameKey]string, error) {
	id := domainEval.DailySnapshot(ctx)
	if p.dailyFieldsDB == nil || id == "" || id == "0" || len(keys) == 0 {
		return nil, nil
	}
	frontier, err := marketingest.ResolveSnapshot(ctx, p.dailyFieldsDB, marketingest.DailySource, id)
	if err != nil {
		return nil, err
	}
	tradeTime, cutoff := dailyQueryTime(ctx, asOf)
	lastDay := tradeTime.Format(time.DateOnly)
	out := make(map[domainEval.SecurityNameKey]string)
	const batchSize = 1024
	for start := 0; start < len(keys); start += batchSize {
		group := keys[start:min(start+batchSize, len(keys))]
		queries := make([]marketingest.SecurityNameQuery, 0, len(group))
		locations := make([]domainEval.SecurityNameKey, 0, len(group))
		for _, key := range group {
			code := strings.ToUpper(key.Code)
			if !isSecuritySymbol(code) {
				continue
			}
			day, visible := lastDay, cutoff
			if !key.Day.IsZero() {
				day = key.Day.Format(time.DateOnly)
				if day > lastDay {
					continue
				}
				if day < lastDay {
					year, month, date := key.Day.Date()
					visible = marketingest.VisibilityCutoff(time.Date(year, month, date, 0, 0, 0, 0, time.UTC))
				}
			}
			queries = append(queries, marketingest.SecurityNameQuery{Code: code, Date: day, Cutoff: visible})
			locations = append(locations, key)
		}
		if len(queries) == 0 {
			continue
		}
		names, err := marketingest.SecurityNames(ctx, p.dailyFieldsDB, marketingest.DailySource, frontier, queries)
		if err != nil {
			return nil, err
		}
		for i, name := range names {
			out[locations[i]] = name
		}
	}
	return out, nil
}

func isSecuritySymbol(code string) bool {
	symbol, market, qualified := strings.Cut(code, ".")
	if len(symbol) != 6 || (qualified && market != "SH" && market != "SZ" && market != "BJ") {
		return false
	}
	return strings.Trim(symbol, "0123456789") == ""
}
