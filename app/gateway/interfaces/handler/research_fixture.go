//go:build integration

package handler

import (
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	cp "github.com/agoXQ/QuantLab/app/mcp/pb"
	"github.com/gin-gonic/gin"
	"net/http"
)

// ResearchFixture runs the real read handler with an isolated test session.
func ResearchFixture(client bt.BacktestServiceClient, owner int64) http.Handler {
	router := gin.New()
	h := NewHandler(&svc.ServiceContext{Backtest: client})
	h.registerBacktests(router.Group("/api/v1", func(c *gin.Context) { c.Set("gateway_caller_id", owner) }))
	return router
}

// ConfirmationFixture exposes the website decision endpoints for a synthetic session only.
func ConfirmationFixture(client cp.MCPControlClient, owner int64) http.Handler {
	router := gin.New()
	mountControl(router.Group("/api/v1", func(c *gin.Context) { c.Set("gateway_caller_id", owner) }), client, "https://ql.example")
	return router
}
