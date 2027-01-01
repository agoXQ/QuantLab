// Package training contains the core domain model for K-line training.
package training

import "time"

const (
	DefaultInitialAsset = 100000.0
	BankruptThreshold   = 1000.0
	PreloadBarCount     = 120
	SharesPerHand       = int64(100)
)

type Mode string

const (
	ModeBlindRandom   Mode = "BLIND_RANDOM"
	ModeSpecifiedDate Mode = "SPECIFIED_DATE"
)

type OpportunityStatus string

const (
	OpportunityLocked     OpportunityStatus = "LOCKED"
	OpportunityUnlocked   OpportunityStatus = "UNLOCKED"
	OpportunityInProgress OpportunityStatus = "IN_PROGRESS"
	OpportunityCompleted  OpportunityStatus = "COMPLETED"
)

type SessionStatus string

const (
	SessionCreated         SessionStatus = "CREATED"
	SessionRunning         SessionStatus = "RUNNING"
	SessionCompleting      SessionStatus = "COMPLETING"
	SessionCompleted       SessionStatus = "COMPLETED"
	SessionCancelled       SessionStatus = "CANCELLED"
	SessionFailed          SessionStatus = "FAILED"
	SessionBankruptSettled SessionStatus = "BANKRUPT_SETTLED"
)

type Stage string

const (
	StageOpen  Stage = "OPEN_STAGE"
	StageClose Stage = "CLOSE_STAGE"
)

type OrderSide string

const (
	SideBuy  OrderSide = "BUY"
	SideSell OrderSide = "SELL"
)

type OrderType string

const (
	OrderTypeMarket     OrderType = "MARKET"
	OrderTypeLimit      OrderType = "LIMIT"
	OrderTypeTakeProfit OrderType = "TAKE_PROFIT"
	OrderTypeStopLoss   OrderType = "STOP_LOSS"
	OrderTypeMarginBuy  OrderType = "MARGIN_BUY"
	OrderTypeShortSell  OrderType = "SHORT_SELL"
)

type TimeInForce string

const (
	TimeInForceStage TimeInForce = "STAGE"
	TimeInForceDay   TimeInForce = "DAY"
	TimeInForceGTC   TimeInForce = "GTC"
)

type OrderStatus string

const (
	OrderPending   OrderStatus = "PENDING"
	OrderFilled    OrderStatus = "FILLED"
	OrderCancelled OrderStatus = "CANCELLED"
	OrderExpired   OrderStatus = "EXPIRED"
	OrderRejected  OrderStatus = "REJECTED"
)

type AccountStatus string

const (
	AccountActive   AccountStatus = "ACTIVE"
	AccountBankrupt AccountStatus = "BANKRUPT"
)

type LimitStatus string

const (
	LimitStatusNone      LimitStatus = "NONE"
	LimitStatusLimitUp   LimitStatus = "LIMIT_UP"
	LimitStatusLimitDown LimitStatus = "LIMIT_DOWN"
	LimitStatusSuspended LimitStatus = "SUSPENDED"
)

type FeeConfig struct {
	BuyCommissionRate  float64
	SellCommissionRate float64
	StampTaxRate       float64
	TransferFeeRate    float64
	MinCommission      float64
}

type FilterConfig struct {
	ExcludeSuspended       bool
	ExcludeST              bool
	ExcludeDelisted        bool
	MinListingDays         int
	ExcludeIlliquid        bool
	ExcludeLimitUntradable bool
}

type OrderConfig struct {
	EnableLimitOrder         bool
	DefaultTimeInForce       TimeInForce
	EnableTakeProfitStopLoss bool
}

type MarginConfig struct {
	MarginEnabled          bool
	ShortEnabled           bool
	MaxLeverage            float64
	MarginInterestRate     float64
	ShortFeeRate           float64
	MaintenanceMarginRatio float64
	WarningMarginRatio     float64
}

type CreateTrainingInput struct {
	UserID           int64
	Mode             Mode
	FormulaID        string
	FormulaText      string
	FormulaProfile   string
	Market           string
	Exchange         string
	SelectedDate     string
	AdjustmentType   string
	BarCount         int
	FilterConfig     FilterConfig
	FeeConfig        FeeConfig
	OrderConfig      OrderConfig
	MarginConfig     MarginConfig
	ClientRequestID  string
	SourceStrategyID int64
	SourceVersionID  int64
}

