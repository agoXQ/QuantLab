package dataport

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	v "github.com/agoXQ/QuantLab/app/formula/domain/variable"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/lib/pq"
)

func (p *RepositoryDataPort) LatestDailySnapshot(ctx context.Context) (string, error) {
	if p.dailyFieldsDB == nil {
		return "", nil
	}
	id, err := marketingest.LatestSnapshot(ctx, p.dailyFieldsDB, marketingest.DailySource)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(id, 10), nil
}

const visibleDailyCalendar = `
	SELECT DISTINCT ON (r.trade_date) r.trade_date, NOT r.withdrawn AND r.revision_scope='full' AND (o.payload->>'is_open')::boolean AS is_open
	FROM market_ingest.daily_revision r LEFT JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id
	WHERE r.source='daoshare' AND r.dataset='trade_cal' AND r.id<=$1
	  AND r.visible_at<=$2 AND r.trade_date BETWEEN $3 AND $4
	ORDER BY r.trade_date,r.visible_at DESC,r.id DESC`

func dailyQueryTime(ctx context.Context, asOf time.Time) (tradeTime, cutoff time.Time) {
	cutoff = marketingest.VisibilityCutoff(asOf)
	if exact, ok := domainEval.DailyCutoff(ctx); ok {
		if exact.Before(cutoff) || asOf.IsZero() {
			cutoff = exact
		}
	}
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	return cutoff.In(shanghai), cutoff
}

func (p *RepositoryDataPort) loadPublishedBarDates(ctx context.Context, req domainEval.BarsRequest, id string) (map[string][]series.Bar, error) {
	snapshot, err := marketingest.ResolveSnapshot(ctx, p.dailyFieldsDB, marketingest.DailySource, id)
	if err != nil {
		return nil, err
	}
	tradeTime, cutoff := dailyQueryTime(ctx, req.AsOfDate)
	req.AsOfDate = tradeTime
	rng := p.barsRange(req)
	rows, err := p.dailyFieldsDB.QueryContext(ctx, `
	WITH calendar AS (`+visibleDailyCalendar+`), revisions AS MATERIALIZED (
	  SELECT DISTINCT ON (r.trade_date) r.id,r.trade_date,(r.withdrawn OR r.revision_scope<>'full') AS withdrawn
	  FROM market_ingest.daily_revision r
	  WHERE r.source='daoshare' AND r.dataset='daily' AND r.id<=$1
	    AND r.visible_at<=$2 AND r.trade_date BETWEEN $3 AND $4
	  ORDER BY r.trade_date,r.visible_at DESC,r.id DESC
	), gap AS (
	  SELECT max(c.trade_date) AS after_date FROM calendar c
	  WHERE c.is_open AND NOT EXISTS (
	    SELECT 1 FROM revisions r WHERE NOT r.withdrawn AND r.trade_date=c.trade_date
	  )
	)
	SELECT q.code,d.trade_date FROM (SELECT DISTINCT code FROM unnest($5::text[]) q(code)) q CROSS JOIN gap g
	LEFT JOIN security s ON s.stock_code=q.code AND s.asset_type='STOCK'
	JOIN LATERAL (
	  SELECT r.trade_date FROM revisions r
	  JOIN market_ingest.daily_revision_row o ON o.revision_id=r.id AND o.object_code=
	    CASE WHEN upper(q.code) ~ '^[0-9]{6}\.(SH|SZ|BJ)$' THEN upper(q.code)
	      ELSE s.stock_code || '.' || CASE s.exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ' END END
	  WHERE NOT r.withdrawn AND (g.after_date IS NULL OR r.trade_date>g.after_date)
	    AND (o.payload->>'close')::numeric>0 AND (o.payload->>'vol')::numeric>0
	  ORDER BY r.trade_date DESC LIMIT $6
	) d ON true
	ORDER BY q.code,d.trade_date`, snapshot, cutoff, rng.Start.Format(time.DateOnly),
		rng.End.Format(time.DateOnly), pq.Array(req.StockCodes), req.LookbackBars+1)
	if err != nil {
		return nil, fmt.Errorf("读取快照交易日: %w", err)
	}
	defer rows.Close()
	out := make(map[string][]series.Bar, len(req.StockCodes))
	for rows.Next() {
		var code string
		var bar series.Bar
		if err := rows.Scan(&code, &bar.Timestamp); err != nil {
			return nil, err
		}
		out[code] = append(out[code], bar)
	}
	return out, rows.Err()
}

type dailyColumn struct {
	dataset, key string
	scale        float64
}

