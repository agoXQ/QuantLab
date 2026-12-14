//go:build studio_integration

package handler

import (
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	mem "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/memory"
	handler "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	fpb "github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	spb "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// TestStudioBridge serves synthetic data only on loopback during the browser suite.
func TestStudioBridge(t *testing.T) {
	dir := os.Getenv("STUDIO_FIXTURE_DIR")
	if dir == "" {
		t.Fatal("set STUDIO_FIXTURE_DIR to an empty temporary directory")
	}

	conn, err := grpc.NewClient("127.0.0.1:15981", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	f := gin.New()
	handler.NewHandlerWithScreen(nil, nil, nil, formula.NewLibraryService(mem.NewRepository(), nil), nil).RegisterRoutes(f.Group("/api/v1/formula"))
	fs := httptest.NewServer(f)
	defer fs.Close()
	fc, err := grpc.NewClient("127.0.0.1:8098", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer fc.Close()
	sc, err := grpc.NewClient("127.0.0.1:15982", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Close()
	h := NewHandler(&svc.ServiceContext{Strategy: spb.NewStrategyServiceClient(sc), FormulaHTTPAddr: fs.URL, Formula: fpb.NewFormulaServiceClient(fc), Backtest: pb.NewBacktestServiceClient(conn)})
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", int64(71)); c.Next() })
	h.registerStrategies(r.Group("/api/v1"))
	h.registerFormulas(r.Group("/api/v1"))
	h.registerBacktests(r.Group("/api/v1"))
	s := httptest.NewServer(r)
	defer s.Close()
	if err := os.WriteFile(dir+"/http", []byte(s.URL), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 600; i++ {
		if _, e := os.Stat(dir + "/done"); e == nil {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("browser did not signal completion")
}
