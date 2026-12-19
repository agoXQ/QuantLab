package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	cache "github.com/agoXQ/QuantLab/app/formula/infrastructure/cache"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	mem "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/memory"
	pg "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/postgres"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	httpHandler "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestFormulaProfileLongCrossDefaultAndCacheIdentity(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(f.NewCachedService(newService(), cache.NewMemory(time.Hour), time.Hour))
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), []float64{8, 9, 9, 11, 12, 13})
	for i := range bars {
		bars[i].Open = 10
	}
	port.SetBars("S", bars)
	router := gin.New()
	httpHandler.NewHandlerWithEvaluator(compiler, evaluator, port).RegisterRoutes(router.Group("/api/v1/formula"))
	expression := "LONGCROSS(C,O,2)"
	for _, tc := range []struct {
		profile, date string
		selected      bool
	}{
		{"tdx_daily_v1", "2026-12-04", true},
		{"", "2026-12-04", true},
		{"tdx_daily_v1", "2026-12-06", false},
	} {
		body, _ := json.Marshal(map[string]any{
			"formula": expression, "formula_profile": tc.profile,
			"universe": []string{"S"}, "as_of_date": tc.date, "lookback_bars": 5,
		})
		w := executeRequest(router, "POST", "/api/v1/formula/evaluate", string(body))
		var result struct {
			Hash      string   `json:"formula_hash"`
			Profile   string   `json:"formula_profile"`
			Selection []string `json:"selection"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || (len(result.Selection) == 1) != tc.selected {
			t.Fatalf("%s on %s want selected=%t: %d %s", tc.profile, tc.date, tc.selected, w.Code, w.Body.String())
		}
		if result.Profile != "tdx_daily_v1" || result.Hash != compiler.FormulaHash(expression) {
			t.Fatalf("unexpected TDX response: %+v", result)
		}
	}
	for _, tc := range []struct {
		expression, profile string
		status              int
	}{
		{"LONGCROSS(C,10,2)", "tdx_daily_v1", 200},
		{"LONGCROSS(C,10,2)", "quantlab_v1", 400},
	} {
		body, _ := json.Marshal(map[string]any{
			"formula": tc.expression, "formula_profile": tc.profile,
			"universe": []string{"S"}, "as_of_date": "2026-12-04", "lookback_bars": 5,
		})
		result := executeRequest(router, "POST", "/api/v1/formula/evaluate", string(body))
		if result.Code != tc.status || (tc.status == 200 && !strings.Contains(result.Body.String(), `"selection":["S"]`) || tc.status == 400 && !strings.Contains(result.Body.String(), `"reason":"FORMULA_PROFILE_RETIRED"`)) {
			t.Fatalf("%s %s: %d %s", tc.profile, tc.expression, result.Code, result.Body.String())
		}
	}

	w := executeRequest(router, "POST", "/api/v1/formula/evaluate", `{"formula":"C","formula_profile":"typo","universe":["S"]}`)
	if w.Code != 400 {
		t.Fatalf("unknown profile accepted: %d %s", w.Code, w.Body.String())
	}
}

func TestSavedFormulaProfileSurvivesAnUpdateFromAnOlderClient(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	exerciseSavedProfile(t, f.NewLibraryService(mem.NewRepository(), nil), compiler)
}

func TestPostgres_SavedFormulaProfile(t *testing.T) {
	dsn := os.Getenv("FORMULA_TEST_DSN")
	if dsn == "" {
		t.Skip("FORMULA_TEST_DSN is unset")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := pg.EnsureSchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	exerciseSavedProfile(t, f.NewLibraryService(pg.NewRepository(db), nil), f.WithOHLCVCapabilities(newService()))
}

func exerciseSavedProfile(t *testing.T, library f.LibraryService, compiler f.Service) {
	t.Helper()
	library = f.WithOHLCVLibrary(library, compiler)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Request.Header.Set("X-User-Id", "42") })
	httpHandler.NewHandlerWithScreen(compiler, nil, nil, library, nil).RegisterRoutes(router.Group("/api/v1/formula"))
	initial := executeRequest(router, "POST", "/api/v1/formula/library", `{"name":"测试","rule_type":"stock_select","expression":"LONGCROSS(C,O,2)","formula_profile":"tdx_daily_v1"}`)
	if initial.Code != 201 {
		t.Fatalf("create failed: %d %s", initial.Code, initial.Body.String())
	}
	var item struct {
		Formula struct {
			ID      int64  `json:"id"`
			Profile string `json:"formula_profile"`
		} `json:"formula"`
	}
	if err := json.Unmarshal(initial.Body.Bytes(), &item); err != nil || item.Formula.Profile != "tdx_daily_v1" {
		t.Fatalf("profile was not saved: %s (%v)", initial.Body.String(), err)
	}
	path := fmt.Sprintf("/api/v1/formula/library/%d", item.Formula.ID)
	updated := executeRequest(router, "PUT", path, `{"name":"新标题","rule_type":"stock_select","expression":"LONGCROSS(C,O,2)"}`)
	if updated.Code != 200 {
		t.Fatalf("update failed: %d %s", updated.Code, updated.Body.String())
	}
	item.Formula.Profile = ""
	if err := json.Unmarshal(updated.Body.Bytes(), &item); err != nil || item.Formula.Profile != "tdx_daily_v1" {
		t.Fatalf("omitted profile changed the existing formula: %s (%v)", updated.Body.String(), err)
	}
	for _, req := range []struct{ method, path string }{
		{"GET", path},
		{"POST", path + "/publish"},
		{"GET", "/api/v1/formula/library"},
	} {
		w := executeRequest(router, req.method, req.path, "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "tdx_daily_v1") {
			t.Fatalf("%s %s lost profile: %d %s", req.method, req.path, w.Code, w.Body.String())
		}
	}
}

type profileCalendar struct{ *data.InMemory }

func (profileCalendar) ScreenTradingDate(context.Context, string, bool) (string, error) {
	return "2026-12-04", nil
}

func TestFormulaProfilePublicContract(t *testing.T) {
	compiler := f.WithDailyFieldsCapabilities(f.NewCachedService(newService(), cache.NewMemory(time.Hour), time.Hour))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), []float64{8, 9, 9, 11})
	for i := range bars {
		bars[i].Open = 10
	}
	port.SetBars("S", bars)
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	screener := f.NewScreenService(evaluator, profileSecuritySource{}, port)
	router := gin.New()
	httpHandler.NewHandlerWithScreen(compiler, evaluator, screener, nil, profileCalendar{port}).RegisterRoutes(router.Group("/api/v1/formula"))
	w := executeRequest(router, "GET", "/api/v1/formula/functions", "")
	var catalogue struct {
		Profile   string            `json:"formula_profile"`
		Functions []json.RawMessage `json:"functions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &catalogue); err != nil || w.Code != 200 || catalogue.Profile != "tdx_daily_v1" || len(catalogue.Functions) != 159+9 {
		t.Fatalf("unexpected default catalogue: status %d, count %d, profile %q (%v)", w.Code, len(catalogue.Functions), catalogue.Profile, err)
	}
	w = executeRequest(router, "GET", "/api/v1/formula/functions?formula_profile=quantlab_v1", "")
	if w.Code != 400 || !strings.Contains(w.Body.String(), `"reason":"FORMULA_PROFILE_RETIRED"`) {
		t.Fatalf("unexpected retired catalogue response: %d %s", w.Code, w.Body.String())
	}
	w = executeRequest(router, "GET", "/api/v1/formula/functions/LONGCROSS?formula_profile=tdx_daily_v1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "tdx_daily_v1") || !strings.Contains(w.Body.String(), "上穿") {
		t.Fatalf("expected TDX function contract: %d %s", w.Code, w.Body.String())
	}
	w = executeRequest(router, "POST", "/api/v1/formula/validate", `{"formula":"C","formula_profile":"typo"}`)
	if w.Code != 400 {
		t.Fatalf("unknown profile accepted: %d %s", w.Code, w.Body.String())
	}
	for _, expr := range []string{"DYNAINFO(7)>0", "REFX(C,1)>0", "TF(\"5m\",C)>0"} {
		body, _ := json.Marshal(map[string]string{"formula": expr, "formula_profile": "tdx_daily_v1"})
		w = executeRequest(router, "POST", "/api/v1/formula/validate", string(body))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"valid":false`) {
			t.Fatalf("%s unexpectedly accepted: %d %s", expr, w.Code, w.Body.String())
		}
	}
	for _, path := range []string{"validate", "compile", "ast", "explain", "screen"} {
		w = executeRequest(router, "POST", "/api/v1/formula/"+path, `{"formula":"LONGCROSS(C,O,2)","formula_profile":"tdx_daily_v1","as_of_date":"2026-12-04","lookback_bars":5}`)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"formula_profile":"tdx_daily_v1"`) {
			t.Fatalf("%s lost profile: %d %s", path, w.Code, w.Body.String())
		}
		if path == "explain" && !strings.Contains(w.Body.String(), "上穿") {
			t.Fatalf("cached explain lost its function metadata: %s", w.Body.String())
		}
		if path == "screen" && !strings.Contains(w.Body.String(), `"stock_code":"S"`) {
			t.Fatalf("screen did not apply selected profile: %s", w.Body.String())
		}
	}
	w = executeRequest(router, "GET", "/api/v1/formula/functions/FINANCE?formula_profile=tdx_daily_v1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"data_dependencies":["stock_daily_metric"]`) {
		t.Fatalf("function dependencies missing: %d %s", w.Code, w.Body.String())
	}

}

