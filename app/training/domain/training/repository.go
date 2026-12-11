package training

import (
	"context"
	"time"
)

type AccountRepository interface {
	Get(ctx context.Context, userID int64) (*Account, error)
	Save(ctx context.Context, account *Account) error
}

type BatchRepository interface {
	Save(ctx context.Context, batch *OpportunityBatch, opportunities []*Opportunity) error
	Get(ctx context.Context, batchID string, userID int64) (*OpportunityBatch, error)
	ListOpportunities(ctx context.Context, batchID string, userID int64) ([]*Opportunity, error)
	GetOpportunity(ctx context.Context, opportunityID string, userID int64) (*Opportunity, error)
	UpdateOpportunity(ctx context.Context, opportunity *Opportunity) error
	UnlockNext(ctx context.Context, batchID string, completedSequence int, userID int64) error
}

type SessionRepository interface {
	SaveSession(ctx context.Context, session *Session) error
	GetSession(ctx context.Context, sessionID string, userID int64) (*Session, error)
	FindActiveSession(ctx context.Context, userID int64) (*Session, error)
	UpdateSession(ctx context.Context, session *Session) error
	SaveBars(ctx context.Context, bars []Bar) error
	ListBars(ctx context.Context, sessionID string, userID int64) ([]Bar, error)
	GetBar(ctx context.Context, sessionID string, userID int64, barIndex int) (*Bar, error)
	SavePosition(ctx context.Context, position *Position) error
	GetPosition(ctx context.Context, sessionID string, userID int64) (*Position, error)
	SaveOrder(ctx context.Context, order *Order) error
	GetOrder(ctx context.Context, orderID string, userID int64) (*Order, error)
	ListOrders(ctx context.Context, sessionID string, userID int64) ([]*Order, error)
	UpdateOrder(ctx context.Context, order *Order) error
	SaveTrade(ctx context.Context, trade *Trade) error
	ListTrades(ctx context.Context, sessionID string, userID int64) ([]*Trade, error)
	SaveSnapshot(ctx context.Context, snapshot *Snapshot) error
	ListSnapshots(ctx context.Context, sessionID string, userID int64) ([]*Snapshot, error)
	SaveResult(ctx context.Context, result *Result) error
	GetResult(ctx context.Context, sessionID string, userID int64) (*Result, error)
	ListResults(ctx context.Context, userID int64, filter ResultFilter) ([]*Result, int, error)
	AlreadyTrained(ctx context.Context, userID int64, symbol string, startDate time.Time) bool
}

type ResultFilter struct {
	Page             int
	PageSize         int
	Symbol           string
	StartDate        string
	EndDate          string
	OnlyWin          bool
	SourceStrategyID int64
	SourceVersionID  int64
	Limit            int
}
