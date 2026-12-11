// Package memory provides in-memory repositories for local development and tests.
package memory

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

type Store struct {
	mu sync.RWMutex

	accounts      map[int64]*dom.Account
	batches       map[string]*dom.OpportunityBatch
	opportunities map[string]*dom.Opportunity
	sessions      map[string]*dom.Session
	bars          map[string][]dom.Bar
	positions     map[string]*dom.Position
	orders        map[string]*dom.Order
	trades        map[string][]*dom.Trade
	snapshots     map[string][]*dom.Snapshot
	results       map[string]*dom.Result
}

func NewStore() *Store {
	return &Store{
		accounts:      map[int64]*dom.Account{},
		batches:       map[string]*dom.OpportunityBatch{},
		opportunities: map[string]*dom.Opportunity{},
		sessions:      map[string]*dom.Session{},
		bars:          map[string][]dom.Bar{},
		positions:     map[string]*dom.Position{},
		orders:        map[string]*dom.Order{},
		trades:        map[string][]*dom.Trade{},
		snapshots:     map[string][]*dom.Snapshot{},
		results:       map[string]*dom.Result{},
	}
}

type AccountRepository struct{ store *Store }
type BatchRepository struct{ store *Store }
type SessionRepository struct{ store *Store }

func NewAccountRepository(store *Store) *AccountRepository { return &AccountRepository{store: store} }
func NewBatchRepository(store *Store) *BatchRepository     { return &BatchRepository{store: store} }
func NewSessionRepository(store *Store) *SessionRepository { return &SessionRepository{store: store} }

func (r *AccountRepository) Get(ctx context.Context, userID int64) (*dom.Account, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	acct := r.store.accounts[userID]
	if acct == nil {
		return nil, domainErr.ErrInvalidUserID
	}
	cp := *acct
	return &cp, nil
}

func (r *AccountRepository) Save(ctx context.Context, account *dom.Account) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *account
	r.store.accounts[account.UserID] = &cp
	return nil
}

func (r *BatchRepository) Save(ctx context.Context, batch *dom.OpportunityBatch, opportunities []*dom.Opportunity) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	batchCopy := *batch
	r.store.batches[batch.BatchID] = &batchCopy
	for _, opportunity := range opportunities {
		cp := *opportunity
		r.store.opportunities[opportunity.OpportunityID] = &cp
	}
	return nil
}

func (r *BatchRepository) Get(ctx context.Context, batchID string, userID int64) (*dom.OpportunityBatch, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	batch := r.store.batches[batchID]
	if batch == nil || batch.UserID != userID {
		return nil, domainErr.ErrOpportunityNotFound
	}
	cp := *batch
	return &cp, nil
}

func (r *BatchRepository) ListOpportunities(ctx context.Context, batchID string, userID int64) ([]*dom.Opportunity, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	out := make([]*dom.Opportunity, 0)
	for _, opportunity := range r.store.opportunities {
		if opportunity.BatchID == batchID && opportunity.UserID == userID {
			cp := *opportunity
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SequenceNo < out[j].SequenceNo })
	return out, nil
}

func (r *BatchRepository) GetOpportunity(ctx context.Context, opportunityID string, userID int64) (*dom.Opportunity, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	opportunity := r.store.opportunities[opportunityID]
	if opportunity == nil || opportunity.UserID != userID {
		return nil, domainErr.ErrOpportunityNotFound
	}
	cp := *opportunity
	return &cp, nil
}

func (r *BatchRepository) UpdateOpportunity(ctx context.Context, opportunity *dom.Opportunity) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *opportunity
	r.store.opportunities[opportunity.OpportunityID] = &cp
	return nil
}

func (r *BatchRepository) UnlockNext(ctx context.Context, batchID string, completedSequence int, userID int64) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, opportunity := range r.store.opportunities {
		if opportunity.BatchID == batchID && opportunity.UserID == userID && opportunity.SequenceNo == completedSequence+1 && opportunity.Status == dom.OpportunityLocked {
			opportunity.Status = dom.OpportunityUnlocked
			return nil
		}
	}
	return nil
}

func (r *SessionRepository) SaveSession(ctx context.Context, session *dom.Session) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *session
	r.store.sessions[session.SessionID] = &cp
	return nil
}

func (r *SessionRepository) GetSession(ctx context.Context, sessionID string, userID int64) (*dom.Session, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	session := r.store.sessions[sessionID]
	if session == nil || session.UserID != userID {
		return nil, domainErr.ErrSessionNotFound
	}
	cp := *session
	return &cp, nil
}

func (r *SessionRepository) FindActiveSession(_ context.Context, userID int64) (*dom.Session, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	var latest *dom.Session
	for _, session := range r.store.sessions {
		if session.UserID != userID || session.Status != dom.SessionRunning {
			continue
		}
		if latest == nil || session.UpdatedAt.After(latest.UpdatedAt) ||
			(session.UpdatedAt.Equal(latest.UpdatedAt) && session.SessionID > latest.SessionID) {
			latest = session
		}
	}
	if latest == nil {
		return nil, nil
	}
	result := *latest
	return &result, nil
}

func (r *SessionRepository) UpdateSession(ctx context.Context, session *dom.Session) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *session
	r.store.sessions[session.SessionID] = &cp
	return nil
}

func (r *SessionRepository) SaveBars(ctx context.Context, bars []dom.Bar) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if len(bars) == 0 {
		return nil
	}
	cp := make([]dom.Bar, len(bars))
	copy(cp, bars)
	r.store.bars[bars[0].SessionID] = cp
	return nil
}

