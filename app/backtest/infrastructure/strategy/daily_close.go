package strategy

import (
	"sort"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	market "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	eval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

type closeWindow []market.Bar

func (b closeWindow) Len() int         { return len(b) }
func (b closeWindow) At(i int) float64 { return b[i].Close }

func (p replayDataPort) DailyClose(req eval.BarsRequest, code string) series.Samples {
	bars := visibleReplayBars(p.bars[code], req)
	if p.requireSessionBar && len(bars) > 0 && !bars[len(bars)-1].TradeDate.Equal(req.AsOfDate) {
		return closeWindow(nil)
	}
	return closeWindow(bars)
}

func visibleReplayBars(bars []market.Bar, req eval.BarsRequest) []market.Bar {
	end := sort.Search(len(bars), func(i int) bool { return bars[i].TradeDate.After(req.AsOfDate) })
	start := 0
	if req.LookbackBars > 0 && end-1 > req.LookbackBars {
		start = end - 1 - req.LookbackBars
	}
	return bars[start:end]
}

// A runner gives each day and attempt its own scratch map. Check the input
// again here so a changed context or replaced bar slice cannot alias an old
// column, even when the code and pricing version stay the same.
type meanScope struct {
	requireSessionBar                          bool
	owner                                      int64
	profile, version, daily, account, revision string
	cutoff, asOf                               time.Time
	archived                                   bool
	proof                                      *replaydata.Snapshot
}

type meanSource struct {
	code  string
	first *market.Bar
	size  int
}

func (p replayDataPort) source(code string) meanSource {
	rows := p.bars[code]
	source := meanSource{code: code, size: len(rows)}
	if len(rows) != 0 {
		source.first = &rows[0]
	}
	return source
}

type meanKey struct{ lookback, period int }
type meanCache struct {
	maxRows int
	scope   meanScope
	sources []meanSource
	columns map[meanKey]*eval.DailyMeanColumn
}

func (m *meanCache) matches(p replayDataPort, codes []string) bool {
	if m == nil || m.scope != p.scope || len(m.sources) != len(codes) {
		return false
	}
	for i, code := range codes {
		if m.sources[i] != p.source(code) {
			return false
		}
	}
	return true
}

func (p replayDataPort) MeanColumn(req eval.BarsRequest, period int) *eval.DailyMeanColumn {
	if p.runtime == nil || req.Timeframe != "day" || req.AsOfDate != p.scope.asOf || req.DataVersion != p.scope.version {
		return nil
	}
	m, _ := p.runtime[executor.DailyMeanKey].(*meanCache)
	if !m.matches(p, req.StockCodes) {
		m = &meanCache{scope: p.scope, sources: make([]meanSource, len(req.StockCodes)), columns: make(map[meanKey]*eval.DailyMeanColumn)}
		all := req
		all.LookbackBars = 0
		for i, code := range req.StockCodes {
			m.sources[i] = p.source(code)
			m.maxRows = max(m.maxRows, len(visibleReplayBars(p.bars[code], all)))
		}
		p.runtime[executor.DailyMeanKey] = m
	}
	// Any two lookbacks covering the largest visible history expose
	// exactly the same prefix for every stock, even before warmup completes.
	lookback := m.maxRows - 1
	if req.LookbackBars > 0 {
		lookback = min(lookback, req.LookbackBars)
	}
	key := meanKey{lookback, period}
	if c := m.columns[key]; c != nil {
		return c
	}
	const maxMeanColumns = 8
	if len(m.columns) >= maxMeanColumns {
		return nil
	}
	col := &eval.DailyMeanColumn{Values: make([]float64, len(req.StockCodes))}
	m.columns[key] = col
	return col
}
