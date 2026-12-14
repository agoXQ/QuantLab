package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/planner"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/validator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	_ "github.com/lib/pq"
)

func main() {
	entity := flag.String("entity", "", "migration entity: saved_formula, strategy_version or backtest_job")
	write := flag.Bool("apply", false, "apply the migration after the affected service is quiesced")
	limit := flag.Int("batch-size", 200, "maximum number of rows per transaction")
	archivePath := flag.String("original-archive", "", "trusted archive from the original execution")
	archiveHash := flag.String("archive-sha256", "", "recorded archive SHA-256")
	sourceID := flag.Int64("source-job", 0, "original backtest job ID")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *entity, *write, *limit, originalArchive{sourceID: *sourceID, path: *archivePath, sha256: *archiveHash}); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, entity string, write bool, limit int, archive originalArchive) error {
	switch entity {
	case "saved_formula", "strategy_version", "backtest_job":
	default:
		return fmt.Errorf("choose saved_formula, strategy_version or backtest_job")
	}
	dsn := os.Getenv("QUANTLAB_PROFILE_MIGRATION_DSN")
	if dsn == "" {
		return fmt.Errorf("QUANTLAB_PROFILE_MIGRATION_DSN is required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	if limit < 1 || limit > 200 {
		return fmt.Errorf("migration batch size must be 1–200")
	}
	if entity == "backtest_job" {
		return migrateBacktests(ctx, db, write, limit, archive)
	}
	if !write {
		var count int
		err := db.QueryRowContext(ctx, `SELECT count(*) FROM `+entity+
			` WHERE formula_profile IN ('', 'quantlab_v1')`).Scan(&count)
		if err == nil {
			fmt.Printf("%s pending=%d\n", entity, count)
		}
		return err
	}
	if _, err := db.ExecContext(ctx, createRecordLedger); err != nil {
		return err
	}
	compiler := migrationCompiler()
	for {
		count, err := migrateRecords(ctx, db, entity, limit, compiler)
		if err != nil {
			return err
		}
		fmt.Printf("%s migrated=%d\n", entity, count)
		if count == 0 {
			return nil
		}
	}
}

func migrationCompiler() formula.Service {
	functions, variables := function.NewRegistry(), variable.NewRegistry()
	return formula.WithDailyFieldsCapabilities(formula.NewService(
		lexer.NewLexer(), parser.NewParser(functions, variables), validator.NewValidator(functions, variables),
		optimizer.NewOptimizer(), planner.NewPlanner(), functions,
	))
}
