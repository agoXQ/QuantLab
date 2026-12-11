package training

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

const (
	defaultPageSize          = 20
	maxPageSize              = 100
	defaultSessionBarWindow  = 120
	defaultSessionBarsLimit  = 80
	maxSessionBarsFetchLimit = 200
)

type Service interface {
	CreateTraining(ctx context.Context, in CreateTrainingRequest) (*CreateTrainingResult, error)
	ListOpportunities(ctx context.Context, userID int64, batchID string) ([]*dom.Opportunity, error)
	StartSession(ctx context.Context, userID int64, opportunityID string) (*SessionView, error)
	GetSession(ctx context.Context, userID int64, sessionID string) (*SessionView, error)
	GetActiveSession(ctx context.Context, userID int64) (*ActiveSession, error)
	ListSessionBars(ctx context.Context, userID int64, sessionID string, beforeBarIndex int, limit int) (*SessionBarsResult, error)
	AdvanceStage(ctx context.Context, userID int64, sessionID string) (*SessionView, error)
	PlaceOrder(ctx context.Context, in PlaceOrderRequest) (*dom.Order, *dom.Trade, *SessionView, error)
	CancelOrder(ctx context.Context, userID int64, sessionID, orderID string) (*dom.Order, *SessionView, error)
	CompleteSession(ctx context.Context, userID int64, sessionID string) (*dom.Result, error)
	GetResult(ctx context.Context, userID int64, sessionID string) (*dom.Result, error)
	GetReplay(ctx context.Context, userID int64, sessionID string) (*SessionView, error)
	GetAccount(ctx context.Context, userID int64) (*dom.Account, error)
	ResetAccount(ctx context.Context, userID int64) (*dom.Account, error)
	ListRecords(ctx context.Context, in RecordsRequest) (*RecordsResult, error)
	Heatmap(ctx context.Context, userID int64, limit int) ([]*dom.Result, error)
}

type Dependencies struct {
	Accounts  dom.AccountRepository
	Batches   dom.BatchRepository
	Sessions  dom.SessionRepository
	Generator OpportunityGenerator
	Bars      BarProvider
	Events    EventPublisher
	Clock     func() time.Time
}

type service struct {
	deps Dependencies
}

func NewService(deps Dependencies) Service {
	if deps.Clock == nil {
		deps.Clock = time.Now
	}
	if deps.Events == nil {
		deps.Events = noopPublisher{}
	}
	return &service{deps: deps}
}

func (s *service) now() time.Time { return s.deps.Clock() }

