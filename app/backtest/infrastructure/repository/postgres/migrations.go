// Package postgres provides backtest repository implementations backed by
// PostgreSQL.
//
// Schema management is intentionally embedded so the service can self-
// bootstrap during local development. The canonical migration files live
// under app/backtest/migrations and stay the source of truth for any
// production deployment that runs a dedicated migration tool.
package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/agoXQ/QuantLab/app/backtest/migrations"
)

// EnsureSchema creates the backtest schema if missing. It is safe to call
// repeatedly; every statement uses IF NOT EXISTS guards so the operation is
// idempotent across boots.
func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, migrations.Schema()); err != nil {
		return fmt.Errorf("apply backtest schema: %w", err)
	}
	return nil
}
