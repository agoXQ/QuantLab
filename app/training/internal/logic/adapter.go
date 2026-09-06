package logic

import (
	"context"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	appTraining "github.com/agoXQ/QuantLab/app/training/application/training"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	"github.com/agoXQ/QuantLab/app/training/pb"
	"github.com/agoXQ/QuantLab/app/user/interfaces/middleware"
)

func userIDFromContext(ctx context.Context) int64 { return middleware.UserIDFromContext(ctx) }

func modeFromProto(v pb.TrainingMode) dom.Mode {
	switch v {
	case pb.TrainingMode_SPECIFIED_DATE:
		return dom.ModeSpecifiedDate
	default:
		return dom.ModeBlindRandom
	}
}

func modeToProto(v dom.Mode) pb.TrainingMode {
	if v == dom.ModeSpecifiedDate {
		return pb.TrainingMode_SPECIFIED_DATE
	}
	return pb.TrainingMode_BLIND_RANDOM
}

func stageFromProto(v pb.KLineStage) dom.Stage {
	if v == pb.KLineStage_CLOSE_STAGE {
		return dom.StageClose
	}
	return dom.StageOpen
}

func stageToProto(v dom.Stage) pb.KLineStage {
	if v == dom.StageClose {
		return pb.KLineStage_CLOSE_STAGE
	}
	return pb.KLineStage_OPEN_STAGE
}

func sideFromProto(v pb.OrderSide) dom.OrderSide {
	if v == pb.OrderSide_SELL {
		return dom.SideSell
	}
	return dom.SideBuy
}

func sideToProto(v dom.OrderSide) pb.OrderSide {
	if v == dom.SideSell {
		return pb.OrderSide_SELL
	}
	return pb.OrderSide_BUY
}

func orderTypeFromProto(v pb.OrderType) dom.OrderType {
	switch v {
	case pb.OrderType_LIMIT:
		return dom.OrderTypeLimit
	case pb.OrderType_TAKE_PROFIT:
		return dom.OrderTypeTakeProfit
	case pb.OrderType_STOP_LOSS:
		return dom.OrderTypeStopLoss
	case pb.OrderType_MARGIN_BUY:
		return dom.OrderTypeMarginBuy
	case pb.OrderType_SHORT_SELL:
		return dom.OrderTypeShortSell
	default:
		return dom.OrderTypeMarket
	}
}

func orderTypeToProto(v dom.OrderType) pb.OrderType {
	switch v {
	case dom.OrderTypeLimit:
		return pb.OrderType_LIMIT
	case dom.OrderTypeTakeProfit:
		return pb.OrderType_TAKE_PROFIT
	case dom.OrderTypeStopLoss:
		return pb.OrderType_STOP_LOSS
	case dom.OrderTypeMarginBuy:
		return pb.OrderType_MARGIN_BUY
	case dom.OrderTypeShortSell:
		return pb.OrderType_SHORT_SELL
	default:
		return pb.OrderType_MARKET
	}
}

func tifFromProto(v pb.TimeInForce) dom.TimeInForce {
	switch v {
	case pb.TimeInForce_STAGE:
		return dom.TimeInForceStage
	case pb.TimeInForce_GTC:
		return dom.TimeInForceGTC
	default:
		return dom.TimeInForceDay
	}
}

func tifToProto(v dom.TimeInForce) pb.TimeInForce {
	switch v {
	case dom.TimeInForceStage:
		return pb.TimeInForce_STAGE
	case dom.TimeInForceGTC:
		return pb.TimeInForce_GTC
	default:
		return pb.TimeInForce_DAY
	}
}

func opportunityStatusToProto(v dom.OpportunityStatus) pb.OpportunityStatus {
	switch v {
	case dom.OpportunityLocked:
		return pb.OpportunityStatus_LOCKED
	case dom.OpportunityInProgress:
		return pb.OpportunityStatus_IN_PROGRESS
	case dom.OpportunityCompleted:
		return pb.OpportunityStatus_OPPORTUNITY_COMPLETED
	default:
		return pb.OpportunityStatus_UNLOCKED
	}
}

func sessionStatusToProto(v dom.SessionStatus) pb.SessionStatus {
	switch v {
	case dom.SessionCreated:
		return pb.SessionStatus_CREATED
	case dom.SessionCompleting:
		return pb.SessionStatus_COMPLETING
	case dom.SessionCompleted:
		return pb.SessionStatus_COMPLETED
	case dom.SessionCancelled:
		return pb.SessionStatus_CANCELLED
	case dom.SessionFailed:
		return pb.SessionStatus_FAILED
	case dom.SessionBankruptSettled:
		return pb.SessionStatus_BANKRUPT_SETTLED
	default:
		return pb.SessionStatus_RUNNING
	}
}