func (s *service) CreateTraining(ctx context.Context, in CreateTrainingRequest) (*CreateTrainingResult, error) {
	if in.UserID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	in.BarCount = dom.NormalizeBarCount(in.BarCount)
	if in.Mode == "" {
		in.Mode = dom.ModeBlindRandom
	}
	if in.Mode != dom.ModeBlindRandom && in.Mode != dom.ModeSpecifiedDate {
		return nil, domainErr.ErrInvalidTrainingMode
	}
	acct, err := s.ensureAccount(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	if acct.Status == dom.AccountBankrupt {
		return nil, domainErr.ErrAccountBankrupt
	}
	batch, opportunities, err := s.deps.Generator.Generate(ctx, in)
	if err != nil {
		return nil, err
	}
	if len(opportunities) == 0 {
		return nil, domainErr.ErrNoAvailableTrainingSample
	}
	return &CreateTrainingResult{Batch: batch, Opportunities: opportunities}, s.deps.Batches.Save(ctx, batch, opportunities)
}

func (s *service) ListOpportunities(ctx context.Context, userID int64, batchID string) ([]*dom.Opportunity, error) {
	if userID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	return s.deps.Batches.ListOpportunities(ctx, batchID, userID)
}

func (s *service) StartSession(ctx context.Context, userID int64, opportunityID string) (*SessionView, error) {
	if userID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	opportunity, err := s.deps.Batches.GetOpportunity(ctx, opportunityID, userID)
	if err != nil {
		return nil, err
	}
	if opportunity.Status == dom.OpportunityLocked {
		return nil, domainErr.ErrOpportunityLocked
	}
	if opportunity.SessionID != "" {
		return s.GetSession(ctx, userID, opportunity.SessionID)
	}
	batch, err := s.deps.Batches.Get(ctx, opportunity.BatchID, userID)
	if err != nil {
		return nil, err
	}
	acct, err := s.ensureAccount(ctx, userID)
	if err != nil {
		return nil, err
	}
	if acct.Status == dom.AccountBankrupt {
		return nil, domainErr.ErrAccountBankrupt
	}
	bars, err := s.deps.Bars.LoadReplayBars(ctx, opportunity, "")
	if err != nil {
		return nil, err
	}
	if len(bars) < opportunity.BarCount {
		return nil, domainErr.ErrNoAvailableTrainingSample
	}
	preloadCount := countPreloadBars(bars, opportunity.StartTradeDate)
	if preloadCount < dom.PreloadBarCount {
		return nil, domainErr.ErrNoAvailableTrainingSample
	}
	trainingEndIndex := preloadCount + opportunity.BarCount - 1
	if trainingEndIndex >= len(bars) {
		return nil, domainErr.ErrNoAvailableTrainingSample
	}
	now := s.now()
	session := &dom.Session{
		SessionID:        newID("ts"),
		OpportunityID:    opportunity.OpportunityID,
		UserID:           userID,
		Symbol:           opportunity.Symbol,
		SecurityName:     opportunity.SecurityName,
		Market:           opportunity.Market,
		Exchange:         opportunity.Exchange,
		Mode:             modeFromBlind(opportunity.BlindMode),
		BlindMode:        opportunity.BlindMode,
		Status:           dom.SessionRunning,
		StartTradeDate:   opportunity.StartTradeDate,
		EndTradeDate:     opportunity.EndTradeDate,
		PreloadDate:      opportunity.PreloadDate,
		BarCount:         opportunity.BarCount,
		CurrentBarIndex:  preloadCount,
		CurrentStage:     dom.StageOpen,
		InitialAsset:     acct.TotalAsset,
		InitialCash:      acct.Cash,
		CurrentCash:      acct.Cash,
		CurrentAsset:     acct.TotalAsset,
		FeeConfig:        batch.FeeConfig,
		OrderConfig:      batch.OrderConfig,
		MarginConfig:     batch.MarginConfig,
		SourceStrategyID: batch.SourceStrategyID,
		SourceVersionID:  batch.SourceVersionID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	for i := range bars {
		bars[i].SessionID = session.SessionID
		bars[i].UserID = userID
		bars[i].Symbol = opportunity.Symbol
		bars[i].BarIndex = i
	}
	position := &dom.Position{SessionID: session.SessionID, UserID: userID, Symbol: opportunity.Symbol}
	if err := s.deps.Sessions.SaveSession(ctx, session); err != nil {
		return nil, err
	}
	if err := s.deps.Sessions.SaveBars(ctx, bars); err != nil {
		return nil, err
	}
	if err := s.deps.Sessions.SavePosition(ctx, position); err != nil {
		return nil, err
	}
	opportunity.Status = dom.OpportunityInProgress
	opportunity.SessionID = session.SessionID
	opportunity.UpdatedAt = now
	if err := s.deps.Batches.UpdateOpportunity(ctx, opportunity); err != nil {
		return nil, err
	}
	snap, err := s.createSnapshot(ctx, session, position, &bars[preloadCount])
	if err != nil {
		return nil, err
	}
	return s.view(ctx, session, snap)
}

func (s *service) GetSession(ctx context.Context, userID int64, sessionID string) (*SessionView, error) {
	session, err := s.deps.Sessions.GetSession(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, session, nil)
}

func (s *service) GetActiveSession(ctx context.Context, userID int64) (*ActiveSession, error) {
	if userID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	session, err := s.deps.Sessions.FindActiveSession(ctx, userID)
	if err != nil || session == nil {
		return nil, err
	}
	opportunity, err := s.deps.Batches.GetOpportunity(ctx, session.OpportunityID, userID)
	if err != nil {
		return nil, err
	}
	view, err := s.view(ctx, session, nil)
	if err != nil {
		return nil, err
	}
	return &ActiveSession{View: view, BatchID: opportunity.BatchID}, nil
}

func (s *service) ListSessionBars(ctx context.Context, userID int64, sessionID string, beforeBarIndex int, limit int) (*SessionBarsResult, error) {
	session, err := s.deps.Sessions.GetSession(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultSessionBarsLimit
	}
	if limit > maxSessionBarsFetchLimit {
		limit = maxSessionBarsFetchLimit
	}
	bars, err := s.deps.Sessions.ListBars(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	if beforeBarIndex <= 0 {
		return &SessionBarsResult{Session: session, Bars: nil, HasMore: false}, nil
	}
	if beforeBarIndex > session.CurrentBarIndex+1 {
		beforeBarIndex = session.CurrentBarIndex + 1
	}
	start := beforeBarIndex - limit
	if start < 0 {
		start = 0
	}
	end := beforeBarIndex
	if end > len(bars) {
		end = len(bars)
	}
	if start > end {
		start = end
	}
	out := make([]dom.Bar, end-start)
	copy(out, bars[start:end])
	return &SessionBarsResult{Session: session, Bars: out, HasMore: start > 0}, nil
}

func (s *service) AdvanceStage(ctx context.Context, userID int64, sessionID string) (*SessionView, error) {
	session, err := s.deps.Sessions.GetSession(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	if session.Status != dom.SessionRunning {
		return nil, domainErr.ErrSessionNotRunning
	}
	position, err := s.deps.Sessions.GetPosition(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	bar, err := s.deps.Sessions.GetBar(ctx, sessionID, userID, session.CurrentBarIndex)
	if err != nil {
		return nil, err
	}
	if err := s.matchPendingOrders(ctx, session, position, bar); err != nil {
		return nil, err
	}
	snap, err := s.createSnapshot(ctx, session, position, bar)
	if err != nil {
		return nil, err
	}
	if session.CurrentStage == dom.StageOpen {
		session.CurrentStage = dom.StageClose
	} else {
		bars, err := s.deps.Sessions.ListBars(ctx, session.SessionID, session.UserID)
		if err != nil {
			return nil, err
		}
		if session.CurrentBarIndex >= trainingEndIndex(session, bars) {
			if _, err := s.completeSession(ctx, session, position, true); err != nil {
				return nil, err
			}
			return s.view(ctx, session, snap)
		}
		session.CurrentBarIndex++
		session.CurrentStage = dom.StageOpen
		position.AvailableQty += position.TodayBuyQty
		position.TodayBuyQty = 0
		if err := s.deps.Sessions.SavePosition(ctx, position); err != nil {
			return nil, err
		}
	}
	session.UpdatedAt = s.now()
	if err := s.deps.Sessions.UpdateSession(ctx, session); err != nil {
		return nil, err
	}
	return s.view(ctx, session, snap)
}

func (s *service) PlaceOrder(ctx context.Context, in PlaceOrderRequest) (*dom.Order, *dom.Trade, *SessionView, error) {
	if in.UserID <= 0 {
		return nil, nil, nil, domainErr.ErrInvalidUserID
	}
	if in.HandCount <= 0 {
		return nil, nil, nil, domainErr.ErrInvalidHandCount
	}
	session, err := s.deps.Sessions.GetSession(ctx, in.SessionID, in.UserID)
	if err != nil {
		return nil, nil, nil, err
	}
	if session.Status != dom.SessionRunning {
		return nil, nil, nil, domainErr.ErrSessionNotRunning
	}
	position, err := s.deps.Sessions.GetPosition(ctx, session.SessionID, in.UserID)
	if err != nil {
		return nil, nil, nil, err
	}
	bar, err := s.deps.Sessions.GetBar(ctx, session.SessionID, in.UserID, session.CurrentBarIndex)
	if err != nil {
		return nil, nil, nil, err
	}
	order := &dom.Order{
		OrderID:       newID("to"),
		ClientOrderID: in.ClientOrderID,
		SessionID:     session.SessionID,
		UserID:        in.UserID,
		Symbol:        session.Symbol,
		Side:          in.Side,
		OrderType:     in.OrderType,
		Price:         in.Price,
		Quantity:      in.HandCount * dom.SharesPerHand,
		HandCount:     in.HandCount,
		Stage:         session.CurrentStage,
		BarIndex:      session.CurrentBarIndex,
		TradeDate:     bar.TradeDate,
		TimeInForce:   normalizeTimeInForce(in.TimeInForce),
		Status:        dom.OrderPending,
		CreatedAt:     s.now(),
	}
	if order.OrderType == "" {
		order.OrderType = dom.OrderTypeMarket
	}
	if !isOrderTypeEnabled(order.OrderType, session.OrderConfig) {
		return nil, nil, nil, domainErr.ErrOrderTypeDisabled
	}
	if isPricedPendingOrder(order.OrderType) && !dom.IsValidPriceTick(order.Price) {
		return nil, nil, nil, domainErr.ErrInvalidPriceTick
	}
	if isConditionalSellOrder(order.OrderType) && order.Side != dom.SideSell {
		return nil, nil, nil, domainErr.ErrInvalidOrderSide
	}
	trade, err := s.submitOrder(session, position, bar, order)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := s.deps.Sessions.SaveOrder(ctx, order); err != nil {
		return nil, nil, nil, err
	}
	if trade != nil {
		if err := s.deps.Sessions.SaveTrade(ctx, trade); err != nil {
			return nil, nil, nil, err
		}
	}
	if err := s.deps.Sessions.SavePosition(ctx, position); err != nil {
		return nil, nil, nil, err
	}
	session.CurrentAsset = position.MarketValue + session.CurrentCash
	session.FrozenCash = maxFloat(0, session.FrozenCash)
	session.UpdatedAt = s.now()
	if err := s.deps.Sessions.UpdateSession(ctx, session); err != nil {
		return nil, nil, nil, err
	}
	view, err := s.view(ctx, session, nil)
	return order, trade, view, err
}

func isOrderTypeEnabled(orderType dom.OrderType, cfg dom.OrderConfig) bool {
	switch orderType {
	case "", dom.OrderTypeMarket:
		return true
	case dom.OrderTypeLimit:
		return cfg.EnableLimitOrder
	case dom.OrderTypeTakeProfit, dom.OrderTypeStopLoss:
		return cfg.EnableTakeProfitStopLoss
	default:
		return false
	}
}

func isPricedPendingOrder(orderType dom.OrderType) bool {
	return orderType == dom.OrderTypeLimit || orderType == dom.OrderTypeTakeProfit || orderType == dom.OrderTypeStopLoss
}

func isConditionalSellOrder(orderType dom.OrderType) bool {
	return orderType == dom.OrderTypeTakeProfit || orderType == dom.OrderTypeStopLoss
}

func (s *service) CancelOrder(ctx context.Context, userID int64, sessionID, orderID string) (*dom.Order, *SessionView, error) {
	order, err := s.deps.Sessions.GetOrder(ctx, orderID, userID)
	if err != nil {
		return nil, nil, err
	}
	if order.SessionID != sessionID || order.Status != dom.OrderPending {
		return nil, nil, domainErr.ErrOrderNotCancellable
	}
	session, err := s.deps.Sessions.GetSession(ctx, sessionID, userID)
	if err != nil {
		return nil, nil, err
	}
	position, err := s.deps.Sessions.GetPosition(ctx, sessionID, userID)
	if err != nil {
		return nil, nil, err
	}
	if order.FrozenCash > 0 {
		session.FrozenCash -= order.FrozenCash
		session.CurrentCash += order.FrozenCash
		order.FrozenCash = 0
	}
	if order.FrozenQuantity > 0 {
		position.FrozenQty -= order.FrozenQuantity
		position.AvailableQty += order.FrozenQuantity
		order.FrozenQuantity = 0
	}
	now := s.now()
	order.Status = dom.OrderCancelled
	order.CancelledAt = &now
	if err := s.deps.Sessions.UpdateOrder(ctx, order); err != nil {
		return nil, nil, err
	}
	if err := s.deps.Sessions.UpdateSession(ctx, session); err != nil {
		return nil, nil, err
	}
	if err := s.deps.Sessions.SavePosition(ctx, position); err != nil {
		return nil, nil, err
	}
	view, err := s.view(ctx, session, nil)
	return order, view, err
}

func (s *service) CompleteSession(ctx context.Context, userID int64, sessionID string) (*dom.Result, error) {
	session, err := s.deps.Sessions.GetSession(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	position, err := s.deps.Sessions.GetPosition(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	return s.completeSession(ctx, session, position, false)
}

func (s *service) GetResult(ctx context.Context, userID int64, sessionID string) (*dom.Result, error) {
	return s.deps.Sessions.GetResult(ctx, sessionID, userID)
}

func (s *service) GetReplay(ctx context.Context, userID int64, sessionID string) (*SessionView, error) {
	session, err := s.deps.Sessions.GetSession(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	view, err := s.view(ctx, session, nil)
	if err != nil {
		return nil, err
	}
	if session.Status == dom.SessionCompleted || session.Status == dom.SessionBankruptSettled {
		bars, err := s.deps.Sessions.ListBars(ctx, session.SessionID, session.UserID)
		if err != nil {
			return nil, err
		}
		view.Bars = bars
	}
	snapshots, err := s.deps.Sessions.ListSnapshots(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	view.Snapshots = snapshots
	return view, nil
}

func (s *service) GetAccount(ctx context.Context, userID int64) (*dom.Account, error) {
	return s.ensureAccount(ctx, userID)
}

func (s *service) ResetAccount(ctx context.Context, userID int64) (*dom.Account, error) {
	if userID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	acct, err := s.ensureAccount(ctx, userID)
	if err != nil {
		return nil, err
	}
	if acct.Status != dom.AccountBankrupt {
		return acct, nil
	}
	acct.Cash = dom.DefaultInitialAsset
	acct.FrozenCash = 0
	acct.TotalAsset = dom.DefaultInitialAsset
	acct.Status = dom.AccountActive
	acct.BankruptCount++
	acct.UpdatedAt = s.now()
	return acct, s.deps.Accounts.Save(ctx, acct)
}

func (s *service) ListRecords(ctx context.Context, in RecordsRequest) (*RecordsResult, error) {
	if in.UserID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	page := in.Page
	if page <= 0 {
		page = 1
	}
	size := in.PageSize
	if size <= 0 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		size = maxPageSize
	}
	items, total, err := s.deps.Sessions.ListResults(ctx, in.UserID, dom.ResultFilter{
		Page: page, PageSize: size, Symbol: in.Symbol, StartDate: in.StartDate, EndDate: in.EndDate, OnlyWin: in.OnlyWin, SourceStrategyID: in.SourceStrategyID, SourceVersionID: in.SourceVersionID,
	})
	if err != nil {
		return nil, err
	}
	return &RecordsResult{Items: items, Total: total, Page: page, Size: size}, nil
}

func (s *service) Heatmap(ctx context.Context, userID int64, limit int) ([]*dom.Result, error) {
	if userID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	items, _, err := s.deps.Sessions.ListResults(ctx, userID, dom.ResultFilter{Page: 1, PageSize: limit, Limit: limit})
	return items, err
}

func (s *service) ensureAccount(ctx context.Context, userID int64) (*dom.Account, error) {
	if userID <= 0 {
		return nil, domainErr.ErrInvalidUserID
	}
	acct, err := s.deps.Accounts.Get(ctx, userID)
	if err == nil && acct != nil {
		return acct, nil
	}
	acct = dom.NewAccount(userID, s.now())
	if err := s.deps.Accounts.Save(ctx, acct); err != nil {
		return nil, err
	}
	return acct, nil
}

func (s *service) submitOrder(session *dom.Session, position *dom.Position, bar *dom.Bar, order *dom.Order) (*dom.Trade, error) {
	if bar.LimitStatus == dom.LimitStatusSuspended || !bar.Tradable {
		return nil, domainErr.ErrTradeSuspended
	}
	price := bar.StagePrice(session.CurrentStage)
	if isConditionalSellOrder(order.OrderType) {
		return s.freezeOrder(session, position, order, price)
	}
	if order.OrderType == dom.OrderTypeLimit {
		if order.Side == dom.SideBuy && order.Price < price {
			return s.freezeOrder(session, position, order, price)
		}
		if order.Side == dom.SideSell && order.Price > price {
			return s.freezeOrder(session, position, order, price)
		}
	}
	return s.fillOrder(session, position, bar, order, price, false)
}

func (s *service) freezeOrder(session *dom.Session, position *dom.Position, order *dom.Order, stagePrice float64) (*dom.Trade, error) {
	amountPrice := order.Price
	if amountPrice <= 0 {
		amountPrice = stagePrice
	}
	amount := amountPrice * float64(order.Quantity)
	_, _, _, fee := dom.CalculateFees(order.Side, amount, session.FeeConfig)
	if order.Side == dom.SideBuy {
		required := amount + fee
		if session.CurrentCash < required {
			return nil, domainErr.ErrInsufficientCash
		}
		session.CurrentCash -= required
		session.FrozenCash += required
		order.FrozenCash = required
	} else {
		if position.AvailableQty < order.Quantity {
			return nil, domainErr.ErrInsufficientPosition
		}
		position.AvailableQty -= order.Quantity
		position.FrozenQty += order.Quantity
		order.FrozenQuantity = order.Quantity
	}
	order.Status = dom.OrderPending
	return nil, nil
}

func (s *service) fillOrder(session *dom.Session, position *dom.Position, bar *dom.Bar, order *dom.Order, price float64, fromFrozen bool) (*dom.Trade, error) {
	if order.Side == dom.SideBuy && isLimitUpPrice(bar, price) {
		return nil, domainErr.ErrLimitUpCannotBuy
	}
	if order.Side == dom.SideSell && isLimitDownPrice(bar, price) {
		return nil, domainErr.ErrLimitDownCannotSell
	}
	return s.applyFill(session, position, bar, order, price, fromFrozen)
}

func (s *service) applyFill(session *dom.Session, position *dom.Position, bar *dom.Bar, order *dom.Order, price float64, fromFrozen bool) (*dom.Trade, error) {
	amount := price * float64(order.Quantity)
	commission, stampTax, transferFee, fee := dom.CalculateFees(order.Side, amount, session.FeeConfig)
	if order.Side == dom.SideBuy {
		required := amount + fee
		if !fromFrozen && session.CurrentCash < required {
			return nil, domainErr.ErrInsufficientCash
		}
		if fromFrozen {
			session.FrozenCash -= order.FrozenCash
			order.FrozenCash = 0
		} else {
			session.CurrentCash -= required
		}
		position.TotalQuantity += order.Quantity
		position.TodayBuyQty += order.Quantity
		position.CostAmount += required
		position.AvgCostPrice = safeDiv(position.CostAmount, float64(position.TotalQuantity))
	} else {
		if !fromFrozen && position.AvailableQty < order.Quantity {
			return nil, domainErr.ErrInsufficientPosition
		}
		if fromFrozen {
			position.FrozenQty -= order.FrozenQuantity
			order.FrozenQuantity = 0
		} else {
			position.AvailableQty -= order.Quantity
		}
		position.TotalQuantity -= order.Quantity
		session.CurrentCash += amount - fee
		position.RealizedPnL += amount - fee - position.AvgCostPrice*float64(order.Quantity)
		position.CostAmount = position.AvgCostPrice * float64(position.TotalQuantity)
		if position.TotalQuantity == 0 {
			position.CostAmount = 0
			position.AvgCostPrice = 0
		}
	}
	position.MarketValue = price * float64(position.TotalQuantity)
	position.UnrealizedPnL = position.MarketValue - position.CostAmount
	position.LastTradeDate = bar.TradeDate
	position.LastPositionDate = bar.TradeDate
	session.CurrentAsset = session.CurrentCash + session.FrozenCash + position.MarketValue
	order.Status = dom.OrderFilled
	now := s.now()
	order.FilledAt = &now
	return &dom.Trade{
		TradeID:     newID("tt"),
		OrderID:     order.OrderID,
		SessionID:   session.SessionID,
		UserID:      session.UserID,
		Symbol:      session.Symbol,
		Side:        order.Side,
		Price:       price,
		Quantity:    order.Quantity,
		Amount:      amount,
		Commission:  commission,
		StampTax:    stampTax,
		TransferFee: transferFee,
		TotalFee:    fee,
		Stage:       session.CurrentStage,
		BarIndex:    session.CurrentBarIndex,
		TradeDate:   bar.TradeDate,
		CreatedAt:   now,
	}, nil
}

func (s *service) matchPendingOrders(ctx context.Context, session *dom.Session, position *dom.Position, bar *dom.Bar) error {
	orders, err := s.deps.Sessions.ListOrders(ctx, session.SessionID, session.UserID)
	if err != nil {
		return err
	}
	price := bar.StagePrice(session.CurrentStage)
	for _, order := range orders {
		if order.Status != dom.OrderPending {
			continue
		}
		if shouldExpire(order, session, bar) {
			s.releaseFrozen(session, position, order)
			order.Status = dom.OrderExpired
			if err := s.deps.Sessions.UpdateOrder(ctx, order); err != nil {
				return err
			}
			continue
		}
		if !shouldTriggerOrder(order, price) {
			continue
		}
		trade, err := s.fillOrder(session, position, bar, order, price, true)
		if err != nil {
			s.releaseFrozen(session, position, order)
			order.Status = dom.OrderRejected
			order.RejectReason = err.Error()
			if updateErr := s.deps.Sessions.UpdateOrder(ctx, order); updateErr != nil {
				return updateErr
			}
			continue
		}
		if err := s.deps.Sessions.UpdateOrder(ctx, order); err != nil {
			return err
		}
		if trade != nil {
			if err := s.deps.Sessions.SaveTrade(ctx, trade); err != nil {
				return err
			}
		}
	}
	if err := s.deps.Sessions.SavePosition(ctx, position); err != nil {
		return err
	}
	return s.deps.Sessions.UpdateSession(ctx, session)
}

func shouldTriggerOrder(order *dom.Order, price float64) bool {
	switch order.OrderType {
	case dom.OrderTypeLimit:
		if order.Side == dom.SideBuy {
			return order.Price >= price
		}
		return order.Price <= price
	case dom.OrderTypeTakeProfit:
		return order.Side == dom.SideSell && price >= order.Price
	case dom.OrderTypeStopLoss:
		return order.Side == dom.SideSell && price <= order.Price
	default:
		return false
	}
}

func isLimitUpPrice(bar *dom.Bar, price float64) bool {
	if bar == nil {
		return false
	}
	if bar.LimitUp > 0 {
		return price >= bar.LimitUp
	}
	return bar.LimitStatus == dom.LimitStatusLimitUp
}

func isLimitDownPrice(bar *dom.Bar, price float64) bool {
	if bar == nil {
		return false
	}
	if bar.LimitDown > 0 {
		return price <= bar.LimitDown
	}
	return bar.LimitStatus == dom.LimitStatusLimitDown
}

func (s *service) releaseFrozen(session *dom.Session, position *dom.Position, order *dom.Order) {
	if order.FrozenCash > 0 {
		session.FrozenCash -= order.FrozenCash
		session.CurrentCash += order.FrozenCash
		order.FrozenCash = 0
	}
	if order.FrozenQuantity > 0 {
		position.FrozenQty -= order.FrozenQuantity
		position.AvailableQty += order.FrozenQuantity
		order.FrozenQuantity = 0
	}
}

func (s *service) expirePendingOrders(ctx context.Context, session *dom.Session, position *dom.Position) error {
	orders, err := s.deps.Sessions.ListOrders(ctx, session.SessionID, session.UserID)
	if err != nil {
		return err
	}
	for _, order := range orders {
		if order.Status != dom.OrderPending {
			continue
		}
		s.releaseFrozen(session, position, order)
		order.Status = dom.OrderExpired
		if err := s.deps.Sessions.UpdateOrder(ctx, order); err != nil {
			return err
		}
	}
	if err := s.deps.Sessions.SavePosition(ctx, position); err != nil {
		return err
	}
	return s.deps.Sessions.UpdateSession(ctx, session)
}

func (s *service) completeSession(ctx context.Context, session *dom.Session, position *dom.Position, natural bool) (*dom.Result, error) {
	if session.Status == dom.SessionCompleted || session.Status == dom.SessionBankruptSettled {
		return s.deps.Sessions.GetResult(ctx, session.SessionID, session.UserID)
	}
	bars, err := s.deps.Sessions.ListBars(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	if len(bars) == 0 {
		return nil, domainErr.ErrNoAvailableTrainingSample
	}
	lastIndex := trainingEndIndex(session, bars)
	if lastIndex >= len(bars) {
		lastIndex = len(bars) - 1
	}
	last := bars[lastIndex]
	forced := false
	if err := s.expirePendingOrders(ctx, session, position); err != nil {
		return nil, err
	}
	if position.TotalQuantity > 0 {
		forced = true
		session.CurrentBarIndex = last.BarIndex
		session.CurrentStage = dom.StageClose
		order := &dom.Order{
			OrderID: newID("to"), SessionID: session.SessionID, UserID: session.UserID, Symbol: session.Symbol,
			Side: dom.SideSell, OrderType: dom.OrderTypeMarket, Quantity: position.TotalQuantity, HandCount: position.TotalQuantity / dom.SharesPerHand,
			Stage: dom.StageClose, BarIndex: last.BarIndex, TradeDate: last.TradeDate, TimeInForce: dom.TimeInForceStage, Status: dom.OrderPending, CreatedAt: s.now(),
		}
		// End-of-training settlement values the entire position at the final close.
		position.AvailableQty = position.TotalQuantity
		position.TodayBuyQty = 0
		trade, err := s.applyFill(session, position, &last, order, last.Close, false)
		if err != nil {
			return nil, err
		}
		if err := s.deps.Sessions.SaveOrder(ctx, order); err != nil {
			return nil, err
		}
		if trade != nil {
			if err := s.deps.Sessions.SaveTrade(ctx, trade); err != nil {
				return nil, err
			}
		}
	}
	session.CurrentBarIndex = last.BarIndex
	session.CurrentStage = dom.StageClose
	if _, err := s.createSnapshot(ctx, session, position, &last); err != nil {
		return nil, err
	}
	trades, err := s.deps.Sessions.ListTrades(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	snaps, err := s.deps.Sessions.ListSnapshots(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	maxDrawdown := 0.0
	for _, snap := range snaps {
		if snap.Drawdown > maxDrawdown {
			maxDrawdown = snap.Drawdown
		}
	}
	totalFee := 0.0
	for _, trade := range trades {
		totalFee += trade.TotalFee
	}
	finalAsset := session.CurrentCash + session.FrozenCash + position.MarketValue
	now := s.now()
	profit := finalAsset - session.InitialAsset
	result := &dom.Result{
		ResultID:          newID("tr"),
		SessionID:         session.SessionID,
		UserID:            session.UserID,
		Symbol:            session.Symbol,
		SecurityName:      session.SecurityName,
		Market:            session.Market,
		Exchange:          session.Exchange,
		StartTradeDate:    session.StartTradeDate,
		EndTradeDate:      last.TradeDate,
		InitialAsset:      session.InitialAsset,
		FinalAsset:        finalAsset,
		ProfitAmount:      profit,
		ReturnRate:        safeDiv(profit, session.InitialAsset),
		IsWin:             profit > 0,
		MaxDrawdown:       maxDrawdown,
		TradeCount:        int64(len(trades)),
		HoldingDays:       holdingDays(snaps),
		TotalFee:          totalFee,
		ForcedLiquidation: forced,
		SourceStrategyID:  session.SourceStrategyID,
		SourceVersionID:   session.SourceVersionID,
		CompletedAt:       now,
	}
	result.BankruptAfterCompletion = finalAsset < dom.BankruptThreshold
	if err := s.deps.Sessions.SaveResult(ctx, result); err != nil {
		return nil, err
	}
	acct, err := s.ensureAccount(ctx, session.UserID)
	if err != nil {
		return nil, err
	}
	acct.Cash = finalAsset
	acct.FrozenCash = 0
	acct.TotalAsset = finalAsset
	acct.CumulativeProfit += profit
	acct.CumulativeReturn = safeDiv(acct.TotalAsset-dom.DefaultInitialAsset, dom.DefaultInitialAsset)
	acct.TrainingCount++
	if result.IsWin {
		acct.WinCount++
	} else {
		acct.LossCount++
	}
	if result.MaxDrawdown > acct.MaxDrawdown {
		acct.MaxDrawdown = result.MaxDrawdown
	}
	acct.TotalTradeCount += result.TradeCount
	acct.UpdatedAt = now
	if result.BankruptAfterCompletion {
		acct.Status = dom.AccountBankrupt
		session.Status = dom.SessionBankruptSettled
		_ = s.deps.Events.PublishAccountBankrupt(ctx, acct)
	} else {
		session.Status = dom.SessionCompleted
	}
	if err := s.deps.Accounts.Save(ctx, acct); err != nil {
		return nil, err
	}
	session.CurrentCash = finalAsset
	session.FrozenCash = 0
	session.CurrentAsset = finalAsset
	session.CompletedAt = &now
	session.UpdatedAt = now
	if natural {
		session.EndTradeDate = last.TradeDate
	}
	if err := s.deps.Sessions.UpdateSession(ctx, session); err != nil {
		return nil, err
	}
	opportunity, err := s.deps.Batches.GetOpportunity(ctx, session.OpportunityID, session.UserID)
	if err == nil && opportunity != nil {
		opportunity.Status = dom.OpportunityCompleted
		opportunity.UpdatedAt = now
		_ = s.deps.Batches.UpdateOpportunity(ctx, opportunity)
		_ = s.deps.Batches.UnlockNext(ctx, opportunity.BatchID, opportunity.SequenceNo, session.UserID)
	}
	_ = s.deps.Events.PublishSessionCompleted(ctx, result)
	return result, nil
}

func (s *service) createSnapshot(ctx context.Context, session *dom.Session, position *dom.Position, bar *dom.Bar) (*dom.Snapshot, error) {
	price := bar.StagePrice(session.CurrentStage)
	position.MarketValue = price * float64(position.TotalQuantity)
	position.UnrealizedPnL = position.MarketValue - position.CostAmount
	total := session.CurrentCash + session.FrozenCash + position.MarketValue
	session.CurrentAsset = total
	peak := math.Max(session.InitialAsset, total)
	snaps, _ := s.deps.Sessions.ListSnapshots(ctx, session.SessionID, session.UserID)
	for _, snap := range snaps {
		if snap.TotalAsset > peak {
			peak = snap.TotalAsset
		}
	}
	drawdown := safeDiv(peak-total, peak)
	snap := &dom.Snapshot{
		SnapshotID:       newID("ss"),
		SessionID:        session.SessionID,
		UserID:           session.UserID,
		BarIndex:         session.CurrentBarIndex,
		Stage:            session.CurrentStage,
		TradeDate:        bar.TradeDate,
		Cash:             session.CurrentCash,
		FrozenCash:       session.FrozenCash,
		PositionQuantity: position.TotalQuantity,
		AvailableQty:     position.AvailableQty,
		FrozenQty:        position.FrozenQty,
		MarketValue:      position.MarketValue,
		TotalAsset:       total,
		Drawdown:         drawdown,
		CreatedAt:        s.now(),
	}
	if err := s.deps.Sessions.SavePosition(ctx, position); err != nil {
		return nil, err
	}
	if err := s.deps.Sessions.SaveSnapshot(ctx, snap); err != nil {
		return nil, err
	}
	_ = s.deps.Sessions.UpdateSession(ctx, session)
	return snap, nil
}

func (s *service) view(ctx context.Context, session *dom.Session, snapshot *dom.Snapshot) (*SessionView, error) {
	bars, err := s.deps.Sessions.ListBars(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	position, err := s.deps.Sessions.GetPosition(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	orders, err := s.deps.Sessions.ListOrders(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	trades, err := s.deps.Sessions.ListTrades(ctx, session.SessionID, session.UserID)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		snaps, _ := s.deps.Sessions.ListSnapshots(ctx, session.SessionID, session.UserID)
		if len(snaps) > 0 {
			snapshot = snaps[len(snaps)-1]
		}
	}
	var result *dom.Result
	if session.Status == dom.SessionCompleted || session.Status == dom.SessionBankruptSettled {
		result, _ = s.deps.Sessions.GetResult(ctx, session.SessionID, session.UserID)
	}
	return &SessionView{Session: session, Bars: revealedBars(session, bars), TrainingStartBarIndex: countPreloadBars(bars, session.StartTradeDate), Position: position, Orders: orders, Trades: trades, Snapshot: snapshot, Result: result}, nil
}

func revealedBars(session *dom.Session, bars []dom.Bar) []dom.Bar {
	limit := session.CurrentBarIndex + 1
	if limit > len(bars) {
		limit = len(bars)
	}
	start := limit - defaultSessionBarWindow
	if start < 0 {
		start = 0
	}
	out := make([]dom.Bar, limit-start)
	copy(out, bars[start:limit])
	return out
}

func countPreloadBars(bars []dom.Bar, startTradeDate string) int {
	count := 0
	for _, bar := range bars {
		if bar.TradeDate >= startTradeDate {
			break
		}
		count++
	}
	return count
}

func trainingEndIndex(session *dom.Session, bars []dom.Bar) int {
	startIndex := 0
	for i, bar := range bars {
		if bar.TradeDate >= session.StartTradeDate {
			startIndex = i
			break
		}
	}
	return startIndex + session.BarCount - 1
}

func shouldExpire(order *dom.Order, session *dom.Session, bar *dom.Bar) bool {
	if order.TimeInForce == dom.TimeInForceGTC {
		return false
	}
	if order.TimeInForce == dom.TimeInForceStage {
		return order.BarIndex != session.CurrentBarIndex || order.Stage != session.CurrentStage
	}
	return order.TimeInForce == dom.TimeInForceDay && order.TradeDate != bar.TradeDate
}

func modeFromBlind(blind bool) dom.Mode {
	if blind {
		return dom.ModeBlindRandom
	}
	return dom.ModeSpecifiedDate
}

func normalizeTimeInForce(v dom.TimeInForce) dom.TimeInForce {
	if v == "" {
		return dom.TimeInForceDay
	}
	return v
}

func holdingDays(snaps []*dom.Snapshot) int64 {
	seen := map[string]struct{}{}
	for _, snap := range snaps {
		if snap.PositionQuantity > 0 {
			seen[snap.TradeDate] = struct{}{}
		}
	}
	return int64(len(seen))
}

func safeDiv(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}

func newID(prefix string) string { return fmt.Sprintf("%s_%s", prefix, uuid.NewString()) }
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

type noopPublisher struct{}

func (noopPublisher) PublishSessionCompleted(context.Context, *dom.Result) error { return nil }
func (noopPublisher) PublishAccountBankrupt(context.Context, *dom.Account) error { return nil }
