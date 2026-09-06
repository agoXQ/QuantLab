// Package sample provides deterministic local adapters for the first training skeleton.
package sample

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

type Provider struct {
	clock func() time.Time
}

func NewProvider(clock func() time.Time) *Provider {
	if clock == nil {
		clock = time.Now
	}
	return &Provider{clock: clock}
}

func (p *Provider) Generate(ctx context.Context, req dom.CreateTrainingInput) (*dom.OpportunityBatch, []*dom.Opportunity, error) {
	_ = ctx
	now := p.clock()
	barCount := dom.NormalizeBarCount(req.BarCount)
	mode := req.Mode
	if mode == "" {
		mode = dom.ModeBlindRandom
	}
	market := req.Market
	if market == "" {
		market = "CN_A"
	}
	exchange := req.Exchange
	if exchange == "" {
		exchange = "SSE"
	}
	startDate := req.SelectedDate
	if startDate == "" {
		startDate = now.AddDate(0, -barCount/20-2, 0).Format("2006-01-02")
	}
	endDate := now.Format("2006-01-02")
	blind := mode == dom.ModeBlindRandom
	batchID := "tb_" + uuid.NewString()
	batch := &dom.OpportunityBatch{
		BatchID:          batchID,
		UserID:           req.UserID,
		Mode:             mode,
		FormulaID:        req.FormulaID,
		Market:           market,
		Exchange:         exchange,
		SelectedDate:     req.SelectedDate,
		AdjustmentType:   req.AdjustmentType,
		BarCount:         barCount,
		FilterConfig:     req.FilterConfig,
		FeeConfig:        req.FeeConfig,
		OrderConfig:      req.OrderConfig,
		MarginConfig:     req.MarginConfig,
		SourceStrategyID: req.SourceStrategyID,
		SourceVersionID:  req.SourceVersionID,
		Status:           "CREATED",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	count := 1
	if mode == dom.ModeSpecifiedDate {
		count = 3
	}
	opportunities := make([]*dom.Opportunity, 0, count)
	for i := 0; i < count; i++ {
		status := dom.OpportunityLocked
		if i == 0 {
			status = dom.OpportunityUnlocked
		}
		opportunities = append(opportunities, &dom.Opportunity{
			OpportunityID:  "op_" + uuid.NewString(),
			BatchID:        batchID,
			UserID:         req.UserID,
			Symbol:         sampleSymbol(i),
			SecurityName:   sampleName(i),
			Exchange:       exchange,
			Market:         market,
			StartTradeDate: startDate,
			EndTradeDate:   endDate,
			PreloadDate:    now.AddDate(0, -8, 0).Format("2006-01-02"),
			BarCount:       barCount,
			SequenceNo:     i + 1,
			BlindMode:      blind,
			Status:         status,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}
	return batch, opportunities, nil
}

func (p *Provider) LoadReplayBars(ctx context.Context, opportunity *dom.Opportunity, adjustment string) ([]dom.Bar, error) {
	_ = ctx
	_ = adjustment
	trainingCount := dom.NormalizeBarCount(opportunity.BarCount)
	count := dom.PreloadBarCount + trainingCount
	start, err := time.Parse("2006-01-02", opportunity.StartTradeDate)
	if err != nil {
		start = p.clock().AddDate(0, 0, -trainingCount)
	}
	start = start.AddDate(0, 0, -dom.PreloadBarCount)
	bars := make([]dom.Bar, 0, count)
	price := 10.0 + float64(len(opportunity.Symbol)%7)
	for i := 0; i < count; i++ {
		tradeDate := start.AddDate(0, 0, i).Format("2006-01-02")
		wave := math.Sin(float64(i)/3.0) * 0.18
		open := round2(price + wave)
		close := round2(open + math.Cos(float64(i)/4.0)*0.12)
		high := round2(math.Max(open, close) + 0.16)
		low := round2(math.Min(open, close) - 0.16)
		pct := 0.0
		if price > 0 {
			pct = (close - price) / price
		}
		bars = append(bars, dom.Bar{
			Symbol:      opportunity.Symbol,
			BarIndex:    i,
			TradeDate:   tradeDate,
			Open:        open,
			Close:       close,
			High:        high,
			Low:         low,
			Volume:      1_000_000 + float64(i*1000),
			Amount:      close * (1_000_000 + float64(i*1000)),
			PctChange:   pct,
			LimitUp:     round2(price * 1.1),
			LimitDown:   round2(price * 0.9),
			LimitStatus: dom.LimitStatusNone,
			Tradable:    true,
		})
		price = close
	}
	return bars, nil
}

func sampleSymbol(i int) string {
	codes := []string{"600000", "000001", "300001", "688001", "833001"}
	return codes[i%len(codes)]
}

func sampleName(i int) string {
	names := []string{"训练样本一", "训练样本二", "训练样本三", "训练样本四", "训练样本五"}
	return names[i%len(names)]
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
