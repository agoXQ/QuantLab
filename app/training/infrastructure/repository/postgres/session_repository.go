package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

type SessionRepository struct{ db *sql.DB }

func NewSessionRepository(db *sql.DB) *SessionRepository { return &SessionRepository{db: db} }

func (r *SessionRepository) SaveSession(ctx context.Context, session *dom.Session) error {
	const stmt = `
		INSERT INTO training_sessions (
			session_id, opportunity_id, user_id, symbol, security_name, market, exchange, mode, blind_mode, status,
			start_trade_date, end_trade_date, preload_start_date, bar_count, current_bar_index, current_stage,
			initial_asset, initial_cash, current_cash, frozen_cash, current_asset, fee_config, order_config, margin_config,
			source_strategy_id, source_version_id, created_at, updated_at, completed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29)`
	start, err := sqlDate(session.StartTradeDate)
	if err != nil {
		return err
	}
	end, err := sqlDate(session.EndTradeDate)
	if err != nil {
		return err
	}
	preload, err := sqlDate(session.PreloadDate)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, stmt,
		session.SessionID, session.OpportunityID, session.UserID, session.Symbol, session.SecurityName, session.Market, session.Exchange, string(session.Mode), session.BlindMode, string(session.Status),
		start, end, preload, session.BarCount, session.CurrentBarIndex, string(session.CurrentStage), session.InitialAsset, session.InitialCash, session.CurrentCash, session.FrozenCash, session.CurrentAsset,
		mustJSON(session.FeeConfig), mustJSON(session.OrderConfig), mustJSON(session.MarginConfig), session.SourceStrategyID, session.SourceVersionID, session.CreatedAt, session.UpdatedAt, nullableTime(session.CompletedAt),
	)
	if err != nil {
		return fmt.Errorf("save training session: %w", err)
	}
	return nil
}

func (r *SessionRepository) GetSession(ctx context.Context, sessionID string, userID int64) (*dom.Session, error) {
	session, err := scanSession(r.db.QueryRowContext(ctx, sessionSelectSQL+` WHERE session_id = $1 AND user_id = $2`, sessionID, userID))
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get training session: %w", err)
	}
	return session, nil
}

func (r *SessionRepository) FindActiveSession(ctx context.Context, userID int64) (*dom.Session, error) {
	session, err := scanSession(r.db.QueryRowContext(ctx, sessionSelectSQL+`
		WHERE user_id = $1 AND status = $2
		ORDER BY updated_at DESC, session_id DESC LIMIT 1`, userID, dom.SessionRunning))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find active training session: %w", err)
	}
	return session, nil
}

func (r *SessionRepository) UpdateSession(ctx context.Context, session *dom.Session) error {
	const stmt = `
		UPDATE training_sessions SET
			status=$1, current_bar_index=$2, current_stage=$3, current_cash=$4, frozen_cash=$5,
			current_asset=$6, updated_at=$7, completed_at=$8, end_trade_date=$9
		WHERE session_id=$10 AND user_id=$11`
	end, err := sqlDate(session.EndTradeDate)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx, stmt, string(session.Status), session.CurrentBarIndex, string(session.CurrentStage), session.CurrentCash, session.FrozenCash, session.CurrentAsset, session.UpdatedAt, nullableTime(session.CompletedAt), end, session.SessionID, session.UserID)
	if err != nil {
		return fmt.Errorf("update training session: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domainErr.ErrSessionNotFound
	}
	return nil
}

func (r *SessionRepository) SaveBars(ctx context.Context, bars []dom.Bar) error {
	if len(bars) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save replay bars: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	const stmt = `
		INSERT INTO training_replay_bars (
			session_id, user_id, symbol, bar_index, trade_date, open, close, high, low, volume, amount,
			pct_change, limit_up, limit_down, limit_status, tradable
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT (session_id, bar_index) DO UPDATE SET
			open=EXCLUDED.open, close=EXCLUDED.close, high=EXCLUDED.high, low=EXCLUDED.low,
			volume=EXCLUDED.volume, amount=EXCLUDED.amount, pct_change=EXCLUDED.pct_change,
			limit_up=EXCLUDED.limit_up, limit_down=EXCLUDED.limit_down, limit_status=EXCLUDED.limit_status,
			tradable=EXCLUDED.tradable`
	for _, bar := range bars {
		date, err := sqlDate(bar.TradeDate)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, stmt, bar.SessionID, bar.UserID, bar.Symbol, bar.BarIndex, date, bar.Open, bar.Close, bar.High, bar.Low, bar.Volume, bar.Amount, bar.PctChange, bar.LimitUp, bar.LimitDown, string(bar.LimitStatus), bar.Tradable); err != nil {
			return fmt.Errorf("save replay bar: %w", err)
		}
	}
	return tx.Commit()
}

