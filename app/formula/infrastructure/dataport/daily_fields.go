package dataport

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/domain/variable"
	"github.com/lib/pq"
)

func (p *RepositoryDataPort) LoadDailyFieldBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	if p.dailyFieldsDB == nil {
		return nil, fmt.Errorf("当前数据源不支持 DaoShare 日线字段")
	}
	if id := domainEval.DailySnapshot(ctx); id != "" {
		return p.loadPublishedBarDates(ctx, req, id)
	}
	rng := p.barsRange(req)
	rows, err := p.dailyFieldsDB.QueryContext(ctx, `
WITH open_days AS (
    SELECT trade_date FROM market_ingest.session
    WHERE source='daoshare' AND is_open AND trade_date BETWEEN $2 AND $3
    UNION
    SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN $2 AND $3
), history_start AS (
    SELECT COALESCE(max(o.trade_date), $2::date - 1) AS after_date
    FROM open_days o
    WHERE NOT EXISTS (
        SELECT 1 FROM market_ingest.batch b
        WHERE b.source='daoshare' AND b.dataset='daily' AND b.last_success_at IS NOT NULL AND b.trade_date=o.trade_date
    )
)
SELECT s.stock_code, d.trade_date
FROM security s CROSS JOIN history_start h
JOIN LATERAL (
    SELECT p.trade_date
    FROM market_ingest.daily_price p
    JOIN market_ingest.batch b ON b.source=p.source AND b.dataset=p.dataset AND b.trade_date=p.trade_date AND b.last_success_at IS NOT NULL
    WHERE p.source='daoshare' AND p.dataset='daily' AND p.trade_date>h.after_date AND p.trade_date<=$3
      AND p.ts_code=s.stock_code || '.' || CASE s.exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ' END
      AND p.close>0 AND p.vol>0
    ORDER BY p.trade_date DESC LIMIT $4
) d ON true
WHERE s.stock_code=ANY($1) AND s.asset_type='STOCK'
ORDER BY s.stock_code, d.trade_date`, pq.Array(req.StockCodes), rng.Start.Format(time.DateOnly), rng.End.Format(time.DateOnly), req.LookbackBars+1)
	if err != nil {
		return nil, fmt.Errorf("读取 DaoShare 日线日期: %w", err)
	}
	defer rows.Close()
	bars := make(map[string][]series.Bar, len(req.StockCodes))
	for rows.Next() {
		var code string
		var bar series.Bar
		if err := rows.Scan(&code, &bar.Timestamp); err != nil {
			return nil, fmt.Errorf("读取 DaoShare 日线日期: %w", err)
		}
		bars[code] = append(bars[code], bar)
	}
	return bars, rows.Err()
}