func orderStatusToProto(v dom.OrderStatus) pb.OrderStatus {
	switch v {
	case dom.OrderFilled:
		return pb.OrderStatus_FILLED
	case dom.OrderCancelled:
		return pb.OrderStatus_CANCELLED_ORDER
	case dom.OrderExpired:
		return pb.OrderStatus_EXPIRED
	case dom.OrderRejected:
		return pb.OrderStatus_REJECTED
	default:
		return pb.OrderStatus_PENDING
	}
}

func feeConfig(in *pb.FeeConfig) dom.FeeConfig {
	if in == nil {
		return dom.FeeConfig{}
	}
	return dom.FeeConfig{BuyCommissionRate: in.BuyCommissionRate, SellCommissionRate: in.SellCommissionRate, StampTaxRate: in.StampTaxRate, TransferFeeRate: in.TransferFeeRate, MinCommission: in.MinCommission}
}

func filterConfig(in *pb.FilterConfig) dom.FilterConfig {
	if in == nil {
		return dom.FilterConfig{}
	}
	return dom.FilterConfig{ExcludeSuspended: in.ExcludeSuspended, ExcludeST: in.ExcludeSt, ExcludeDelisted: in.ExcludeDelisted, MinListingDays: int(in.MinListingDays), ExcludeIlliquid: in.ExcludeIlliquid, ExcludeLimitUntradable: in.ExcludeLimitUntradable}
}

func orderConfig(in *pb.OrderConfig) dom.OrderConfig {
	if in == nil {
		return dom.OrderConfig{}
	}
	return dom.OrderConfig{EnableLimitOrder: in.EnableLimitOrder, DefaultTimeInForce: tifFromProto(in.DefaultTimeInForce), EnableTakeProfitStopLoss: in.EnableTakeProfitStopLoss}
}

func marginConfig(in *pb.MarginConfig) dom.MarginConfig {
	if in == nil {
		return dom.MarginConfig{}
	}
	return dom.MarginConfig{MarginEnabled: in.MarginEnabled, ShortEnabled: in.ShortEnabled, MaxLeverage: in.MaxLeverage, MarginInterestRate: in.MarginInterestRate, ShortFeeRate: in.ShortFeeRate, MaintenanceMarginRatio: in.MaintenanceMarginRatio, WarningMarginRatio: in.WarningMarginRatio}
}

func feeConfigToProto(in dom.FeeConfig) *pb.FeeConfig {
	return &pb.FeeConfig{BuyCommissionRate: in.BuyCommissionRate, SellCommissionRate: in.SellCommissionRate, StampTaxRate: in.StampTaxRate, TransferFeeRate: in.TransferFeeRate, MinCommission: in.MinCommission}
}

func orderConfigToProto(in dom.OrderConfig) *pb.OrderConfig {
	return &pb.OrderConfig{EnableLimitOrder: in.EnableLimitOrder, DefaultTimeInForce: tifToProto(in.DefaultTimeInForce), EnableTakeProfitStopLoss: in.EnableTakeProfitStopLoss}
}

func marginConfigToProto(in dom.MarginConfig) *pb.MarginConfig {
	return &pb.MarginConfig{MarginEnabled: in.MarginEnabled, ShortEnabled: in.ShortEnabled, MaxLeverage: in.MaxLeverage, MarginInterestRate: in.MarginInterestRate, ShortFeeRate: in.ShortFeeRate, MaintenanceMarginRatio: in.MaintenanceMarginRatio, WarningMarginRatio: in.WarningMarginRatio}
}

func opportunityToProto(o *dom.Opportunity, reveal bool) *pb.TrainingOpportunity {
	if o == nil {
		return nil
	}
	view := &pb.TrainingOpportunity{OpportunityId: o.OpportunityID, BatchId: o.BatchID, DisplayName: displayName(o, reveal), Market: o.Market, Exchange: o.Exchange, BarCount: int32(o.BarCount), SequenceNo: int32(o.SequenceNo), BlindMode: o.BlindMode, Status: opportunityStatusToProto(o.Status), SessionId: o.SessionID}
	if reveal || !o.BlindMode {
		view.Symbol = o.Symbol
		view.SecurityName = o.SecurityName
		view.StartTradeDate = o.StartTradeDate
		view.EndTradeDate = o.EndTradeDate
	}
	return view
}

