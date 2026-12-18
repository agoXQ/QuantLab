package analysis

import "math"
import "github.com/agoXQ/QuantLab/app/backtest/domain/report"

type Breakdown struct {
	Returns   map[string]string `json:"period_returns"`
	BestShare string            `json:"best_positive_pnl_share,omitempty"`
	FinalYear string            `json:"retrospective_holdout_year,omitempty"`
}

func Years(p []report.EquityPoint, capital float64) *Breakdown {
	if capital <= 0 || math.IsNaN(capital) || math.IsInf(capital, 0) || len(p) == 0 {
		return nil
	}
	x := &Breakdown{Returns: map[string]string{}}
	var best, total float64
	for i, v := range p {
		if i+1 < len(p) && p[i+1].TradeDate.Year() == v.TradeDate.Year() {
			continue
		}
		if capital <= 0 {
			return nil
		}
		delta := v.TotalAsset - capital
		year := v.TradeDate.Format("2006")
		x.Returns[year] = Decimal(delta / capital)
		if delta > 0 {
			total += delta
			best = max(best, delta)
		}
		if len(x.Returns) > 1 {
			x.FinalYear = year
		}
		capital = v.TotalAsset
	}
	if total > 0 {
		x.BestShare = Decimal(best / total)
	}
	return x
}
