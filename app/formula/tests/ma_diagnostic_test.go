package tests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	api "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/agoXQ/QuantLab/app/formula/internal/logic"
	"github.com/agoXQ/QuantLab/app/formula/internal/svc"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/gin-gonic/gin"
)

const missingPeriod = "MA 缺少第二个参数，请填写周期，例如 MA(CLOSE,20)"

func TestMissingMAPeriodParser(t *testing.T) {
	for expr, pos := range map[string]int{
		"CLOSE > MA(CLOSE,)":       17,
		"  均线:=ma(REF(C,1),\n  );": 25,
		"MA(MA(CLOSE,),20)":        12,
	} {
		err := parseFormulaErr(t, expr)
		var diag *domain.FormulaError
		if !errors.As(err, &diag) || diag.Code != 1000 || diag.Message != missingPeriod || diag.Pos != pos {
			t.Errorf("%q: expected missing MA period at right parenthesis, got %v", expr, err)
		}
	}
	for _, expr := range []string{"REF(CLOSE,)", "MA(CLOSE,5,)", "MA(CLOSE,2+)", "MA(CLOSE,"} {
		if err := parseFormulaErr(t, expr); err == nil || strings.Contains(err.Error(), missingPeriod) {
			t.Errorf("unrelated error for %s: %v", expr, err)
		}
	}
}

func TestMissingMAPeriodValidateAndScreen(t *testing.T) {
	compiler := f.WithDailyFieldsCapabilities(newService())
	validate := logic.NewValidateLogic(context.Background(), &svc.ServiceContext{FormulaService: compiler})
	res, err := validate.Validate(&pb.ValidateRequest{Formula: "CLOSE > MA(CLOSE,)", FormulaProfile: "tdx_daily_v1"})
	want := "[1000] " + missingPeriod + " (pos:17)"
	if err != nil || res.GetValid() || res.GetErrorCode() != 1004 || res.GetError() != want {
		t.Errorf("validate: expected %s, got %v, %v", want, res, err)
	}

	eval := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := &referencePort{InMemory: data.NewInMemory()}
	port.SetBars("600519", mkBars(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), []float64{10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}))
	h := api.NewHandlerWithScreen(compiler, eval, f.NewScreenService(eval, port, port), nil, port)
	router := gin.New()
	router.POST("/formulas/screen", h.Screen)
	for _, tc := range []struct {
		formula  string
		status   int
		contains string
	}{
		{"CLOSE > MA(CLOSE,)", 400, want},
		{"CLOSE > MA(CLOSE,5)", 200, "600519"},
	} {
		body := `{"formula":"` + tc.formula + `","formula_profile":"tdx_daily_v1","data_version":"v1","as_of_date":"2025-01-11"}`
		w := executeRequest(router, "POST", "/formulas/screen", body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.contains) {
			t.Errorf("screen %s: got %d %s", tc.formula, w.Code, w.Body.String())
		}
	}
}