func opportunitiesToProto(items []*dom.Opportunity, reveal bool) []*pb.TrainingOpportunity {
	out := make([]*pb.TrainingOpportunity, 0, len(items))
	for _, item := range items {
		out = append(out, opportunityToProto(item, reveal))
	}
	return out
}

func sessionToProto(view *appTraining.SessionView) *pb.TrainingSession {
	if view == nil || view.Session == nil {
		return nil
	}
	s := view.Session
	reveal := !s.BlindMode || s.Status == dom.SessionCompleted || s.Status == dom.SessionBankruptSettled
	out := &pb.TrainingSession{SessionId: s.SessionID, OpportunityId: s.OpportunityID, DisplayName: displayNameFromSession(s, reveal), Status: sessionStatusToProto(s.Status), Mode: modeToProto(s.Mode), BlindMode: s.BlindMode, CurrentBarIndex: int32(s.CurrentBarIndex), CurrentStage: stageToProto(s.CurrentStage), InitialAsset: s.InitialAsset, CurrentCash: s.CurrentCash, FrozenCash: s.FrozenCash, CurrentAsset: s.CurrentAsset, Position: positionToProto(view.Position), RevealedBars: barsToProto(view.Bars, s, reveal), Orders: ordersToProto(view.Orders), Trades: tradesToProto(view.Trades), AccountSnapshot: snapshotToProto(view.Snapshot), SourceStrategyId: s.SourceStrategyID, SourceVersionId: s.SourceVersionID, StartTradeDate: s.StartTradeDate, EndTradeDate: s.EndTradeDate, BarCount: int32(s.BarCount), FeeConfig: feeConfigToProto(s.FeeConfig), OrderConfig: orderConfigToProto(s.OrderConfig), MarginConfig: marginConfigToProto(s.MarginConfig)}
	if reveal {
		out.Symbol = s.Symbol
		out.SecurityName = s.SecurityName
	}
	return out
}

func displayName(o *dom.Opportunity, reveal bool) string {
	if reveal || !o.BlindMode {
		return o.SecurityName
	}
	return "匿名股票"
}

func displayNameFromSession(s *dom.Session, reveal bool) string {
	if reveal || !s.BlindMode {
		return s.SecurityName
	}
	return "匿名股票"
}

func barsToProto(items []dom.Bar, session *dom.Session, reveal bool) []*pb.KLineBar {
	out := make([]*pb.KLineBar, 0, len(items))
	for _, bar := range items {
		partial := bar.BarIndex == session.CurrentBarIndex && session.CurrentStage == dom.StageOpen && session.Status == dom.SessionRunning
		view := &pb.KLineBar{BarIndex: int32(bar.BarIndex), Open: bar.Open, LimitUp: bar.LimitUp, LimitDown: bar.LimitDown, LimitStatus: string(bar.LimitStatus), Tradable: bar.Tradable, Partial: partial}
		if reveal {
			view.TradeDate = bar.TradeDate
		}
		if !partial {
			view.Close = bar.Close
			view.High = bar.High
			view.Low = bar.Low
			view.Volume = bar.Volume
			view.Amount = bar.Amount
			view.PctChange = bar.PctChange
		}
		out = append(out, view)
	}
	return out
}

func positionToProto(p *dom.Position) *pb.TrainingPosition {
	if p == nil {
		return nil
	}
	return &pb.TrainingPosition{Symbol: p.Symbol, TotalQuantity: p.TotalQuantity, AvailableQuantity: p.AvailableQty, FrozenQuantity: p.FrozenQty, TodayBuyQuantity: p.TodayBuyQty, AvgCostPrice: p.AvgCostPrice, MarketValue: p.MarketValue, UnrealizedPnl: p.UnrealizedPnL, RealizedPnl: p.RealizedPnL}
}

func orderToProto(o *dom.Order) *pb.TrainingOrder {
	if o == nil {
		return nil
	}
	return &pb.TrainingOrder{OrderId: o.OrderID, SessionId: o.SessionID, Side: sideToProto(o.Side), OrderType: orderTypeToProto(o.OrderType), Price: o.Price, Quantity: o.Quantity, HandCount: o.HandCount, Stage: stageToProto(o.Stage), BarIndex: int32(o.BarIndex), TradeDate: o.TradeDate, TimeInForce: tifToProto(o.TimeInForce), Status: orderStatusToProto(o.Status), FrozenCash: o.FrozenCash, FrozenQuantity: o.FrozenQuantity, RejectReason: o.RejectReason, CreatedAt: o.CreatedAt.Unix()}
}