type Account struct {
	UserID           int64
	Cash             float64
	FrozenCash       float64
	TotalAsset       float64
	CumulativeProfit float64
	CumulativeReturn float64
	TrainingCount    int64
	WinCount         int64
	LossCount        int64
	BankruptCount    int64
	MaxDrawdown      float64
	TotalTradeCount  int64
	AvgHoldingDays   float64
	ProfitLossRatio  *float64
	Status           AccountStatus
	Version          int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func NewAccount(userID int64, now time.Time) *Account {
	return &Account{
		UserID:     userID,
		Cash:       DefaultInitialAsset,
		TotalAsset: DefaultInitialAsset,
		Status:     AccountActive,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

type OpportunityBatch struct {
	BatchID          string
	UserID           int64
	Mode             Mode
	FormulaID        string
	Market           string
	Exchange         string
	SelectedDate     string
	AdjustmentType   string
	BarCount         int
	FilterConfig     FilterConfig
	FeeConfig        FeeConfig
	OrderConfig      OrderConfig
	MarginConfig     MarginConfig
	Status           string
	SourceStrategyID int64
	SourceVersionID  int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type Opportunity struct {
	OpportunityID  string
	BatchID        string
	UserID         int64
	Symbol         string
	SecurityName   string
	Exchange       string
	Market         string
	StartTradeDate string
	EndTradeDate   string
	PreloadDate    string
	BarCount       int
	SequenceNo     int
	BlindMode      bool
	Status         OpportunityStatus
	SessionID      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Session struct {
	SessionID        string
	OpportunityID    string
	UserID           int64
	Symbol           string
	SecurityName     string
	Market           string
	Exchange         string
	Mode             Mode
	BlindMode        bool
	Status           SessionStatus
	StartTradeDate   string
	EndTradeDate     string
	PreloadDate      string
	BarCount         int
	CurrentBarIndex  int
	CurrentStage     Stage
	InitialAsset     float64
	InitialCash      float64
	CurrentCash      float64
	FrozenCash       float64
	CurrentAsset     float64
	FeeConfig        FeeConfig
	OrderConfig      OrderConfig
	MarginConfig     MarginConfig
	SourceStrategyID int64
	SourceVersionID  int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	CompletedAt      *time.Time
}

type Bar struct {
	SessionID   string
	UserID      int64
	Symbol      string
	BarIndex    int
	TradeDate   string
	Open        float64
	Close       float64
	High        float64
	Low         float64
	Volume      float64
	Amount      float64
	PctChange   float64
	LimitUp     float64
	LimitDown   float64
	LimitStatus LimitStatus
	Tradable    bool
}

func (b Bar) StagePrice(stage Stage) float64 {
	if stage == StageOpen {
		return b.Open
	}
	return b.Close
}

type Position struct {
	SessionID        string
	UserID           int64
	Symbol           string
	TotalQuantity    int64
	AvailableQty     int64
	FrozenQty        int64
	TodayBuyQty      int64
	CostAmount       float64
	AvgCostPrice     float64
	MarketValue      float64
	UnrealizedPnL    float64
	RealizedPnL      float64
	LastTradeDate    string
	LastPositionDate string
}

type Order struct {
	OrderID        string
	ClientOrderID  string
	SessionID      string
	UserID         int64
	Symbol         string
	Side           OrderSide
	OrderType      OrderType
	Price          float64
	Quantity       int64
	HandCount      int64
	Stage          Stage
	BarIndex       int
	TradeDate      string
	TimeInForce    TimeInForce
	Status         OrderStatus
	FrozenCash     float64
	FrozenQuantity int64
	RejectReason   string
	CreatedAt      time.Time
	CancelledAt    *time.Time
	FilledAt       *time.Time
}

type Trade struct {
	TradeID     string
	OrderID     string
	SessionID   string
	UserID      int64
	Symbol      string
	Side        OrderSide
	Price       float64
	Quantity    int64
	Amount      float64
	Commission  float64
	StampTax    float64
	TransferFee float64
	TotalFee    float64
	Stage       Stage
	BarIndex    int
	TradeDate   string
	CreatedAt   time.Time
}

type Snapshot struct {
	SnapshotID       string
	SessionID        string
	UserID           int64
	BarIndex         int
	Stage            Stage
	TradeDate        string
	Cash             float64
	FrozenCash       float64
	PositionQuantity int64
	AvailableQty     int64
	FrozenQty        int64
	MarketValue      float64
	TotalAsset       float64
	Drawdown         float64
	CreatedAt        time.Time
}

type Result struct {
	ResultID                string
	SessionID               string
	UserID                  int64
	Symbol                  string
	SecurityName            string
	Market                  string
	Exchange                string
	StartTradeDate          string
	EndTradeDate            string
	InitialAsset            float64
	FinalAsset              float64
	ProfitAmount            float64
	ReturnRate              float64
	IsWin                   bool
	MaxDrawdown             float64
	TradeCount              int64
	HoldingDays             int64
	ProfitLossRatio         *float64
	SuccessRate             *float64
	TotalFee                float64
	ForcedLiquidation       bool
	BankruptAfterCompletion bool
	SourceStrategyID        int64
	SourceVersionID         int64
	CompletedAt             time.Time
}