func (p *RepositoryDataPort) LoadDailyFields(ctx context.Context, asOf time.Time, fields []string, bars map[string][]series.Bar) error {
	if p.dailyFieldsDB == nil {
		return fmt.Errorf("当前数据源不支持 DaoShare 日线字段")
	}
	if id := domainEval.DailySnapshot(ctx); id != "" {
		return p.loadPublishedFields(ctx, asOf, fields, bars, id)
	}
	var session string
	err := p.dailyFieldsDB.QueryRowContext(ctx, `
SELECT COALESCE(GREATEST(
    (SELECT max(trade_date) FROM market_ingest.session WHERE source='daoshare' AND is_open AND trade_date<=$1),
    (SELECT max(trade_date) FROM trading_calendar WHERE is_open AND trade_date<=$1),
    (SELECT max(trade_date) FROM market_ingest.batch WHERE source='daoshare' AND dataset='daily' AND last_success_at IS NOT NULL AND trade_date<=$1)
), $1::date)::text`, asOf.Format(time.DateOnly)).Scan(&session)
	if err != nil {
		return fmt.Errorf("读取 DaoShare 交易日: %w", err)
	}

	// Match both ticker and date; a suspended security must not use its last
	// traded bar as a signal for the requested session.
	const batchSize = 10000
	codes := make([]string, 0, batchSize)
	dates := make([]string, 0, batchSize)
	targets := make([]*series.Bar, 0, batchSize)

	for code, stockBars := range bars {
		if len(stockBars) == 0 || stockBars[len(stockBars)-1].Timestamp.Format(time.DateOnly) != session {
			bars[code] = nil
			continue
		}
		for i := range stockBars {
			codes = append(codes, code)
			dates = append(dates, stockBars[i].Timestamp.Format(time.DateOnly))
			targets = append(targets, &stockBars[i])
			if len(targets) == batchSize {
				if err := p.readDailyFields(ctx, fields, codes, dates, targets); err != nil {
					return err
				}
				codes, dates, targets = codes[:0], dates[:0], targets[:0]
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	return p.readDailyFields(ctx, fields, codes, dates, targets)
}

func (p *RepositoryDataPort) readDailyFields(ctx context.Context, fields, codes, dates []string, targets []*series.Bar) error {
	rows, err := p.dailyFieldsDB.QueryContext(ctx, `
WITH requested AS (
    SELECT r.ord, r.trade_date, s.stock_code || '.' ||
        CASE s.exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ' END AS ts_code
    FROM unnest($1::text[], $2::date[]) WITH ORDINALITY AS r(code, trade_date, ord)
    JOIN security s ON s.stock_code=r.code AND s.asset_type='STOCK'
)
SELECT r.ord,
       f.net_amount,
       f.net_amount_rate,
       m.turnover_rate,
       m.pe_ttm,
       m.pb,
       m.circ_mv * 10000,
       d.pct_chg,
       m.volume_ratio,
       m.turnover_rate_f,
       m.total_share * 10000,
       m.float_share * 10000,
       m.free_share * 10000,
       m.dv_ttm,
       m.total_mv * 10000,
       m.ps_ttm,
       f.super_large_net,
       f.large_net,
       f.medium_net,
       f.small_net,
       dir.inner_volume,
       dir.outer_volume,
       CASE WHEN p.up_limit > 0 THEN p.up_limit END,
       CASE WHEN p.down_limit > 0 THEN p.down_limit END,
       CASE WHEN p.up_limit > 0 THEN (d.high >= p.up_limit)::int END,
       CASE WHEN p.up_limit > 0 THEN (d.close = p.up_limit)::int END,
       CASE WHEN p.down_limit > 0 THEN (d.low <= p.down_limit)::int END,
       CASE WHEN p.down_limit > 0 THEN (d.close = p.down_limit)::int END,
       CASE WHEN st_batch.last_success_at IS NOT NULL THEN (st.ts_code IS NOT NULL)::int END,
       CASE WHEN suspend_batch.last_success_at IS NOT NULL THEN EXISTS (
           SELECT 1 FROM market_ingest.stock_suspension susp
           WHERE susp.source='daoshare' AND susp.ts_code=r.ts_code
             AND susp.trade_date=r.trade_date AND susp.suspend_type='S'
       )::int END
FROM requested r
LEFT JOIN market_ingest.money_flow f ON f.source='daoshare' AND f.scope='moneyflow_dc'
     AND f.code=r.ts_code AND f.trade_date=r.trade_date
LEFT JOIN market_ingest.stock_daily_metric m ON m.source='daoshare'
     AND m.ts_code=r.ts_code AND m.trade_date=r.trade_date
LEFT JOIN market_ingest.daily_price d ON d.source='daoshare' AND d.dataset='daily'
     AND d.ts_code=r.ts_code AND d.trade_date=r.trade_date
LEFT JOIN market_ingest.stock_trade_direction dir ON dir.source='daoshare'
     AND dir.ts_code=r.ts_code AND dir.trade_date=r.trade_date
LEFT JOIN market_ingest.stock_price_limit p ON p.source='daoshare'
     AND p.ts_code=r.ts_code AND p.trade_date=r.trade_date
LEFT JOIN market_ingest.batch st_batch ON st_batch.source='daoshare'
     AND st_batch.dataset='stock_st' AND st_batch.trade_date=r.trade_date
LEFT JOIN market_ingest.stock_st st ON st.source='daoshare'
     AND st.ts_code=r.ts_code AND st.trade_date=r.trade_date
LEFT JOIN market_ingest.batch suspend_batch ON suspend_batch.source='daoshare'
     AND suspend_batch.dataset='suspend_d' AND suspend_batch.trade_date=r.trade_date`, pq.Array(codes), pq.Array(dates))
	if err != nil {
		return fmt.Errorf("读取 DaoShare 日线字段: %w", err)
	}
	defer rows.Close()
	// Column order matches the SELECT above. Allocate scan targets once per batch.
	columnNames := [...]string{
		variable.MainNetInflow,
		variable.MainInflowRate,
		variable.DailyTurnover,
		variable.DailyPETTM,
		variable.DailyPB,
		variable.DailyFloatCap,
		variable.DailyPctChange,
		variable.DailyVolumeRatio,
		variable.DailyFreeTurnover,
		variable.DailyTotalShares,
		variable.DailyFloatShares,
		variable.DailyFreeShares,
		variable.DailyDividendYieldTTM,
		variable.DailyTotalCap,
		variable.DailyPSTTM,
		variable.SuperLargeNetInflow,
		variable.LargeNetInflow,
		variable.MediumNetInflow,
		variable.SmallNetInflow,
		variable.DailyInnerVolume,
		variable.DailyOuterVolume,
		variable.DailyUpperLimit,
		variable.DailyLowerLimit,
		variable.DailyHitUpperLimit,
		variable.DailyClosedAtUpperLimit,
		variable.DailyHitLowerLimit,
		variable.DailyClosedAtLowerLimit,
		variable.DailyIsST,
		variable.DailyHasSuspension,
	}
	requestedFields := make(map[string]bool, len(fields))
	for _, field := range fields {
		requestedFields[field] = true
	}
	var ord int
	values := make([]sql.NullFloat64, len(columnNames))
	scan := make([]any, len(columnNames)+1)
	scan[0] = &ord
	for i := range values {
		scan[i+1] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(scan...); err != nil {
			return fmt.Errorf("读取 DaoShare 日线字段: %w", err)
		}
		bar := targets[ord-1]
		for i, field := range columnNames {
			if values[i].Valid && requestedFields[field] {
				if bar.DailyFields == nil {
					bar.DailyFields = make(map[string]float64, len(fields))
				}
				bar.DailyFields[field] = values[i].Float64
			}
		}
	}
	return rows.Err()
}
