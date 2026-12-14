package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/lib/pq"
)

const createRecordLedger = `
CREATE TABLE IF NOT EXISTS formula_profile_migration (
    entity text NOT NULL,
    source_id bigint NOT NULL,
    original_profile text NOT NULL,
    validation_error text NOT NULL DEFAULT '',
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (entity, source_id)
)`

type migrationRecord struct {
	id      int64
	profile string
	rules   []string
}

func migrateRecords(ctx context.Context, db *sql.DB, entity string, limit int, compiler formula.Service) (int, error) {
	var selectRows string
	switch entity {
	case "saved_formula":
		selectRows = `SELECT id, formula_profile, ARRAY[expression] FROM saved_formula`
	case "strategy_version":
		selectRows = `SELECT id, formula_profile, ARRAY[formula_text, buy_rule, sell_rule, risk_rule, position_rule, rebalance_rule, ranking_rule] FROM strategy_version`
	default:
		return 0, fmt.Errorf("unexpected migration entity %q", entity)
	}
	if limit < 1 || limit > 200 {
		return 0, fmt.Errorf("migration batch size must be 1–200")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	started := time.Now()
	rows, err := tx.QueryContext(ctx, selectRows+
		` WHERE formula_profile IN ('', 'quantlab_v1') ORDER BY id LIMIT $1 FOR UPDATE`, limit)
	if err != nil {
		return 0, err
	}
	records, err := collectRecords(rows)
	if err != nil {
		return 0, err
	}
	locked := time.Since(started)
	for _, record := range records {
		problem, err := validateRules(ctx, compiler, record.rules)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO formula_profile_migration(entity, source_id, original_profile, validation_error)
			VALUES ($1,$2,$3,$4) ON CONFLICT (entity, source_id) DO NOTHING
		`, entity, record.id, record.profile, problem); err != nil {
			return 0, err
		}
		// Entity is selected from the two literal table names above.
		if _, err := tx.ExecContext(ctx, `UPDATE `+entity+` SET formula_profile='tdx_daily_v1' WHERE id=$1`, record.id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if len(records) > 0 {
		fmt.Printf("%s cursor=%d rows=%d select_and_lock=%s transaction=%s\n", entity, records[len(records)-1].id, len(records), locked, time.Since(started))
	}
	return len(records), nil
}

func validateRules(ctx context.Context, compiler formula.Service, rules []string) (string, error) {
	var issues []string
	names := []string{"formula", "buy_rule", "sell_rule", "risk_rule", "position_rule", "rebalance_rule", "ranking_rule"}
	for i, rule := range rules {
		if strings.TrimSpace(rule) == "" && i > 0 {
			continue
		}
		result, err := compiler.Compile(ctx, rule)
		if err != nil {
			return "", err
		}
		if !result.Valid {
			issues = append(issues, names[i]+": "+result.ErrorMsg)
		}
	}
	return strings.Join(issues, "\n"), nil
}

func collectRecords(rows *sql.Rows) ([]migrationRecord, error) {
	defer rows.Close()
	var records []migrationRecord
	for rows.Next() {
		var record migrationRecord
		var nullableRules []sql.NullString
		if err := rows.Scan(&record.id, &record.profile, pq.Array(&nullableRules)); err != nil {
			return nil, err
		}
		for _, rule := range nullableRules {
			record.rules = append(record.rules, rule.String)
		}
		records = append(records, record)
	}
	return records, rows.Err()
}
