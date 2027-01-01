// Package testfixture exposes the dashboard server to cross-service integration tests.
package testfixture

import (
	"database/sql"

	"github.com/agoXQ/QuantLab/app/market/internal/server"
	"github.com/agoXQ/QuantLab/app/market/pb"
)

func Dashboard(db *sql.DB) pb.MarketDashboardServiceServer { return server.NewDashboardServer(db) }
