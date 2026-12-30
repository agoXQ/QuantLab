package svc

import (
	"context"
	"slices"
	"strings"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/research"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

// Resolve every named output before loading prices. Use the normal compiler's
// cycle and line checks and never consult a mutable library during playback.
func freezeIndicators(ctx context.Context, db snapshotReader, j *job.BacktestJob, data *replaydata.Snapshot, frontier int64, required int, sources []library.IndicatorSource, targets []string) (string, error) {
	var src library.IndicatorSource
	if len(sources) > 0 {
		src = sources[0]
	}
	if j.IndicatorRevision == "" || src == nil && j.IndicatorRevision != "0" {
		return "INDICATOR_VERSION_REQUIRED", nil
	}
	if j.Config.Adjustment != "none" {
		return "INDICATOR_ADJUSTMENT_UNVERIFIED", nil
	}
	ctx, err := formulaprofile.With(ctx, j.FormulaProfile)
	if err != nil {
		return "PROFILE_RETIRED", nil
	}
	compiler, _ := buildFormulaStackWithDailyFields(true)
	data.Indicators = map[string]string{}
	resolver := formula.SnapshotIndicatorResolver(compiler, src, j.UserID, j.CreatedAt, j.IndicatorRevision, data.Indicators)
	c := j.Config
	needIndicator := len(targets) == 0
	for _, rule := range research.Rules(j.Formula, c.BuyRule, c.SellRule, c.RiskRule, c.RebalanceRule, c.PositionRule, c.RankingRule, c.TradingPlan) {
		if strings.TrimSpace(rule.Text) == "" {
			continue
		}
		compiled, err := compiler.Compile(ctx, rule.Text)
		if err != nil || compiled == nil || !compiled.Valid {
			return "INDICATOR_INVALID", nil
		}
		for _, call := range evaluator.ReplayCalls(compiled.SourceAST) {
			if call.Name == "INSUM" || call.Name == "INSORT" || call.Name == "CALCSTOCKINDEX" {
				needIndicator = true
			}
		}
		_, codes, err := evaluator.ReplayIndicators(ctx, compiled.SourceAST, resolver)
		if err != nil {
			return "INDICATOR_INVALID:" + err.Error(), nil
		}
		targets = append(targets, codes...)
	}
	if len(targets) == 0 || needIndicator && len(data.Indicators) == 0 {
		return "INDICATOR_VERSION_REQUIRED", nil
	}
	lookback := max(1, required)
	for name, expr := range data.Indicators {
		r := research.AnalyzeThrough(ctx, j.FormulaProfile, []research.Rule{{Path: name, Text: expr}}, j.Range.End)
		if len(r.References) > 0 {
			return "INDICATOR_INPUT_UNVERIFIED", nil
		}
		for _, issue := range r.Issues {
			if issue.Function != "CALCSTOCKINDEX" || issue.Reason != "DEPENDENCY_UNVERIFIED" {
				return "INDICATOR_INPUT_UNVERIFIED", nil
			}
		}
		if r.Bars-1 > 10000-lookback {
			return "INDICATOR_WINDOW_LIMIT", nil
		}
		lookback += max(0, r.Bars-1)
	}
	j.Config.LookbackBars = max(j.Config.LookbackBars, lookback)
	slices.Sort(targets)
	data.Cross = map[string][]replaydata.CrossBar{}
	start, end := j.Range.Start.Format(time.DateOnly), j.Range.End.Format(time.DateOnly)
	targets = slices.Compact(targets)
	var codes, first, last []string
	for _, target := range targets {
		code, _, _ := strings.Cut(target, ".")
		codes = append(codes, code)
	}
	ids, e := resolveListings(ctx, db, codes, frontier, start)
	if e != nil {
		return "", e
	}
	for i, code := range codes {
		if ids[code].symbol != targets[i] {
			return "REFERENCE_GAP", nil
		}
		first = append(first, ids[code].first)
		last = append(last, ids[code].last)
	}
	rows, e := db.QueryContext(ctx, `with prior as (select trade_date from trading_calendar where is_open and trade_date<$1 order by trade_date desc limit $2),
 days as (select * from prior union all select trade_date from trading_calendar where is_open and trade_date between $1 and $3)
 select t.code,d.trade_date::text,coalesce(b.open_price,0),coalesce(b.high_price,0),coalesce(b.low_price,0),coalesce(b.close_price,0),coalesce(b.volume,-1),coalesce(b.amount,-1)
 from unnest($4::text[],$6::date[],$7::text[])t(code,first_day,last_day) cross join days d left join market_bar b on b.trade_date=d.trade_date and b.stock_code=t.code and b.data_version=$5 and b.period='day'
 where d.trade_date>=t.first_day and d.trade_date<coalesce(nullif(t.last_day,'')::date,'infinity') order by t.code,d.trade_date limit 1000001`, start, lookback-1, end, pq.Array(codes), j.DataVersion, pq.Array(first), pq.Array(last))
	if e != nil {
		return "", e
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
		if count > 1000000 {
			return "SNAPSHOT_LIMIT", nil
		}
		var code string
		var x replaydata.CrossBar
		if err := rows.Scan(&code, &x.Day, &x.Open, &x.High, &x.Low, &x.Close, &x.Volume, &x.Amount); err != nil {
			return "", err
		}
		if x.Close <= 0 || x.Volume < 0 || x.Amount < 0 {
			return "REFERENCE_GAP", nil
		}
		target := ids[code].symbol
		if x.Volume > 0 {
			data.Cross[target] = append(data.Cross[target], x)
		}
	}
	if e := rows.Err(); e != nil {
		return "", e
	}
	for _, target := range targets {
		if len(data.Cross[target]) < lookback {
			return "REFERENCE_WARMUP_GAP", nil
		}
	}
	return "", nil
}
