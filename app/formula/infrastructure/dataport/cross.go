package dataport

import (
	"context"
	"strings"
	"time"

	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/lib/pq"
)

// LoadCrossBars resolves qualified equities against the price version only
// when the canonical security belongs to the requested exchange.
func (p *RepositoryDataPort) LoadCrossBars(ctx context.Context, req domain.BarsRequest) (map[string][]series.Bar, error) {
	aliasRequest := make([]string, 0, len(req.StockCodes))
	for _, code := range req.StockCodes {
		if symbol, _, qualified := strings.Cut(code, "."); qualified && isSecuritySymbol(code) {
			aliasRequest = append(aliasRequest, symbol)
		}
	}
	var aliases map[string]string
	if p.dailyFieldsDB != nil && len(aliasRequest) > 0 {
		var err error
		_, aliases, err = p.blockCodes(ctx, aliasRequest)
		if err != nil {
			return nil, err
		}
	}
	keys := make(map[string]string, len(req.StockCodes))
	set := make(map[string]bool, len(req.StockCodes))
	for _, code := range req.StockCodes {
		symbol, _, _ := strings.Cut(code, ".")
		key := code
		if aliases[symbol] == code && !isMarketIndex(code) {
			key = symbol
		}
		keys[code] = key
		set[key] = true
	}
	rawReq := req
	rawReq.StockCodes = make([]string, 0, len(set))
	for key := range set {
		rawReq.StockCodes = append(rawReq.StockCodes, key)
	}
	bars, err := p.LoadBars(ctx, rawReq)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]series.Bar, len(keys))
	quoteCodes := make(map[string]string)
	for code, key := range keys {
		quote := boardQuoteCode(code)
		if quote != "" && domain.DailySnapshot(ctx) != "" {
			// These index identities can share a bare ticker with an equity.
			// Their own published quote comes from the fixed market snapshot.
			quoteCodes[code] = quote
			if code == key && strings.Contains(code, ".") {
				out[code] = bars[key]
			}
			continue
		}
		out[code] = bars[key]
	}
	if len(quoteCodes) == 0 || domain.DailySnapshot(ctx) == "0" || p.dailyFieldsDB == nil {
		return out, nil
	}
	quotes, err := p.crossBoardPrices(ctx, req, quoteCodes)
	if err != nil {
		return nil, err
	}
	for code, samples := range quotes {
		out[code] = samples
	}
	return out, nil
}

func boardQuoteCode(code string) string {
	if strings.HasSuffix(code, ".TDX") || strings.HasSuffix(code, ".SI") || isMarketIndex(code) {
		return code
	}
	if len(code) == 6 && strings.Trim(code, "0123456789") == "" {
		switch {
		case strings.HasPrefix(code, "88"):
			return code + ".TDX"
		case strings.HasPrefix(code, "80") || strings.HasPrefix(code, "85"):
			return code + ".SI"
		}
	}
	return ""
}

func (p *RepositoryDataPort) crossBoardPrices(ctx context.Context, req domain.BarsRequest, codes map[string]string) (map[string][]series.Bar, error) {
	frontier, err := market.ResolveSnapshot(ctx, p.dailyFieldsDB, market.DailySource, domain.DailySnapshot(ctx))
	if err != nil {
		return nil, err
	}
	local, cutoff := dailyQueryTime(ctx, req.AsOfDate)
	req.AsOfDate = local
	span := p.barsRange(req)
	names, providers := make([]string, 0, len(codes)), make([]string, 0, len(codes))
	for code, provider := range codes {
		names, providers = append(names, code), append(providers, provider)
	}
	rows, err := p.dailyFieldsDB.QueryContext(ctx, `
	WITH revisions AS MATERIALIZED (
	  SELECT DISTINCT ON(dataset,trade_date) dataset,trade_date,id,withdrawn
	  FROM market_ingest.daily_revision
	  WHERE source='daoshare' AND dataset IN ('tdx_daily','sw_daily','index_daily','index_daily_major')
	    AND id<=$1 AND visible_at<=$2 AND trade_date BETWEEN $3 AND $4
	    AND visible_at<((trade_date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
	  ORDER BY dataset,trade_date,visible_at DESC,id DESC
	)
	SELECT s.code,d.trade_date,
	  (d.payload->>'open')::float8,(d.payload->>'high')::float8,
	  (d.payload->>'low')::float8,(d.payload->>'close')::float8,
	  (d.payload->>'vol')::float8 * (CASE WHEN d.dataset='sw_daily' THEN 10000 ELSE 100 END),
	  (d.payload->>'amount')::float8 * (CASE WHEN d.dataset IN ('tdx_daily','sw_daily') THEN 10000 ELSE 1000 END)
	FROM unnest($5::text[],$6::text[]) s(code,provider)
	JOIN LATERAL (
	  SELECT DISTINCT ON (r.trade_date) r.trade_date,r.dataset,o.payload
	  FROM revisions r JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id
	  WHERE NOT r.withdrawn AND o.object_code=s.provider
	    AND (o.payload->>'open')::numeric>0 AND (o.payload->>'close')::numeric>0
	    AND (o.payload->>'high')::numeric>0 AND (o.payload->>'low')::numeric>0
	    AND o.payload->>'vol' IS NOT NULL AND o.payload->>'amount' IS NOT NULL
	  ORDER BY r.trade_date DESC,r.dataset LIMIT $7
	) d ON true ORDER BY s.code,d.trade_date`, frontier, cutoff, span.Start.Format(time.DateOnly), span.End.Format(time.DateOnly),
		pq.Array(names), pq.Array(providers), req.LookbackBars+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]series.Bar)
	for rows.Next() {
		var code string
		var bar series.Bar
		if err := rows.Scan(&code, &bar.Timestamp, &bar.Open, &bar.High, &bar.Low, &bar.Close, &bar.Volume, &bar.Amount); err != nil {
			return nil, err
		}
		out[code] = append(out[code], bar)
	}
	return out, rows.Err()
}

