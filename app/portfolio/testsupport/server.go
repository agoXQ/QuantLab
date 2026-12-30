//go:build integration

package testsupport

import (
	"context"
	"database/sql"

	"github.com/agoXQ/QuantLab/app/portfolio/internal/server"
	"github.com/agoXQ/QuantLab/app/portfolio/internal/svc"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"
)

// Portfolios exposes the real gRPC server for cross-service integration tests.
func Portfolios(db *sql.DB, available func(context.Context, int64) (bool, error)) pb.PortfolioServiceServer {
	return server.NewPortfolioServiceServer(&svc.ServiceContext{DB: db, Available: available})
}
