package postgres

import (
	"context"
	"database/sql"
	"fmt"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

type AccountRepository struct{ db *sql.DB }

func NewAccountRepository(db *sql.DB) *AccountRepository { return &AccountRepository{db: db} }

func (r *AccountRepository) Get(ctx context.Context, userID int64) (*dom.Account, error) {
	const q = `
		SELECT user_id, cash, frozen_cash, total_asset, cumulative_profit, cumulative_return,
		       training_count, win_count, loss_count, bankrupt_count, max_drawdown,
		       total_trade_count, avg_holding_days, profit_loss_ratio, status, version, created_at, updated_at
		FROM training_accounts WHERE user_id = $1`
	row := r.db.QueryRowContext(ctx, q, userID)
	acct, err := scanAccount(row)
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrInvalidUserID
	}
	if err != nil {
		return nil, fmt.Errorf("get training account: %w", err)
	}
	return acct, nil
}

func (r *AccountRepository) Save(ctx context.Context, account *dom.Account) error {
	const stmt = `
		INSERT INTO training_accounts (
			user_id, cash, frozen_cash, total_asset, cumulative_profit, cumulative_return,
			training_count, win_count, loss_count, bankrupt_count, max_drawdown,
			total_trade_count, avg_holding_days, profit_loss_ratio, status, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		ON CONFLICT (user_id) DO UPDATE SET
			cash = EXCLUDED.cash,
			frozen_cash = EXCLUDED.frozen_cash,
			total_asset = EXCLUDED.total_asset,
			cumulative_profit = EXCLUDED.cumulative_profit,
			cumulative_return = EXCLUDED.cumulative_return,
			training_count = EXCLUDED.training_count,
			win_count = EXCLUDED.win_count,
			loss_count = EXCLUDED.loss_count,
			bankrupt_count = EXCLUDED.bankrupt_count,
			max_drawdown = EXCLUDED.max_drawdown,
			total_trade_count = EXCLUDED.total_trade_count,
			avg_holding_days = EXCLUDED.avg_holding_days,
			profit_loss_ratio = EXCLUDED.profit_loss_ratio,
			status = EXCLUDED.status,
			version = training_accounts.version + 1,
			updated_at = EXCLUDED.updated_at`
	_, err := r.db.ExecContext(ctx, stmt,
		account.UserID, account.Cash, account.FrozenCash, account.TotalAsset, account.CumulativeProfit, account.CumulativeReturn,
		account.TrainingCount, account.WinCount, account.LossCount, account.BankruptCount, account.MaxDrawdown,
		account.TotalTradeCount, account.AvgHoldingDays, nullableFloat(account.ProfitLossRatio), string(account.Status), account.Version,
		account.CreatedAt, account.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("save training account: %w", err)
	}
	return nil
}

type accountScanner interface{ Scan(dest ...any) error }

func scanAccount(row accountScanner) (*dom.Account, error) {
	var acct dom.Account
	var status string
	var ratio sql.NullFloat64
	if err := row.Scan(
		&acct.UserID, &acct.Cash, &acct.FrozenCash, &acct.TotalAsset, &acct.CumulativeProfit, &acct.CumulativeReturn,
		&acct.TrainingCount, &acct.WinCount, &acct.LossCount, &acct.BankruptCount, &acct.MaxDrawdown,
		&acct.TotalTradeCount, &acct.AvgHoldingDays, &ratio, &status, &acct.Version, &acct.CreatedAt, &acct.UpdatedAt,
	); err != nil {
		return nil, err
	}
	acct.ProfitLossRatio = scanNullableFloat(ratio)
	acct.Status = dom.AccountStatus(status)
	return &acct, nil
}
