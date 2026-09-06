package tests

import (
	"context"
	"testing"
	"time"

	appTraining "github.com/agoXQ/QuantLab/app/training/application/training"
	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	infraMemory "github.com/agoXQ/QuantLab/app/training/infrastructure/repository/memory"
	infraSample "github.com/agoXQ/QuantLab/app/training/infrastructure/sample"
)

func TestTrainingE2E_PersistsReplayRecordsAccountAndIsolatesUsers(t *testing.T) {
	ctx := context.Background()
	store := infraMemory.NewStore()
	clock := func() time.Time { return time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC) }
	svc := newTrainingServiceForE2E(store, clock)

	created, err := svc.CreateTraining(ctx, appTraining.CreateTrainingRequest{
		UserID:           42,
		Mode:             dom.ModeBlindRandom,
		BarCount:         3,
		SourceStrategyID: 1001,
		SourceVersionID:  2002,
		FeeConfig: dom.FeeConfig{
			BuyCommissionRate:  0,
			SellCommissionRate: 0,
			StampTaxRate:       0,
			TransferFeeRate:    0,
		},
		OrderConfig: dom.OrderConfig{
			EnableLimitOrder:         true,
			EnableTakeProfitStopLoss: true,
		},
	})
	if err != nil {
		t.Fatalf("CreateTraining: %v", err)
	}
	if len(created.Opportunities) != 1 {
		t.Fatalf("expected one blind opportunity, got %d", len(created.Opportunities))
	}

	view, err := svc.StartSession(ctx, 42, created.Opportunities[0].OpportunityID)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if _, err := svc.GetSession(ctx, 99, view.Session.SessionID); err != domainErr.ErrSessionNotFound {
		t.Fatalf("other user should not read session, got %v", err)
	}
	if !view.Session.OrderConfig.EnableLimitOrder || !view.Session.OrderConfig.EnableTakeProfitStopLoss {
		t.Fatalf("order config not inherited by session: %+v", view.Session.OrderConfig)
	}
	if _, err := svc.ListRecords(ctx, appTraining.RecordsRequest{UserID: 0}); err != domainErr.ErrInvalidUserID {
		t.Fatalf("anonymous records request should fail, got %v", err)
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
		t.Fatalf("PlaceOrder: %v", err)
	}
	if trade == nil {
		t.Fatal("expected market buy to fill")
	}

	result, err := svc.CompleteSession(ctx, 42, view.Session.SessionID)
	if err != nil {
		t.Fatalf("CompleteSession: %v", err)
	}
	if result.TradeCount < 2 {
		t.Fatalf("expected buy plus forced liquidation trades, got %d", result.TradeCount)
	}
	if !result.ForcedLiquidation {
		t.Fatal("expected non-empty holding to be forcibly liquidated at completion")
	}
	if result.SourceStrategyID != 1001 || result.SourceVersionID != 2002 {
		t.Fatalf("strategy metadata not preserved: %+v", result)
	}

	// Rebuild the application service over the same repositories to mimic a
	// process restart while keeping the persistence layer intact.
	svc = newTrainingServiceForE2E(store, clock)

	replay, err := svc.GetReplay(ctx, 42, view.Session.SessionID)
	if err != nil {
		t.Fatalf("GetReplay after restart: %v", err)
	}
	if replay.Result == nil || replay.Result.ResultID != result.ResultID {
		t.Fatalf("replay result mismatch: got %+v want %s", replay.Result, result.ResultID)
	}
	if len(replay.Bars) < dom.PreloadBarCount+3 {
		t.Fatalf("replay bars should include history and training bars, got %d", len(replay.Bars))
	}
	if len(replay.Orders) < 2 || len(replay.Trades) < 2 || len(replay.Snapshots) == 0 {
		t.Fatalf("replay missing artefacts: orders=%d trades=%d snapshots=%d", len(replay.Orders), len(replay.Trades), len(replay.Snapshots))
	}
	if _, err := svc.GetReplay(ctx, 99, view.Session.SessionID); err != domainErr.ErrSessionNotFound {
		t.Fatalf("other user should not replay session, got %v", err)
	}

	records, err := svc.ListRecords(ctx, appTraining.RecordsRequest{UserID: 42, Page: 1, PageSize: 10, SourceStrategyID: 1001})
	if err != nil {
		t.Fatalf("ListRecords after restart: %v", err)
	}
	if records.Total != 1 || len(records.Items) != 1 || records.Items[0].ResultID != result.ResultID {
		t.Fatalf("unexpected records: total=%d items=%+v", records.Total, records.Items)
	}
	heatmap, err := svc.Heatmap(ctx, 42, 100)
	if err != nil {
		t.Fatalf("Heatmap after restart: %v", err)
	}
	if len(heatmap) != 1 || heatmap[0].ResultID != result.ResultID {
		t.Fatalf("unexpected heatmap items: %+v", heatmap)
	}
	otherRecords, err := svc.ListRecords(ctx, appTraining.RecordsRequest{UserID: 99, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListRecords for other user: %v", err)
	}
	if otherRecords.Total != 0 || len(otherRecords.Items) != 0 {
		t.Fatalf("other user should have no records: %+v", otherRecords)
	}

	account, err := svc.GetAccount(ctx, 42)
	if err != nil {
		t.Fatalf("GetAccount after restart: %v", err)
	}
	if account.TrainingCount != 1 || account.TotalTradeCount != result.TradeCount || account.TotalAsset != result.FinalAsset {
		t.Fatalf("account stats not updated from result: account=%+v result=%+v", account, result)
	}
}

func newTrainingServiceForE2E(store *infraMemory.Store, clock func() time.Time) appTraining.Service {
	provider := infraSample.NewProvider(clock)
	return appTraining.NewService(appTraining.Dependencies{
		Accounts:  infraMemory.NewAccountRepository(store),
		Batches:   infraMemory.NewBatchRepository(store),
		Sessions:  infraMemory.NewSessionRepository(store),
		Generator: provider,
		Bars:      provider,
		Clock:     clock,
	})
}
