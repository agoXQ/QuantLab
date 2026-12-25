package svc

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/portfolio/internal/config"
	refs "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/researchref"
	_ "github.com/lib/pq"
	"google.golang.org/grpc"
)

//go:embed schema.sql
var schema string

type ServiceContext struct {
	ReferenceConn *grpc.ClientConn
	Available     func(context.Context, int64) (bool, error)
	DB            *sql.DB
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
	conn := researchref.Dial(c.StrategyPort)
	client := refs.NewStrategyServiceClient(conn)
	return &ServiceContext{DB: db, ReferenceConn: conn, Available: func(ctx context.Context, id int64) (bool, error) {
		out, err := client.GetReferenceState(ctx, &refs.GetReferenceStateRequest{StrategyId: id})
		return out.GetAvailable(), err
	}}, nil
}
