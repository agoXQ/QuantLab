package reportview

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/backtest/domain/analysis"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"time"
)

// Called only after the completed owner-bound full report and calendar checks.
// Optional diagnostics must never hide an existing report.
func Research(ctx context.Context, db *sql.DB, j *job.BacktestJob, rpt *report.PerformanceReport) map[string]any {
	out := map[string]any{"state": "incomplete", "split_basis": "事后时间切分，最后一年已见，不是独立盲测。各段继承上段末资产，段内重算回撤。", "periods": analysis.Periods(rpt.EquityCurve, j.InitialCapital)}
	if rpt.TradeCount > 100000 || len(rpt.EquityCurve) > 5000 {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var days []analysis.Day
	indices := map[string]int{}
	reasons := map[string]int{}
	logged, entries := 0, 0
	if db == nil {
		return out
	}
	rows, e := db.QueryContext(ctx, `select to_char(p.trade_date,'YYYY-MM-DD'),p.positions,p.total_asset,l.buy_signals
 from backtest_portfolio_snapshot p join backtest_explain_log l using(job_id,trade_date)
 where p.job_id=$1 order by p.trade_date`, j.ID)
	if e != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		var pos, signals []byte
		day := analysis.Day{Marks: map[string]float64{}, MV: map[string]float64{}}
		if rows.Scan(&d, &pos, &day.Asset, &signals) != nil || len(days) >= len(rpt.EquityCurve) || d != rpt.EquityCurve[len(days)].TradeDate.Format(time.DateOnly) {
			return out
		}
		var holdings []struct {
			Code  string  `json:"stock_code"`
			Mark  float64 `json:"market_price"`
			Value float64 `json:"market_value"`
		}
		var sig []struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal(pos, &holdings) != nil || json.Unmarshal(signals, &sig) != nil {
			return out
		}
		for _, h := range holdings {
			day.MV[h.Code] = h.Value
			day.Marks[h.Code] = h.Mark
		}
		for _, z := range sig {
			logged++
			switch z.Reason {
			case "entry", "held_or_pending", "below_lot", "not_selected", "buy_rule":
				reasons[z.Reason]++
			default:
				reasons["other"]++
			}
			if z.Reason == "entry" {
				entries++
			}
		}
		indices[d] = len(days)
		days = append(days, day)
	}
	if rows.Err() != nil || len(days) != len(rpt.EquityCurve) {
		return out
	}
	rows, e = db.QueryContext(ctx, `select to_char(trade_time at time zone 'Asia/Shanghai','YYYY-MM-DD'),stock_code,side,quantity,price,commission,stamp_duty,slippage from backtest_trade where job_id=$1 order by trade_time,id`, j.ID)
	if e != nil {
		return out
	}
	defer rows.Close()
	var fills []analysis.Fill
	buys := 0
	for rows.Next() {
		var f analysis.Fill
		var d string
		if rows.Scan(&d, &f.Code, &f.Side, &f.Quantity, &f.Price, &f.Commission, &f.Duty, &f.Slip) != nil {
			return out
		}
		i, ok := indices[d]
		if !ok {
			return out
		}
		f.Index = i
		fills = append(fills, f)
		if f.Side == "BUY" {
			buys++
		}
	}
	if len(fills) != rpt.TradeCount || rows.Err() != nil {
		return out
	}
	r := analysis.Attribute(fills, days, rpt.FinalAsset-j.InitialCapital)
	if r == nil {
		return out
	}
	var detail bool
	if e := db.QueryRowContext(ctx, "select exists(select from backtest_evidence_access where owner_id=$1 and 'trades'=any(kinds) and 'positions'=any(kinds) and expires_at>now())", j.UserID).Scan(&detail); e != nil || !detail {
		delete(r, "worst_contributions")
		delete(r, "best_contributions")
	}
	out["attribution"] = r
	out["signal_quality"] = map[string]any{"buy_to_first_close": analysis.FirstClose(fills, days), "logged_candidates": logged, "entry_decisions": entries, "buy_fills": buys, "logged_reasons": reasons, "basis": "每日候选日志存在上限。实际买入按成交记录统计，不能以留存数代表全市场信号。"}
	out["state"] = "ready"
	return out
}
