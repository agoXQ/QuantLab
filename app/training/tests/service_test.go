package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	appTraining "github.com/agoXQ/QuantLab/app/training/application/training"
	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	infraMemory "github.com/agoXQ/QuantLab/app/training/infrastructure/repository/memory"
	infraSample "github.com/agoXQ/QuantLab/app/training/infrastructure/sample"
)

func TestTrainingService_BasicLifecycle(t *testing.T) {
	store := infraMemory.NewStore()
	clock := func() time.Time { return time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC) }
	provider := infraSample.NewProvider(clock)
	svc := appTraining.NewService(appTraining.Dependencies{
		Accounts:  infraMemory.NewAccountRepository(store),
		Batches:   infraMemory.NewBatchRepository(store),
		Sessions:  infraMemory.NewSessionRepository(store),
		Generator: provider,
		Bars:      provider,
		Clock:     clock,
	})

	ctx := context.Background()
	created, err := svc.CreateTraining(ctx, appTraining.CreateTrainingRequest{
		UserID:   42,
		Mode:     dom.ModeBlindRandom,
		BarCount: 3,
		FeeConfig: dom.FeeConfig{
			BuyCommissionRate:  0,
			SellCommissionRate: 0,
			StampTaxRate:       0,
			TransferFeeRate:    0,
		},
	})
	if err != nil {
		t.Fatalf("CreateTraining() error = %v", err)
	}
	if len(created.Opportunities) != 1 {
		t.Fatalf("opportunities = %d, want 1", len(created.Opportunities))
	}
	if !created.Opportunities[0].BlindMode {
		t.Fatal("blind opportunity should be enabled")
	}

	view, err := svc.StartSession(ctx, 42, created.Opportunities[0].OpportunityID)
	if err != nil {
		t.Fatalf("StartSession() error = %v", err)
	}
	if view.Session.CurrentStage != dom.StageOpen {
		t.Fatalf("stage = %s, want open", view.Session.CurrentStage)
	}

	_, trade, view, err := svc.PlaceOrder(ctx, appTraining.PlaceOrderRequest{
		UserID:      42,
		SessionID:   view.Session.SessionID,
		Side:        dom.SideBuy,
		OrderType:   dom.OrderTypeMarket,
		HandCount:   1,
		TimeInForce: dom.TimeInForceStage,
	})
	if err != nil {
		t.Fatalf("PlaceOrder() error = %v", err)
	}
	if trade == nil || trade.Quantity != dom.SharesPerHand {
		t.Fatalf("trade = %#v, want 100 shares", trade)
	}
	if view.Position.AvailableQty != 0 || view.Position.TodayBuyQty != dom.SharesPerHand {
		t.Fatalf("position T+1 quantities = available %d today %d", view.Position.AvailableQty, view.Position.TodayBuyQty)
	}

	for view.Session.Status == dom.SessionRunning {
		view, err = svc.AdvanceStage(ctx, 42, view.Session.SessionID)
		if err != nil {
			t.Fatalf("AdvanceStage() error = %v", err)
		}
	}
	result, err := svc.GetResult(ctx, 42, view.Session.SessionID)
	if err != nil {
		t.Fatalf("GetResult() error = %v", err)
	}
	if result.TradeCount == 0 {
		t.Fatal("result should include at least one trade")
	}
	if result.FinalAsset <= 0 {
		t.Fatalf("final asset = %f", result.FinalAsset)
	}
}

func TestTrainingService_RejectsDisabledOrderTypes(t *testing.T) {
	store := infraMemory.NewStore()
	clock := func() time.Time { return time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC) }
	provider := infraSample.NewProvider(clock)
	svc := appTraining.NewService(appTraining.Dependencies{
		Accounts:  infraMemory.NewAccountRepository(store),
		Batches:   infraMemory.NewBatchRepository(store),
		Sessions:  infraMemory.NewSessionRepository(store),
		Generator: provider,
		Bars:      provider,
		Clock:     clock,
	})

	ctx := context.Background()
	created, err := svc.CreateTraining(ctx, appTraining.CreateTrainingRequest{
		UserID:      77,
		Mode:        dom.ModeBlindRandom,
		BarCount:    3,
		OrderConfig: dom.OrderConfig{EnableLimitOrder: false, EnableTakeProfitStopLoss: false},
	})
	if err != nil {
		t.Fatalf("CreateTraining() error = %v", err)
	}
	view, err := svc.StartSession(ctx, 77, created.Opportunities[0].OpportunityID)
	if err != nil {
		t.Fatalf("StartSession() error = %v", err)
	}

	for _, tc := range []struct {
		name      string
		orderType dom.OrderType
		price     float64
	}{
		{name: "limit", orderType: dom.OrderTypeLimit, price: 10.01},
		{name: "take profit", orderType: dom.OrderTypeTakeProfit, price: 10.01},
		{name: "stop loss", orderType: dom.OrderTypeStopLoss, price: 10.01},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := svc.PlaceOrder(ctx, appTraining.PlaceOrderRequest{
				UserID:      77,
				SessionID:   view.Session.SessionID,
				Side:        dom.SideBuy,
				OrderType:   tc.orderType,
				Price:       tc.price,
				HandCount:   1,
				TimeInForce: dom.TimeInForceStage,
			})
			if !errors.Is(err, domainErr.ErrOrderTypeDisabled) {
				t.Fatalf("expected ErrOrderTypeDisabled, got %v", err)
			}
		})
	}
}

