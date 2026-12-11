package svc

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/portfolio/internal/config"
	_ "github.com/lib/pq"
)

//go:embed schema.sql
var schema string

type ServiceContext struct {
	DB *sql.DB
}

func NewServiceContext(c config.Config) (*ServiceContext, error) {
	db, err := sql.Open("postgres", c.Postgres.DSN)
	if err != nil {
		return nil, fmt.Errorf("open portfolio database: %w", err)
	}
	db.SetMaxOpenConns(c.Postgres.MaxOpenConns)
	db.SetMaxIdleConns(c.Postgres.MaxIdleConns)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err == nil && c.Postgres.AutoMigrate {
		_, err = db.ExecContext(ctx, schema)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize portfolio database: %w", err)
	}
	return &ServiceContext{DB: db}, nil
}