func (r *SessionRepository) ListBars(ctx context.Context, sessionID string, userID int64) ([]dom.Bar, error) {
	rows, err := r.db.QueryContext(ctx, barSelectSQL+` WHERE session_id=$1 AND user_id=$2 ORDER BY bar_index ASC`, sessionID, userID)
	if err != nil {
		return nil, fmt.Errorf("list replay bars: %w", err)
	}
	defer rows.Close()
	out := make([]dom.Bar, 0)
	for rows.Next() {
		bar, err := scanBar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *bar)
	}
	return out, rows.Err()
}

func (r *SessionRepository) GetBar(ctx context.Context, sessionID string, userID int64, barIndex int) (*dom.Bar, error) {
	bar, err := scanBar(r.db.QueryRowContext(ctx, barSelectSQL+` WHERE session_id=$1 AND user_id=$2 AND bar_index=$3`, sessionID, userID, barIndex))
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrNoAvailableTrainingSample
	}
	if err != nil {
		return nil, fmt.Errorf("get replay bar: %w", err)
	}
	return bar, nil
}

func (r *SessionRepository) SavePosition(ctx context.Context, p *dom.Position) error {
	const stmt = `
		INSERT INTO training_positions (
			session_id, user_id, symbol, total_quantity, available_quantity, frozen_quantity, today_buy_quantity,
			cost_amount, avg_cost_price, market_value, unrealized_pnl, realized_pnl, last_trade_date, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,now())
		ON CONFLICT (session_id) DO UPDATE SET
			total_quantity=EXCLUDED.total_quantity, available_quantity=EXCLUDED.available_quantity,
			frozen_quantity=EXCLUDED.frozen_quantity, today_buy_quantity=EXCLUDED.today_buy_quantity,
			cost_amount=EXCLUDED.cost_amount, avg_cost_price=EXCLUDED.avg_cost_price,
			market_value=EXCLUDED.market_value, unrealized_pnl=EXCLUDED.unrealized_pnl,
			realized_pnl=EXCLUDED.realized_pnl, last_trade_date=EXCLUDED.last_trade_date, updated_at=now()`
	_, err := r.db.ExecContext(ctx, stmt, p.SessionID, p.UserID, p.Symbol, p.TotalQuantity, p.AvailableQty, p.FrozenQty, p.TodayBuyQty, p.CostAmount, p.AvgCostPrice, p.MarketValue, p.UnrealizedPnL, p.RealizedPnL, nullableDate(p.LastTradeDate))
	if err != nil {
		return fmt.Errorf("save training position: %w", err)
	}
	return nil
}

func (r *SessionRepository) GetPosition(ctx context.Context, sessionID string, userID int64) (*dom.Position, error) {
	p, err := scanPosition(r.db.QueryRowContext(ctx, positionSelectSQL+` WHERE session_id=$1 AND user_id=$2`, sessionID, userID))
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get training position: %w", err)
	}
	return p, nil
}

