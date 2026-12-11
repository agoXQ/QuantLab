// Package training implements the K-Line Training application use cases.
package training

import dom "github.com/agoXQ/QuantLab/app/training/domain/training"

type CreateTrainingRequest = dom.CreateTrainingInput

type CreateTrainingResult struct {
	Batch         *dom.OpportunityBatch
	Opportunities []*dom.Opportunity
}

type SessionView struct {
	TrainingStartBarIndex int
	Session               *dom.Session
	Bars                  []dom.Bar
	Position              *dom.Position
	Orders                []*dom.Order
	Trades                []*dom.Trade
	Snapshots             []*dom.Snapshot
	Snapshot              *dom.Snapshot
	Result                *dom.Result
}

type ActiveSession struct {
	View    *SessionView
	BatchID string
}

type SessionBarsResult struct {
	Session *dom.Session
	Bars    []dom.Bar
	HasMore bool
}

type PlaceOrderRequest struct {
	UserID        int64
	SessionID     string
	Side          dom.OrderSide
	OrderType     dom.OrderType
	Price         float64
	HandCount     int64
	TimeInForce   dom.TimeInForce
	ClientOrderID string
}

type RecordsRequest struct {
	UserID           int64
	Page             int
	PageSize         int
	Symbol           string
	StartDate        string
	EndDate          string
	OnlyWin          bool
	SourceStrategyID int64
	SourceVersionID  int64
}

type RecordsResult struct {
	Items []*dom.Result
	Total int
	Page  int
	Size  int
}