func (r *SessionRepository) ListBars(ctx context.Context, sessionID string, userID int64) ([]dom.Bar, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	bars := r.store.bars[sessionID]
	out := make([]dom.Bar, 0, len(bars))
	for _, bar := range bars {
		if bar.UserID == userID {
			out = append(out, bar)
		}
	}
	return out, nil
}

func (r *SessionRepository) GetBar(ctx context.Context, sessionID string, userID int64, barIndex int) (*dom.Bar, error) {
	bars, err := r.ListBars(ctx, sessionID, userID)
	if err != nil {
		return nil, err
	}
	if barIndex < 0 || barIndex >= len(bars) {
		return nil, domainErr.ErrNoAvailableTrainingSample
	}
	bar := bars[barIndex]
	return &bar, nil
}

func (r *SessionRepository) SavePosition(ctx context.Context, position *dom.Position) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *position
	r.store.positions[position.SessionID] = &cp
	return nil
}

func (r *SessionRepository) GetPosition(ctx context.Context, sessionID string, userID int64) (*dom.Position, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	position := r.store.positions[sessionID]
	if position == nil || position.UserID != userID {
		return nil, domainErr.ErrSessionNotFound
	}
	cp := *position
	return &cp, nil
}

func (r *SessionRepository) SaveOrder(ctx context.Context, order *dom.Order) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *order
	r.store.orders[order.OrderID] = &cp
	return nil
}

func (r *SessionRepository) GetOrder(ctx context.Context, orderID string, userID int64) (*dom.Order, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	order := r.store.orders[orderID]
	if order == nil || order.UserID != userID {
		return nil, domainErr.ErrOrderNotFound
	}
	cp := *order
	return &cp, nil
}

func (r *SessionRepository) ListOrders(ctx context.Context, sessionID string, userID int64) ([]*dom.Order, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	out := make([]*dom.Order, 0)
	for _, order := range r.store.orders {
		if order.SessionID == sessionID && order.UserID == userID {
			cp := *order
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (r *SessionRepository) UpdateOrder(ctx context.Context, order *dom.Order) error {
	return r.SaveOrder(ctx, order)
}

func (r *SessionRepository) SaveTrade(ctx context.Context, trade *dom.Trade) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *trade
	r.store.trades[trade.SessionID] = append(r.store.trades[trade.SessionID], &cp)
	return nil
}

func (r *SessionRepository) ListTrades(ctx context.Context, sessionID string, userID int64) ([]*dom.Trade, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	trades := r.store.trades[sessionID]
	out := make([]*dom.Trade, 0, len(trades))
	for _, trade := range trades {
		if trade.UserID == userID {
			cp := *trade
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r *SessionRepository) SaveSnapshot(ctx context.Context, snapshot *dom.Snapshot) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *snapshot
	r.store.snapshots[snapshot.SessionID] = append(r.store.snapshots[snapshot.SessionID], &cp)
	return nil
}

func (r *SessionRepository) ListSnapshots(ctx context.Context, sessionID string, userID int64) ([]*dom.Snapshot, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	snapshots := r.store.snapshots[sessionID]
	out := make([]*dom.Snapshot, 0, len(snapshots))
	for _, snapshot := range snapshots {
		if snapshot.UserID == userID {
			cp := *snapshot
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r *SessionRepository) SaveResult(ctx context.Context, result *dom.Result) error {
	_ = ctx
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	cp := *result
	r.store.results[result.SessionID] = &cp
	return nil
}

func (r *SessionRepository) GetResult(ctx context.Context, sessionID string, userID int64) (*dom.Result, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	result := r.store.results[sessionID]
	if result == nil || result.UserID != userID {
		return nil, domainErr.ErrSessionNotFound
	}
	cp := *result
	return &cp, nil
}

func (r *SessionRepository) ListResults(ctx context.Context, userID int64, filter dom.ResultFilter) ([]*dom.Result, int, error) {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	out := make([]*dom.Result, 0)
	for _, result := range r.store.results {
		if result.UserID != userID {
			continue
		}
		if filter.Symbol != "" && strings.ToUpper(result.Symbol) != strings.ToUpper(filter.Symbol) {
			continue
		}
		if filter.StartDate != "" && result.StartTradeDate < filter.StartDate {
			continue
		}
		if filter.EndDate != "" && result.StartTradeDate > filter.EndDate {
			continue
		}
		if filter.OnlyWin && !result.IsWin {
			continue
		}
		if filter.SourceStrategyID > 0 && result.SourceStrategyID != filter.SourceStrategyID {
			continue
		}
		if filter.SourceVersionID > 0 && result.SourceVersionID != filter.SourceVersionID {
			continue
		}
		cp := *result
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CompletedAt.After(out[j].CompletedAt) })
	total := len(out)
	limit := filter.PageSize
	if filter.Limit > 0 {
		limit = filter.Limit
	}
	if limit <= 0 {
		limit = 20
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	start := (page - 1) * limit
	if start >= len(out) {
		return []*dom.Result{}, total, nil
	}
	end := start + limit
	if end > len(out) {
		end = len(out)
	}
	return out[start:end], total, nil
}

func (r *SessionRepository) AlreadyTrained(ctx context.Context, userID int64, symbol string, startDate time.Time) bool {
	_ = ctx
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	date := startDate.UTC().Format("2006-01-02")
	code := strings.ToUpper(strings.TrimSpace(symbol))
	for _, result := range r.store.results {
		if result.UserID == userID && strings.ToUpper(result.Symbol) == code && result.StartTradeDate == date {
			return true
		}
	}
	return false
}
