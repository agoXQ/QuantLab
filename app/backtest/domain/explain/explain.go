package explain

import (
	"context"
	"time"
)

type Signal struct {
	Context      map[string]float64 `json:"context,omitempty"`
	ContextUnits map[string]string  `json:"context_units,omitempty"`
	StockCode    string             `json:"stock_code"`
	Action       string             `json:"action"`
	Score        float64            `json:"score"`
	Reason       string             `json:"reason,omitempty"`
}

type OrderEvent struct {
	OrderID   int64   `json:"order_id,omitempty"`
	FilledQty int64   `json:"filled_qty,omitempty"`
	StockCode string  `json:"stock_code"`
	Side      string  `json:"side"`
	Quantity  int64   `json:"quantity"`
	Price     float64 `json:"price,omitempty"`
	Status    string  `json:"status"`
	Reason    string  `json:"reason,omitempty"`
}

type TradeEvent struct {
	StockCode  string  `json:"stock_code"`
	Side       string  `json:"side"`
	Quantity   int64   `json:"quantity"`
	Price      float64 `json:"price"`
	Commission float64 `json:"commission,omitempty"`
}

type PortfolioState struct {
	Cash          float64 `json:"cash"`
	MarketValue   float64 `json:"market_value"`
	TotalAsset    float64 `json:"total_asset"`
	PositionCount int     `json:"position_count"`
}

type DailyLog struct {
	JobID             int64          `json:"job_id"`
	TradeDate         time.Time      `json:"trade_date"`
	UniverseSize      int            `json:"universe_size"`
	Evaluated         bool           `json:"evaluated"`
	ExecutionMode     string         `json:"execution_mode"`
	RebalanceReason   string         `json:"rebalance_reason,omitempty"`
	BuySignals        []Signal       `json:"buy_signals,omitempty"`
	SellSignals       []Signal       `json:"sell_signals,omitempty"`
	RankingSignals    []Signal       `json:"ranking_signals,omitempty"`
	SubmittedOrders   []OrderEvent   `json:"submitted_orders,omitempty"`
	MatchedOrders     []OrderEvent   `json:"matched_orders,omitempty"`
	Trades            []TradeEvent   `json:"trades,omitempty"`
	PortfolioSnapshot PortfolioState `json:"portfolio_snapshot"`
}

type Repository interface {
	BulkInsert(ctx context.Context, logs []DailyLog) error
	ListByJob(ctx context.Context, jobID int64, limit int) ([]DailyLog, error)
}
