package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	formulapg "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/postgres"
	strategypg "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	_ "github.com/lib/pq"
)

func migrationTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("PROFILE_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("PROFILE_MIGRATION_TEST_DSN is unset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("profile_test_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec("SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSingleProfileSchemaDefaults(t *testing.T) {
	db := migrationTestDB(t)
	ctx := context.Background()
	if err := formulapg.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := strategypg.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"saved_formula", "strategy_version"} {
		var value string
		err := db.QueryRowContext(ctx, `
			SELECT column_default FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name=$1 AND column_name='formula_profile'
		`, table).Scan(&value)
		if err != nil || value != "'tdx_daily_v1'::character varying" {
			t.Errorf("%s default=%q (%v), want tdx_daily_v1", table, value, err)
		}
	}
}

func TestMigrateFormulaAndStrategyKeepsIdentityAndOldRevision(t *testing.T) {
	db := migrationTestDB(t)
	ctx := context.Background()
	if err := formulapg.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := strategypg.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, createRecordLedger); err != nil {
		t.Fatal(err)
	}
	var formulaID, strategyID, versionID int64
	if err := db.QueryRowContext(ctx, `INSERT INTO saved_formula(owner_id,name,rule_type,expression,created_at,updated_at,formula_profile) VALUES (42,'migration','stock_select','REFX(C,1)',now(),now(),'quantlab_v1') RETURNING id`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO strategy(author_id,title) VALUES (42,'migration') RETURNING id`).Scan(&strategyID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO strategy_version(strategy_id,version_no,formula_text,formula_profile) VALUES ($1,'v1','C>0','') RETURNING id`, strategyID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	for entity, id := range map[string]int64{"saved_formula": formulaID, "strategy_version": versionID} {
		for _, expected := range []int{1, 0} {
			count, err := migrateRecords(ctx, db, entity, 1, migrationCompiler())
			if err != nil || count != expected {
				t.Fatalf("%s migrated %d (%v), want %d", entity, count, err, expected)
			}
		}
		var profile, source, problem string
		err := db.QueryRowContext(ctx, `SELECT formula_profile, original_profile, validation_error FROM `+entity+`
			JOIN formula_profile_migration ON entity=$1 AND source_id=id WHERE id=$2`, entity, id).Scan(&profile, &source, &problem)
		if err != nil || profile != "tdx_daily_v1" || (entity == "saved_formula" && (source != "quantlab_v1" || problem == "")) {
			t.Fatalf("%s: profile=%q source=%q problem=%q (%v)", entity, profile, source, problem, err)
		}
	}
	var revisions int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM saved_formula_revision WHERE formula_id=$1 AND expression='REFX(C,1)'`, formulaID).Scan(&revisions); err != nil || revisions != 2 {
		t.Fatalf("want original and migrated revisions, got %d (%v)", revisions, err)
	}
}

func TestSnapshotRequirements(t *testing.T) {
	for rule, expected := range map[string]string{"C>0": "", "FINANCE(1)>0": "snapshot_unavailable", "ZHBLOCKNUM()>0": "snapshot_unavailable", "ROE>0": "invalid_formula"} {
		reason, err := checkFixedSnapshots(context.Background(), &backtestjob.BacktestJob{Formula: rule})
		if err != nil || reason != expected {
			t.Errorf("%s: got %q %v want %q", rule, reason, err, expected)
		}
	}
}