func ordersToProto(items []*dom.Order) []*pb.TrainingOrder {
	out := make([]*pb.TrainingOrder, 0, len(items))
	for _, item := range items {
		out = append(out, orderToProto(item))
	}
	return out
}

func tradeToProto(t *dom.Trade) *pb.TrainingTrade {
	if t == nil {
		return nil
	}
	return &pb.TrainingTrade{TradeId: t.TradeID, OrderId: t.OrderID, SessionId: t.SessionID, Side: sideToProto(t.Side), Price: t.Price, Quantity: t.Quantity, Amount: t.Amount, Commission: t.Commission, StampTax: t.StampTax, TransferFee: t.TransferFee, TotalFee: t.TotalFee, Stage: stageToProto(t.Stage), BarIndex: int32(t.BarIndex), TradeDate: t.TradeDate, CreatedAt: t.CreatedAt.Unix()}
}

func tradesToProto(items []*dom.Trade) []*pb.TrainingTrade {
	out := make([]*pb.TrainingTrade, 0, len(items))
	for _, item := range items {
		out = append(out, tradeToProto(item))
	}
	return out
}

func snapshotToProto(s *dom.Snapshot) *pb.AccountSnapshot {
	if s == nil {
		return nil
	}
	return &pb.AccountSnapshot{SnapshotId: s.SnapshotID, BarIndex: int32(s.BarIndex), Stage: stageToProto(s.Stage), TradeDate: s.TradeDate, Cash: s.Cash, FrozenCash: s.FrozenCash, PositionQuantity: s.PositionQuantity, AvailableQuantity: s.AvailableQty, FrozenQuantity: s.FrozenQty, MarketValue: s.MarketValue, TotalAsset: s.TotalAsset, Drawdown: s.Drawdown, CreatedAt: s.CreatedAt.Unix()}
}

func snapshotsToProto(items []*dom.Snapshot) []*pb.AccountSnapshot {
	out := make([]*pb.AccountSnapshot, 0, len(items))
	for _, item := range items {
		out = append(out, snapshotToProto(item))
	}
	return out
}

func resultToProto(r *dom.Result) *pb.TrainingResult {
	if r == nil {
		return nil
	}
	out := &pb.TrainingResult{ResultId: r.ResultID, SessionId: r.SessionID, Symbol: r.Symbol, SecurityName: r.SecurityName, StartTradeDate: r.StartTradeDate, EndTradeDate: r.EndTradeDate, InitialAsset: r.InitialAsset, FinalAsset: r.FinalAsset, ProfitAmount: r.ProfitAmount, ReturnRate: r.ReturnRate, IsWin: r.IsWin, MaxDrawdown: r.MaxDrawdown, TradeCount: r.TradeCount, HoldingDays: r.HoldingDays, TotalFee: r.TotalFee, ForcedLiquidation: r.ForcedLiquidation, BankruptAfterCompleted: r.BankruptAfterCompletion, CompletedAt: r.CompletedAt.Unix(), SourceStrategyId: r.SourceStrategyID, SourceVersionId: r.SourceVersionID}
	if r.ProfitLossRatio != nil {
		out.ProfitLossRatio = *r.ProfitLossRatio
	}
	if r.SuccessRate != nil {
		out.SuccessRate = *r.SuccessRate
	}
	return out
}

func resultsToProto(items []*dom.Result) []*pb.TrainingResult {
	out := make([]*pb.TrainingResult, 0, len(items))
	for _, item := range items {
		out = append(out, resultToProto(item))
	}
	return out
}

func accountToProto(a *dom.Account) *pb.TrainingAccount {
	if a == nil {
		return nil
	}
	winRate := 0.0
	if a.TrainingCount > 0 {
		winRate = float64(a.WinCount) / float64(a.TrainingCount)
	}
	out := &pb.TrainingAccount{Cash: a.Cash, FrozenCash: a.FrozenCash, TotalAsset: a.TotalAsset, CumulativeProfit: a.CumulativeProfit, CumulativeReturn: a.CumulativeReturn, TrainingCount: a.TrainingCount, WinCount: a.WinCount, WinRate: winRate, BankruptCount: a.BankruptCount, MaxDrawdown: a.MaxDrawdown, TotalTradeCount: a.TotalTradeCount, AvgHoldingDays: a.AvgHoldingDays, Status: string(a.Status)}
	if a.ProfitLossRatio != nil {
		out.ProfitLossRatio = *a.ProfitLossRatio
	}
	return out
}

func pageResponse(total, page, size int) *commonv1.PageResponse {
	return &commonv1.PageResponse{Total: int32(total), Page: int32(page), PageSize: int32(size)}
}
