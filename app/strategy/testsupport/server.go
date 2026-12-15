//go:build integration

package testsupport

import (
	"database/sql"
	st "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	pg "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/strategy/internal/server"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
)

func Strategies(db *sql.DB) pb.StrategyServiceServer {
	service := st.NewService(st.Dependencies{Strategies: pg.NewStrategyRepository(db), Versions: pg.NewVersionRepository(db), Forks: pg.NewForkRepository(db)})
	return server.NewStrategyServiceServer(&svc.ServiceContext{DB: db, StrategySvc: service})
}