var snapshotColumns = map[string]dailyColumn{
	v.MainNetInflow: {"moneyflow_dc", "net_amount", 10000}, v.MainInflowRate: {"moneyflow_dc", "net_amount_rate", 1},
	v.SuperLargeNetInflow: {"moneyflow_dc", "buy_elg_amount", 10000}, v.LargeNetInflow: {"moneyflow_dc", "buy_lg_amount", 10000},
	v.MediumNetInflow: {"moneyflow_dc", "buy_md_amount", 10000}, v.SmallNetInflow: {"moneyflow_dc", "buy_sm_amount", 10000},
	v.DailyTurnover: {"daily_basic", "turnover_rate", 1}, v.DailyPETTM: {"daily_basic", "pe_ttm", 1},
	v.DailyPB: {"daily_basic", "pb", 1}, v.DailyFloatCap: {"daily_basic", "circ_mv", 10000},
	v.DailyVolumeRatio: {"daily_basic", "volume_ratio", 1}, v.DailyFreeTurnover: {"daily_basic", "turnover_rate_f", 1},
	v.DailyTotalShares: {"daily_basic", "total_share", 10000}, v.DailyFloatShares: {"daily_basic", "float_share", 10000},
	v.DailyFreeShares: {"daily_basic", "free_share", 10000}, v.DailyDividendYieldTTM: {"daily_basic", "dv_ttm", 1},
	v.DailyTotalCap: {"daily_basic", "total_mv", 10000}, v.DailyPSTTM: {"daily_basic", "ps_ttm", 1},
	v.DailyPctChange:   {"daily", "pct_chg", 1},
	v.DailyInnerVolume: {"bak_daily", "selling", 100}, v.DailyOuterVolume: {"bak_daily", "buying", 100},
}

func snapshotDatasets(fields []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, name := range fields {
		var want []string
		if column, ok := snapshotColumns[name]; ok {
			want = []string{column.dataset}
		} else {
			switch name {
			case v.DailyIsST:
				want = []string{"stock_st"}
			case v.DailyHasSuspension:
				want = []string{"suspend_d"}
			case v.DailyUpperLimit, v.DailyLowerLimit:
				want = []string{"stk_limit"}
			default:
				want = []string{"daily", "stk_limit"}
			}
		}
		for _, ds := range want {
			if !seen[ds] {
				out = append(out, ds)
				seen[ds] = true
			}
		}
	}
	return out
}

type snapshotRowKey struct{ code, date, dataset string }

type snapshotDailyRows struct {
	rows map[snapshotRowKey]map[string]json.RawMessage
	days map[snapshotRowKey]bool
}

func (r snapshotDailyRows) value(code, date, name string) (float64, bool) {
	if name == v.DailyTotalShares {
		raw := r.rows[snapshotRowKey{code, date, "daily_basic"}]["total_share"]
		// Keep source decimal precision until conversion to whole shares.
		text := strings.Trim(string(raw), `"`)
		if len(text) > 30 || text == "" || strings.Trim(text, "0123456789.") != "" {
			return 0, false
		}
		count, ok := new(big.Rat).SetString(text)
		if !ok || count.Sign() <= 0 {
			return 0, false
		}
		count.Mul(count, big.NewRat(10000, 1))
		if !count.IsInt() || count.Num().BitLen() > 53 {
			return 0, false
		}
		return float64(count.Num().Int64()), true
	}
	if column, ok := snapshotColumns[name]; ok {
		f, valid := r.number(code, date, column.dataset, column.key)
		return f * column.scale, valid
	}
	switch name {
	case v.DailyIsST:
		return boolNumber(r.rows[snapshotRowKey{code, date, "stock_st"}] != nil), r.days[snapshotRowKey{"", date, "stock_st"}]
	case v.DailyHasSuspension:
		return boolNumber(r.rows[snapshotRowKey{code, date, "suspend_d"}] != nil), r.days[snapshotRowKey{"", date, "suspend_d"}]
	}
	limitField := "up_limit"
	if name == v.DailyLowerLimit || name == v.DailyHitLowerLimit || name == v.DailyClosedAtLowerLimit {
		limitField = "down_limit"
	}
	price, ok := r.number(code, date, "stk_limit", limitField)
	if !ok || price <= 0 {
		return 0, false
	}
	var field string
	switch name {
	case v.DailyUpperLimit, v.DailyLowerLimit:
		return price, true
	case v.DailyHitUpperLimit:
		field = "high"
	case v.DailyHitLowerLimit:
		field = "low"
	case v.DailyClosedAtUpperLimit, v.DailyClosedAtLowerLimit:
		field = "close"
	default:
		return 0, false
	}
	f, valid := r.number(code, date, "daily", field)
	return boolNumber(f == price || (field == "high" && f >= price) || (field == "low" && f <= price)), valid
}