func TestTrainingService_TakeProfitOrderTriggersOnAdvance(t *testing.T) {
	store := infraMemory.NewStore()
	clock := func() time.Time { return time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC) }
	provider := infraSample.NewProvider(clock)
	svc := appTraining.NewService(appTraining.Dependencies{
		Accounts:  infraMemory.NewAccountRepository(store),
		Batches:   infraMemory.NewBatchRepository(store),
		Sessions:  infraMemory.NewSessionRepository(store),
		Generator: provider,
		Bars:      provider,
		Clock:     clock,
	})

	ctx := context.Background()
	created, err := svc.CreateTraining(ctx, appTraining.CreateTrainingRequest{
		UserID:      88,
		Mode:        dom.ModeBlindRandom,
		BarCount:    3,
		OrderConfig: dom.OrderConfig{EnableTakeProfitStopLoss: true},
	})
	if err != nil {
		t.Fatalf("CreateTraining() error = %v", err)
	}
	view, err := svc.StartSession(ctx, 88, created.Opportunities[0].OpportunityID)
	if err != nil {
		t.Fatalf("StartSession() error = %v", err)
	}
	_, buyTrade, _, err := svc.PlaceOrder(ctx, appTraining.PlaceOrderRequest{
		UserID:      88,
		SessionID:   view.Session.SessionID,
		Side:        dom.SideBuy,
		OrderType:   dom.OrderTypeMarket,
		HandCount:   1,
		TimeInForce: dom.TimeInForceStage,
	})
	if err != nil {
		t.Fatalf("buy PlaceOrder() error = %v", err)
	}
	if buyTrade == nil {
		t.Fatal("expected buy trade")
	}
	for i := 0; i < 2; i++ {
		view, err = svc.AdvanceStage(ctx, 88, view.Session.SessionID)
		if err != nil {
			t.Fatalf("AdvanceStage(%d) error = %v", i, err)
		}
	}
	if view.Position.AvailableQty < dom.SharesPerHand {
		t.Fatalf("expected T+1 quantity available, got %d", view.Position.AvailableQty)
	}
	order, sellTrade, view, err := svc.PlaceOrder(ctx, appTraining.PlaceOrderRequest{
		UserID:      88,
		SessionID:   view.Session.SessionID,
		Side:        dom.SideSell,
		OrderType:   dom.OrderTypeTakeProfit,
		Price:       0.01,
		HandCount:   1,
		TimeInForce: dom.TimeInForceGTC,
	})
	if err != nil {
		t.Fatalf("take profit PlaceOrder() error = %v", err)
	}
	if sellTrade != nil || order.Status != dom.OrderPending {
		t.Fatalf("expected pending conditional order, order=%+v trade=%+v", order, sellTrade)
	}
	view, err = svc.AdvanceStage(ctx, 88, view.Session.SessionID)
	if err != nil {
		t.Fatalf("AdvanceStage trigger error = %v", err)
	}
	if view.Position.TotalQuantity != 0 {
		t.Fatalf("expected position closed by take profit, got %d", view.Position.TotalQuantity)
	}
	if len(view.Trades) < 2 {
		t.Fatalf("expected triggered sell trade, got %d trades", len(view.Trades))
	}
	if view.Trades[len(view.Trades)-1].Side != dom.SideSell {
		t.Fatalf("last trade side = %s, want SELL", view.Trades[len(view.Trades)-1].Side)
	}
}

func TestTrainingService_OpenStageBuyAllowedWhenCloseLimitUp(t *testing.T) {
	store := infraMemory.NewStore()
	clock := func() time.Time { return time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC) }
	provider := &limitUpCloseProvider{Provider: infraSample.NewProvider(clock)}
	svc := appTraining.NewService(appTraining.Dependencies{
		Accounts:  infraMemory.NewAccountRepository(store),
		Batches:   infraMemory.NewBatchRepository(store),
		Sessions:  infraMemory.NewSessionRepository(store),
		Generator: provider,
		Bars:      provider,
		Clock:     clock,
	})

	ctx := context.Background()
	created, err := svc.CreateTraining(ctx, appTraining.CreateTrainingRequest{UserID: 7, Mode: dom.ModeBlindRandom, BarCount: 3})
	if err != nil {
		t.Fatalf("CreateTraining() error = %v", err)
	}
	view, err := svc.StartSession(ctx, 7, created.Opportunities[0].OpportunityID)
	if err != nil {
		t.Fatalf("StartSession() error = %v", err)
	}
	_, trade, _, err := svc.PlaceOrder(ctx, appTraining.PlaceOrderRequest{
		UserID:      7,
		SessionID:   view.Session.SessionID,
		Side:        dom.SideBuy,
		OrderType:   dom.OrderTypeMarket,
		HandCount:   1,
		TimeInForce: dom.TimeInForceStage,
	})
	if err != nil {
		t.Fatalf("PlaceOrder() error = %v", err)
	}
	if trade == nil {
		t.Fatal("expected open-stage trade to fill")
	}
}

type limitUpCloseProvider struct{ *infraSample.Provider }

func (p *limitUpCloseProvider) LoadReplayBars(ctx context.Context, opportunity *dom.Opportunity, adjustment string) ([]dom.Bar, error) {
	bars, err := p.Provider.LoadReplayBars(ctx, opportunity, adjustment)
	if err != nil {
		return nil, err
	}
	idx := dom.PreloadBarCount
	prevClose := bars[idx-1].Close
	bars[idx].Open = prevClose
	bars[idx].Close = bars[idx].LimitUp
	bars[idx].High = bars[idx].LimitUp
	bars[idx].LimitStatus = dom.LimitStatusLimitUp
	return bars, nil
}