func (p *RepositoryDataPort) LoadCrossFields(ctx context.Context, asOf time.Time, points []domain.CrossFieldPoint, fields []string) (map[domain.CrossFieldPoint]map[string]float64, error) {
	id := domain.DailySnapshot(ctx)
	if p.dailyFieldsDB == nil || id == "" || id == "0" {
		return nil, nil
	}
	frontier, err := market.ResolveSnapshot(ctx, p.dailyFieldsDB, market.DailySource, id)
	if err != nil {
		return nil, err
	}
	_, cutoff := dailyQueryTime(ctx, asOf)
	out := make(map[domain.CrossFieldPoint]map[string]float64)
	const batchSize = 2048
	for start := 0; start < len(points); start += batchSize {
		group := points[start:min(start+batchSize, len(points))]
		codes, days := make([]string, len(group)), make([]string, len(group))
		for i, point := range group {
			codes[i], days[i] = point.Code, point.Date
		}
		rows, err := p.dailyFieldsDB.QueryContext(ctx, `
		WITH points AS (
		  SELECT * FROM unnest($4::text[],$5::date[]) p(code,day)
		), requested_days AS (
		  SELECT DISTINCT day FROM points
		), daily AS MATERIALIZED (
		  SELECT p.day,d.dataset,r.id
		  FROM requested_days p CROSS JOIN unnest($3::text[]) d(dataset)
		  JOIN LATERAL (
		    SELECT id,withdrawn FROM market_ingest.daily_revision
		    WHERE source='daoshare' AND dataset=d.dataset AND trade_date=p.day AND id<=$1
		      AND visible_at<=$2 AND visible_at<((trade_date+1)::timestamp AT TIME ZONE 'Asia/Shanghai')
		      AND trade_date<=($2::timestamptz AT TIME ZONE 'Asia/Shanghai')::date
		    ORDER BY visible_at DESC,id DESC LIMIT 1
		  ) r ON NOT r.withdrawn
		)
		SELECT p.code,p.day::text,d.dataset,o.payload
		FROM points p JOIN daily d ON d.day=p.day
		JOIN market_ingest.daily_revision_row o ON o.revision_id=d.id AND o.object_code=p.code`, frontier, cutoff,
			pq.Array(snapshotDatasets(fields)), pq.Array(codes), pq.Array(days))
		if err != nil {
			return nil, err
		}
		err = func() error {
			defer rows.Close()
			for rows.Next() {
				var point domain.CrossFieldPoint
				var dataset string
				var raw []byte
				if err := rows.Scan(&point.Code, &point.Date, &dataset, &raw); err != nil {
					return err
				}
				values, err := numericBlockFields(raw)
				if err != nil {
					return err
				}
				for _, field := range fields {
					column, ok := snapshotColumns[field]
					if value, exists := values[column.key]; ok && column.dataset == dataset && exists {
						if out[point] == nil {
							out[point] = make(map[string]float64)
						}
						out[point][field] = value * column.scale
					}
				}
			}
			return rows.Err()
		}()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