func boolNumber(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (r snapshotDailyRows) number(code, date, dataset, key string) (float64, bool) {
	raw := r.rows[snapshotRowKey{code, date, dataset}][key]
	f, err := strconv.ParseFloat(strings.Trim(string(raw), "\""), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

func (p *RepositoryDataPort) loadPublishedFields(ctx context.Context, asOf time.Time, fields []string, bars map[string][]series.Bar, id string) error {
	snapshot, err := marketingest.ResolveSnapshot(ctx, p.dailyFieldsDB, marketingest.DailySource, id)
	if err != nil {
		return err
	}
	tradeTime, cutoff := dailyQueryTime(ctx, asOf)
	day := tradeTime.Format(time.DateOnly)
	var session string
	err = p.dailyFieldsDB.QueryRowContext(ctx, `
	  WITH calendar AS (`+visibleDailyCalendar+`)
	  SELECT CASE WHEN EXISTS(SELECT 1 FROM calendar WHERE trade_date=$4 AND NOT is_open)
	    THEN COALESCE((SELECT max(trade_date) FROM calendar WHERE is_open), $4::date)::text
	    ELSE $4::date::text END`, snapshot, cutoff, tradeTime.AddDate(0, 0, -30).Format(time.DateOnly), day).Scan(&session)
	if err != nil {
		return err
	}
	targetCodes := make([]string, 0, len(bars))
	for code, samples := range bars {
		if len(samples) == 0 || samples[len(samples)-1].Timestamp.Format(time.DateOnly) != session {
			bars[code] = nil
			continue
		}
		targetCodes = append(targetCodes, code)
	}
	if len(targetCodes) == 0 {
		return nil
	}
	result, err := p.dailyFieldsDB.QueryContext(ctx, `
	  SELECT stock_code,stock_code || '.' || CASE exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ' END
	  FROM security WHERE stock_code=ANY($1) AND asset_type='STOCK' AND exchange IN ('SSE','SZSE','BSE')`, pq.Array(targetCodes))
	if err != nil {
		return err
	}
	codes := make(map[string]string, len(targetCodes))
	for _, code := range targetCodes {
		if full := strings.ToUpper(code); strings.Contains(full, ".") && isSecuritySymbol(full) {
			codes[code] = full
		}
	}
	for result.Next() {
		var code, qualified string
		if err := result.Scan(&code, &qualified); err != nil {
			result.Close()
			return err
		}
		codes[code] = qualified
	}
	result.Close()
	if err := result.Err(); err != nil {
		return err
	}

	datasets := snapshotDatasets(fields)
	// Bound the query working set by stock and session while keeping bulk I/O.
	const stockBatch, dayBatch = 100, 64
	for i := 0; i < len(targetCodes); i += stockBatch {
		group := targetCodes[i:min(i+stockBatch, len(targetCodes))]
		pairs := make(map[string]map[string][]*series.Bar)
		vendorCodes := make([]string, 0, len(group))
		for _, code := range group {
			qualified, ok := codes[code]
			if !ok {
				continue
			}
			vendorCodes = append(vendorCodes, qualified)
			for j := range bars[code] {
				bar := &bars[code][j]
				date := bar.Timestamp.Format(time.DateOnly)
				if pairs[date] == nil {
					pairs[date] = make(map[string][]*series.Bar)
				}
				pairs[date][qualified] = append(pairs[date][qualified], bar)
			}
		}
		dates := make([]string, 0, len(pairs))
		for date := range pairs {
			dates = append(dates, date)
		}
		for j := 0; j < len(dates); j += dayBatch {
			window := dates[j:min(j+dayBatch, len(dates))]
			obs, err := marketingest.DailyObservations(ctx, p.dailyFieldsDB, marketingest.DailySource, snapshot, cutoff, datasets, window, vendorCodes)
			if err != nil {
				return err
			}
			daily := snapshotDailyRows{rows: make(map[snapshotRowKey]map[string]json.RawMessage), days: make(map[snapshotRowKey]bool)}
			for _, o := range obs {
				k := snapshotRowKey{o.Code, o.Date, o.Dataset}
				if o.Published {
					daily.days[k] = true
					continue
				}
				var decoded map[string]json.RawMessage
				if err := json.Unmarshal(o.Payload, &decoded); err != nil {
					return err
				}
				if o.Dataset != "suspend_d" || string(decoded["suspend_type"]) == `"S"` {
					daily.rows[k] = decoded
				}
			}
			for _, date := range window {
				for code, targets := range pairs[date] {
					for _, name := range fields {
						f, ok := daily.value(code, date, name)
						if ok {
							for _, bar := range targets {
								if bar.DailyFields == nil {
									bar.DailyFields = make(map[string]float64, len(fields))
								}
								bar.DailyFields[name] = f
							}
						}
					}
				}
			}
		}
	}
	return nil
}

// ReplayDailyColumn shares unit conversion with the point-in-time reader.
func ReplayDailyColumn(field string) (dataset, key string, scale float64, ok bool) {
	switch field {
	case v.DailyUpperLimit:
		return "stk_limit", "up_limit", 1, true
	case v.DailyLowerLimit:
		return "stk_limit", "down_limit", 1, true
	}
	col, ok := snapshotColumns[field]
	return col.dataset, col.key, col.scale, ok
}