func (r *SessionRepository) SaveOrder(ctx context.Context, o *dom.Order) error {
	const stmt = `
		INSERT INTO training_orders (
			order_id, client_order_id, session_id, user_id, symbol, side, order_type, price, quantity, hand_count,
			stage, bar_index, trade_date, time_in_force, status, frozen_cash, frozen_quantity, reject_reason,
			created_at, cancelled_at, filled_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
		ON CONFLICT (order_id) DO UPDATE SET
			status=EXCLUDED.status, frozen_cash=EXCLUDED.frozen_cash, frozen_quantity=EXCLUDED.frozen_quantity,
			reject_reason=EXCLUDED.reject_reason, cancelled_at=EXCLUDED.cancelled_at, filled_at=EXCLUDED.filled_at`
	date, err := sqlDate(o.TradeDate)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, stmt, o.OrderID, nullableString(o.ClientOrderID), o.SessionID, o.UserID, o.Symbol, string(o.Side), string(o.OrderType), o.Price, o.Quantity, o.HandCount, string(o.Stage), o.BarIndex, date, string(o.TimeInForce), string(o.Status), o.FrozenCash, o.FrozenQuantity, nullableString(o.RejectReason), o.CreatedAt, nullableTime(o.CancelledAt), nullableTime(o.FilledAt))
	if err != nil {
		return fmt.Errorf("save training order: %w", err)
	}
	return nil
}

func (r *SessionRepository) GetOrder(ctx context.Context, orderID string, userID int64) (*dom.Order, error) {
	o, err := scanOrder(r.db.QueryRowContext(ctx, orderSelectSQL+` WHERE order_id=$1 AND user_id=$2`, orderID, userID))
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get training order: %w", err)
	}
	return o, nil
}

func (r *SessionRepository) ListOrders(ctx context.Context, sessionID string, userID int64) ([]*dom.Order, error) {
	rows, err := r.db.QueryContext(ctx, orderSelectSQL+` WHERE session_id=$1 AND user_id=$2 ORDER BY created_at ASC`, sessionID, userID)
	if err != nil {
		return nil, fmt.Errorf("list training orders: %w", err)
	}
	defer rows.Close()
	out := make([]*dom.Order, 0)
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *SessionRepository) UpdateOrder(ctx context.Context, order *dom.Order) error {
	return r.SaveOrder(ctx, order)
}

func (r *SessionRepository) SaveTrade(ctx context.Context, t *dom.Trade) error {
	const stmt = `
		INSERT INTO training_trades (
			trade_id, order_id, session_id, user_id, symbol, side, price, quantity, amount,
			commission, stamp_tax, transfer_fee, total_fee, stage, bar_index, trade_date, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		ON CONFLICT (trade_id) DO NOTHING`
	date, err := sqlDate(t.TradeDate)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, stmt, t.TradeID, t.OrderID, t.SessionID, t.UserID, t.Symbol, string(t.Side), t.Price, t.Quantity, t.Amount, t.Commission, t.StampTax, t.TransferFee, t.TotalFee, string(t.Stage), t.BarIndex, date, t.CreatedAt)
	if err != nil {
		return fmt.Errorf("save training trade: %w", err)
	}
	return nil
}

