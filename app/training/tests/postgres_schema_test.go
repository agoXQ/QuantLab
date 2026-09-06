package tests

import (
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/training/infrastructure/repository/postgres"
)

func TestPostgresSchemaIncludesTrainingTables(t *testing.T) {
	schema := postgres.SchemaForTest()
	for _, table := range []string{
		"training_accounts",
		"training_opportunity_batches",
		"training_opportunities",
		"training_sessions",
		"training_orders",
		"training_trades",
		"training_positions",
		"training_snapshots",
		"training_results",
		"training_replay_bars",
	} {
		if !strings.Contains(schema, table) {
			t.Fatalf("schema missing table %s", table)
		}
	}
}

func TestPostgresSchemaIncludesSessionConfigSnapshots(t *testing.T) {
	schema := postgres.SchemaForTest()
	for _, column := range []string{"fee_config", "order_config", "margin_config"} {
		if !strings.Contains(schema, column+" JSONB NOT NULL DEFAULT '{}'::jsonb") {
			t.Fatalf("schema missing session config snapshot column %s", column)
		}
	}
}

func TestPostgresSchemaIncludesTrainingRankingIndexes(t *testing.T) {
	schema := postgres.SchemaForTest()
	for _, index := range []string{
		"idx_training_sessions_blind_user_session",
		"idx_training_results_completed_user",
		"idx_training_results_user_session",
		"idx_training_results_return_rate",
	} {
		if !strings.Contains(schema, index) {
			t.Fatalf("schema missing training ranking index %s", index)
		}
	}
}
