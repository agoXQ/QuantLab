package svc

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/ranking/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/ranking/internal/config"
)

type ServiceContext struct {
	Config     config.Config
	DB         *sql.DB
	TrainingDB *sql.DB
	Repository *postgres.Repository
}

func NewServiceContext(c config.Config) *ServiceContext {
	db, trainingDB, repo := buildRepository(c)
	return &ServiceContext{
		Config:     c,
		DB:         db,
		TrainingDB: trainingDB,
		Repository: repo,
	}
}

// Close releases external handles owned by the ranking service.
func (sc *ServiceContext) Close() {
	if sc == nil {
		return
	}
	if sc.DB != nil {
		_ = sc.DB.Close()
	}
	if sc.TrainingDB != nil {
		_ = sc.TrainingDB.Close()
	}
}

func buildRepository(c config.Config) (*sql.DB, *sql.DB, *postgres.Repository) {
	db := openOptionalPostgres("backtest", c.Postgres)
	trainingDB := openOptionalPostgres("training", c.TrainingPostgres)
	if db == nil && trainingDB == nil {
		log.Printf("[ranking] postgres DSNs empty/unavailable; ranking lists will be empty")
		return nil, nil, nil
	}
	log.Printf("[ranking] postgres repositories wired: backtest=%v training=%v", db != nil, trainingDB != nil)
	return db, trainingDB, postgres.NewRepository(db, trainingDB)
}

func openOptionalPostgres(name string, cfg config.PostgresConfig) *sql.DB {
	if cfg.DSN == "" {
		log.Printf("[ranking] %s postgres DSN empty", name)
		return nil
	}
	db, err := openPostgres(cfg)
	if err != nil {
		log.Printf("[ranking] warning: %s postgres unavailable: %v", name, err)
		return nil
	}
	return db
}

func openPostgres(cfg config.PostgresConfig) (*sql.DB, error) {
	db, err := sql.Open("postgres", cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if cfg.MaxOpenConns > 0 {
		db.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		db.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	db.SetConnMaxLifetime(time.Hour)
	pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}
