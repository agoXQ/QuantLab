package evaluator

import (
	"context"
	"fmt"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// controlData defers supplemental reads until a branch or statement consumes
// them. The first use batches by field and the result is shared by the stocks
// in this evaluation. Ordinary plans retain their multi-field preload.
type controlData struct {
	port       domainEval.DataPort
	request    domainEval.BarsRequest
	canonical  bool
	bars       map[string][]series.Bar
	axisLoaded bool
	fields     map[string]map[string][]series.Bar
	metrics    map[string]map[string]map[string]float64
}

func (d *controlData) daily(ctx context.Context, name string, stock *stockContext) (series.Series, error) {
	bars, loaded := d.fields[name]
	if !loaded {
		port, ok := d.port.(domainEval.DailyFieldsPort)
		if !ok {
			return series.Series{}, fmt.Errorf("当前数据源不支持 DaoShare 日线字段")
		}
		if !d.canonical && !d.axisLoaded {
			var err error
			d.bars, err = port.LoadDailyFieldBars(ctx, d.request)
			if err != nil {
				return series.Series{}, err
			}
			d.axisLoaded = true
		}

		bars = make(map[string][]series.Bar, len(d.bars))
		for code, raw := range d.bars {
			axis := tailBars(raw, d.request.LookbackBars)
			owned := make([]series.Bar, len(axis))
			for i, bar := range axis {
				owned[i].Timestamp = bar.Timestamp
				if v, ok := bar.DailyFields[name]; ok {
					owned[i].DailyFields = map[string]float64{name: v}
				}
			}
			bars[code] = owned
		}
		if err := port.LoadDailyFields(ctx, d.request.AsOfDate, []string{name}, bars); err != nil {
			return series.Series{}, err
		}
		d.fields[name] = bars
	}
	if !d.canonical {
		stock.bars = tailBars(d.bars[stock.stockCode], d.request.LookbackBars)
	}
	return dailyFieldSeries(bars[stock.stockCode], name), nil
}

func (d *controlData) financial(ctx context.Context, name, code string) (float64, bool, error) {
	snapshot, ok := d.metrics[name]
	if !ok {
		var err error
		snapshot, err = d.port.LoadFinancialsLatest(ctx, domainEval.FinancialsRequest{
			StockCodes: d.request.StockCodes, Metrics: []string{name},
			AsOfDate: d.request.AsOfDate, DataVersion: d.request.DataVersion,
		})
		if err != nil {
			return 0, false, fmt.Errorf("evaluator: load financials: %w", err)
		}
		d.metrics[name] = snapshot
	}
	v, found := snapshot[code][name]
	return v, found, nil
}