func (r *SessionRepository) ListTrades(ctx context.Context, sessionID string, userID int64) ([]*dom.Trade, error) {
	rows, err := r.db.QueryContext(ctx, tradeSelectSQL+` WHERE session_id=$1 AND user_id=$2 ORDER BY created_at ASC`, sessionID, userID)
	if err != nil {
		return nil, fmt.Errorf("list training trades: %w", err)
	}
	defer rows.Close()
	out := make([]*dom.Trade, 0)
	for rows.Next() {
		t, err := scanTrade(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *SessionRepository) SaveSnapshot(ctx context.Context, s *dom.Snapshot) error {
	const stmt = `
		INSERT INTO training_snapshots (
			snapshot_id, session_id, user_id, bar_index, stage, trade_date, cash, frozen_cash,
			position_quantity, available_quantity, frozen_quantity, market_value, total_asset, drawdown, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (snapshot_id) DO NOTHING`
	date, err := sqlDate(s.TradeDate)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, stmt, s.SnapshotID, s.SessionID, s.UserID, s.BarIndex, string(s.Stage), date, s.Cash, s.FrozenCash, s.PositionQuantity, s.AvailableQty, s.FrozenQty, s.MarketValue, s.TotalAsset, s.Drawdown, s.CreatedAt)
	if err != nil {
		return fmt.Errorf("save training snapshot: %w", err)
	}
	return nil
}

func (r *SessionRepository) ListSnapshots(ctx context.Context, sessionID string, userID int64) ([]*dom.Snapshot, error) {
	rows, err := r.db.QueryContext(ctx, snapshotSelectSQL+` WHERE session_id=$1 AND user_id=$2 ORDER BY created_at ASC`, sessionID, userID)
	if err != nil {
		return nil, fmt.Errorf("list training snapshots: %w", err)
	}
	defer rows.Close()
	out := make([]*dom.Snapshot, 0)
	for rows.Next() {
		s, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SessionRepository) SaveResult(ctx context.Context, res *dom.Result) error {
	const stmt = `
		INSERT INTO training_results (
			result_id, session_id, user_id, symbol, security_name, market, exchange, start_trade_date, end_trade_date,
			initial_asset, final_asset, profit_amount, return_rate, is_win, max_drawdown, trade_count,
			holding_days, profit_loss_ratio, success_rate, total_fee, forced_liquidation, bankrupt_after_completed, source_strategy_id, source_version_id, completed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)
		ON CONFLICT (session_id) DO NOTHING`
	start, err := sqlDate(res.StartTradeDate)
	if err != nil {
		return err
	}
	end, err := sqlDate(res.EndTradeDate)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, stmt, res.ResultID, res.SessionID, res.UserID, res.Symbol, res.SecurityName, res.Market, res.Exchange, start, end, res.InitialAsset, res.FinalAsset, res.ProfitAmount, res.ReturnRate, res.IsWin, res.MaxDrawdown, res.TradeCount, res.HoldingDays, nullableFloat(res.ProfitLossRatio), nullableFloat(res.SuccessRate), res.TotalFee, res.ForcedLiquidation, res.BankruptAfterCompletion, res.SourceStrategyID, res.SourceVersionID, res.CompletedAt)
	if err != nil {
		return fmt.Errorf("save training result: %w", err)
	}
	return nil
}

func (r *SessionRepository) GetResult(ctx context.Context, sessionID string, userID int64) (*dom.Result, error) {
	res, err := scanResult(r.db.QueryRowContext(ctx, resultSelectSQL+` WHERE session_id=$1 AND user_id=$2`, sessionID, userID))
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get training result: %w", err)
	}
	return res, nil
}