type profileSecuritySource struct{}

func (profileSecuritySource) GetSecurity(_ context.Context, code string) (*security.Security, error) {
	return &security.Security{StockCode: code}, nil
}
func (profileSecuritySource) ListSecurities(context.Context, security.ListQuery) ([]*security.Security, string, error) {
	return []*security.Security{{StockCode: "S", AssetType: valueobject.AssetTypeStock, Status: valueobject.StatusListed}}, "", nil
}
func (profileSecuritySource) LatestDataVersion(context.Context) (string, error) { return "v1", nil }

func TestFormulaProfileRejectsFutureCallsWithDiagnostic(t *testing.T) {
	compiler := f.WithDailyFieldsCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	router := gin.New()
	httpHandler.NewHandlerWithEvaluator(compiler, evaluator, data.NewInMemory()).RegisterRoutes(router.Group("/api/v1/formula"))
	for _, profile := range []string{"", "tdx_daily_v1"} {
		for _, expr := range []string{"refx(C,1)", "BACKSET(C>O,2)", "BARSNEXT(C>O)"} {
			body, _ := json.Marshal(map[string]any{"formula": expr, "formula_profile": profile, "universe": []string{"S"}})
			for _, entry := range []string{"validate", "compile", "evaluate"} {
				w := executeRequest(router, "POST", "/api/v1/formula/"+entry, string(body))
				if entry == "evaluate" {
					if w.Code != 400 || !strings.Contains(w.Body.String(), "[1006]") || !strings.Contains(w.Body.String(), "前视") {
						t.Errorf("%s %s %s: %d %s", profile, entry, expr, w.Code, w.Body.String())
					}
				} else if w.Code != 200 || !strings.Contains(w.Body.String(), `"valid":false`) ||
					!strings.Contains(w.Body.String(), `"error_code":1006`) || !strings.Contains(w.Body.String(), "前视") {
					t.Errorf("%s %s %s: %d %s", profile, entry, expr, w.Code, w.Body.String())
				}
			}
		}
	}
}
