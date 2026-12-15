//go:build integration

package handler

import (
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
	"net/http"
)

// ResearchFixture runs the real read handler with an isolated test session.
func ResearchFixture(client bt.BacktestServiceClient, owner int64) http.Handler {
	router := gin.New()
	h := NewHandler(&svc.ServiceContext{Backtest: client})
	router.GET("/api/v1/backtests/:id", func(c *gin.Context) { c.Set("gateway_caller_id", owner) }, h.backtestGet)
	return router
}