func (r *SessionRepository) ListResults(ctx context.Context, userID int64, filter dom.ResultFilter) ([]*dom.Result, int, error) {
	pageSize := filter.PageSize
	if filter.Limit > 0 {
		pageSize = filter.Limit
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	args := []any{userID}
	conditions := []string{"user_id=$1"}
	if filter.Symbol != "" {
		args = append(args, strings.ToUpper(filter.Symbol))
		conditions = append(conditions, fmt.Sprintf("symbol=$%d", len(args)))
	}
	if filter.StartDate != "" {
		args = append(args, filter.StartDate)
		conditions = append(conditions, fmt.Sprintf("start_trade_date>=$%d", len(args)))
	}
	if filter.EndDate != "" {
		args = append(args, filter.EndDate)
		conditions = append(conditions, fmt.Sprintf("start_trade_date<=$%d", len(args)))
	}
	if filter.OnlyWin {
		conditions = append(conditions, "is_win=true")
	}
	if filter.SourceStrategyID > 0 {
		args = append(args, filter.SourceStrategyID)
		conditions = append(conditions, fmt.Sprintf("source_strategy_id=$%d", len(args)))
	}
	if filter.SourceVersionID > 0 {
		args = append(args, filter.SourceVersionID)
		conditions = append(conditions, fmt.Sprintf("source_version_id=$%d", len(args)))
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM training_results WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := r.db.QueryContext(ctx, resultSelectSQL+` WHERE `+where+fmt.Sprintf(` ORDER BY completed_at DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list training results: %w", err)
	}
	defer rows.Close()
	out := make([]*dom.Result, 0, pageSize)
	for rows.Next() {
		item, err := scanResult(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}

func (r *SessionRepository) AlreadyTrained(ctx context.Context, userID int64, symbol string, startDate time.Time) bool {
	var exists bool
	_ = r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM training_results WHERE user_id=$1 AND symbol=$2 AND start_trade_date=$3)`, userID, strings.ToUpper(symbol), startDate).Scan(&exists)
	return exists
}

const sessionSelectSQL = `SELECT session_id, opportunity_id, user_id, symbol, security_name, market, exchange, mode, blind_mode, status, start_trade_date, end_trade_date, preload_start_date, bar_count, current_bar_index, current_stage, initial_asset, initial_cash, current_cash, frozen_cash, current_asset, fee_config, order_config, margin_config, source_strategy_id, source_version_id, created_at, updated_at, completed_at FROM training_sessions`

func scanSession(row interface{ Scan(dest ...any) error }) (*dom.Session, error) {
	var s dom.Session
	var mode, status, stage string
	var start, end, preload time.Time
	var completed sql.NullTime
	var feeJSON, orderJSON, marginJSON []byte
	if err := row.Scan(&s.SessionID, &s.OpportunityID, &s.UserID, &s.Symbol, &s.SecurityName, &s.Market, &s.Exchange, &mode, &s.BlindMode, &status, &start, &end, &preload, &s.BarCount, &s.CurrentBarIndex, &stage, &s.InitialAsset, &s.InitialCash, &s.CurrentCash, &s.FrozenCash, &s.CurrentAsset, &feeJSON, &orderJSON, &marginJSON, &s.SourceStrategyID, &s.SourceVersionID, &s.CreatedAt, &s.UpdatedAt, &completed); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(feeJSON, &s.FeeConfig)
	_ = json.Unmarshal(orderJSON, &s.OrderConfig)
	_ = json.Unmarshal(marginJSON, &s.MarginConfig)
	s.Mode = dom.Mode(mode)
	s.Status = dom.SessionStatus(status)
	s.CurrentStage = dom.Stage(stage)
	s.StartTradeDate = formatDate(start)
	s.EndTradeDate = formatDate(end)
	s.PreloadDate = formatDate(preload)
	if completed.Valid {
		s.CompletedAt = &completed.Time
	}
	return &s, nil
}

const barSelectSQL = `SELECT session_id, user_id, symbol, bar_index, trade_date, open, close, high, low, COALESCE(volume,0), COALESCE(amount,0), COALESCE(pct_change,0), COALESCE(limit_up,0), COALESCE(limit_down,0), COALESCE(limit_status,'NONE'), tradable FROM training_replay_bars`

func scanBar(row interface{ Scan(dest ...any) error }) (*dom.Bar, error) {
	var b dom.Bar
	var date time.Time
	var limit string
	if err := row.Scan(&b.SessionID, &b.UserID, &b.Symbol, &b.BarIndex, &date, &b.Open, &b.Close, &b.High, &b.Low, &b.Volume, &b.Amount, &b.PctChange, &b.LimitUp, &b.LimitDown, &limit, &b.Tradable); err != nil {
		return nil, err
	}
	b.TradeDate = formatDate(date)
	b.LimitStatus = dom.LimitStatus(limit)
	return &b, nil
}

const positionSelectSQL = `SELECT session_id, user_id, symbol, total_quantity, available_quantity, frozen_quantity, today_buy_quantity, cost_amount, avg_cost_price, market_value, unrealized_pnl, realized_pnl, last_trade_date FROM training_positions`

func scanPosition(row interface{ Scan(dest ...any) error }) (*dom.Position, error) {
	var p dom.Position
	var last sql.NullTime
	if err := row.Scan(&p.SessionID, &p.UserID, &p.Symbol, &p.TotalQuantity, &p.AvailableQty, &p.FrozenQty, &p.TodayBuyQty, &p.CostAmount, &p.AvgCostPrice, &p.MarketValue, &p.UnrealizedPnL, &p.RealizedPnL, &last); err != nil {
		return nil, err
	}
	if last.Valid {
		p.LastTradeDate = formatDate(last.Time)
	}
	return &p, nil
}

const orderSelectSQL = `SELECT order_id, COALESCE(client_order_id,''), session_id, user_id, symbol, side, order_type, COALESCE(price,0), quantity, hand_count, stage, bar_index, trade_date, time_in_force, status, frozen_cash, frozen_quantity, COALESCE(reject_reason,''), created_at, cancelled_at, filled_at FROM training_orders`

func scanOrder(row interface{ Scan(dest ...any) error }) (*dom.Order, error) {
	var o dom.Order
	var side, typ, stage, tif, status string
	var date time.Time
	var cancelled, filled sql.NullTime
	if err := row.Scan(&o.OrderID, &o.ClientOrderID, &o.SessionID, &o.UserID, &o.Symbol, &side, &typ, &o.Price, &o.Quantity, &o.HandCount, &stage, &o.BarIndex, &date, &tif, &status, &o.FrozenCash, &o.FrozenQuantity, &o.RejectReason, &o.CreatedAt, &cancelled, &filled); err != nil {
		return nil, err
	}
	o.Side = dom.OrderSide(side)
	o.OrderType = dom.OrderType(typ)
	o.Stage = dom.Stage(stage)
	o.TimeInForce = dom.TimeInForce(tif)
	o.Status = dom.OrderStatus(status)
	o.TradeDate = formatDate(date)
	if cancelled.Valid {
		o.CancelledAt = &cancelled.Time
	}
	if filled.Valid {
		o.FilledAt = &filled.Time
	}
	return &o, nil
}

const tradeSelectSQL = `SELECT trade_id, order_id, session_id, user_id, symbol, side, price, quantity, amount, commission, stamp_tax, transfer_fee, total_fee, stage, bar_index, trade_date, created_at FROM training_trades`

func scanTrade(row interface{ Scan(dest ...any) error }) (*dom.Trade, error) {
	var t dom.Trade
	var side, stage string
	var date time.Time
	if err := row.Scan(&t.TradeID, &t.OrderID, &t.SessionID, &t.UserID, &t.Symbol, &side, &t.Price, &t.Quantity, &t.Amount, &t.Commission, &t.StampTax, &t.TransferFee, &t.TotalFee, &stage, &t.BarIndex, &date, &t.CreatedAt); err != nil {
		return nil, err
	}
	t.Side = dom.OrderSide(side)
	t.Stage = dom.Stage(stage)
	t.TradeDate = formatDate(date)
	return &t, nil
}

const snapshotSelectSQL = `SELECT snapshot_id, session_id, user_id, bar_index, stage, trade_date, cash, frozen_cash, position_quantity, available_quantity, frozen_quantity, market_value, total_asset, drawdown, created_at FROM training_snapshots`

func scanSnapshot(row interface{ Scan(dest ...any) error }) (*dom.Snapshot, error) {
	var s dom.Snapshot
	var stage string
	var date time.Time
	if err := row.Scan(&s.SnapshotID, &s.SessionID, &s.UserID, &s.BarIndex, &stage, &date, &s.Cash, &s.FrozenCash, &s.PositionQuantity, &s.AvailableQty, &s.FrozenQty, &s.MarketValue, &s.TotalAsset, &s.Drawdown, &s.CreatedAt); err != nil {
		return nil, err
	}
	s.Stage = dom.Stage(stage)
	s.TradeDate = formatDate(date)
	return &s, nil
}

const resultSelectSQL = `SELECT result_id, session_id, user_id, symbol, security_name, market, exchange, start_trade_date, end_trade_date, initial_asset, final_asset, profit_amount, return_rate, is_win, max_drawdown, trade_count, holding_days, profit_loss_ratio, success_rate, total_fee, forced_liquidation, bankrupt_after_completed, source_strategy_id, source_version_id, completed_at FROM training_results`

func scanResult(row interface{ Scan(dest ...any) error }) (*dom.Result, error) {
	var r dom.Result
	var start, end time.Time
	var pl, success sql.NullFloat64
	if err := row.Scan(&r.ResultID, &r.SessionID, &r.UserID, &r.Symbol, &r.SecurityName, &r.Market, &r.Exchange, &start, &end, &r.InitialAsset, &r.FinalAsset, &r.ProfitAmount, &r.ReturnRate, &r.IsWin, &r.MaxDrawdown, &r.TradeCount, &r.HoldingDays, &pl, &success, &r.TotalFee, &r.ForcedLiquidation, &r.BankruptAfterCompletion, &r.SourceStrategyID, &r.SourceVersionID, &r.CompletedAt); err != nil {
		return nil, err
	}
	r.StartTradeDate = formatDate(start)
	r.EndTradeDate = formatDate(end)
	r.ProfitLossRatio = scanNullableFloat(pl)
	r.SuccessRate = scanNullableFloat(success)
	return &r, nil
}
