// Build separately inside an exported QuantLab source tree. Only synthetic in-memory records.
package main

import (
	"fmt"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	infraFunc "github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	infraLexer "github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	infraOptimizer "github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
	infraParser "github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	infraPlanner "github.com/agoXQ/QuantLab/app/formula/infrastructure/planner"
	infraValidator "github.com/agoXQ/QuantLab/app/formula/infrastructure/validator"
	infraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/library/memory"
	handler "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/gin-gonic/gin"
	"net"
	"net/http"
	"os"
)

func main() {
	gin.SetMode(gin.ReleaseMode)
	g := gin.New()
	g.Use(func(c *gin.Context) {
		c.Request.Header.Set("X-User-Id", "71")
		c.Next()
		fmt.Fprintln(os.Stderr, c.Request.Method, c.Request.URL.Path, c.Writer.Status())
	})
	lib := formula.NewLibraryService(memory.NewRepository(), nil)
	fn, vars := infraFunc.NewRegistry(), infraVar.NewRegistry()
	svc := formula.WithOHLCVCapabilities(formula.NewService(infraLexer.NewLexer(), infraParser.NewParser(fn, vars), infraValidator.NewValidator(fn, vars), infraOptimizer.NewOptimizer(), infraPlanner.NewPlanner(), fn))
	eval := formula.NewEvaluatorService(svc, ev.New(ind.NewLibrary(), vars))
	bars := data.NewInMemory()
	bars.SetBars("600001.SH", []series.Bar{{Timestamp: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), Open: 100, High: 110, Low: 90, Close: 105, Volume: 1, Amount: 105}})
	handler.NewHandlerWithScreen(svc, eval, nil, lib, bars).RegisterRoutes(g.Group("/api/v1/formulas"))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	fmt.Println("http://" + ln.Addr().String())
	if err = http.Serve(ln, g); err != nil {
		panic(err)
	}
}
