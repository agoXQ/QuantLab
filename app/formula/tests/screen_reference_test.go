package tests

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	api "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/gin-gonic/gin"
)

type referencePort struct {
	*data.InMemory
	f.SecuritySource
	calls int
	refs  map[string]map[string]float64
}

func (p *referencePort) ListSecurities(context.Context, security.ListQuery) ([]*security.Security, string, error) {
	return []*security.Security{{StockCode: "600519", Exchange: "SSE", Status: valueobject.StatusListed, AssetType: valueobject.AssetTypeStock}}, "", nil
}
func (p *referencePort) LatestDailySnapshot(context.Context) (string, error) { return "45", nil }
func (p *referencePort) LoadScreenReferences(_ context.Context, _ time.Time, keys, dates []string) (map[string]map[string]float64, error) {
	p.calls++
	out := map[string]map[string]float64{}
	for _, k := range keys {
		out[k] = p.refs[k]
	}
	return out, nil
}

// Use the same synthetic sessions as the reference series.
func (*referencePort) ScreenTradingDate(context.Context, string, bool) (string, error) {
	return "2025-01-11", nil
}
func TestScreenReferenceHTTP(t *testing.T) {
	compiler := f.WithDailyFieldsCapabilities(newService())
	eval := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	p := &referencePort{InMemory: data.NewInMemory(), refs: map[string]map[string]float64{}}
	bars := mkBars(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), []float64{100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110})
	p.SetBars("600519", bars)
	const ix = "index:000300.SH"
	for key, price := range map[string]float64{ix: 100, "index:000001.SH": 3000, "equity:000001.SZ": 12} {
		p.refs[key] = map[string]float64{}
		for _, b := range bars {
			p.refs[key][b.Timestamp.Format(time.DateOnly)] = price
		}
	}
	p.refs[ix]["2025-01-11"] = 104
	h := api.NewHandlerWithScreen(compiler, eval, f.NewScreenService(eval, p, p), nil, p)
	r := gin.New()
	r.POST("/formulas/screen", h.Screen)
	run := func(formula string, want bool) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"formula": formula, "formula_profile": "tdx_daily_v1", "data_version": "v1", "as_of_date": "2025-01-11"})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/formulas/screen", strings.NewReader(string(body))))
		if want && (w.Code != 200 || !strings.Contains(w.Body.String(), "600519") || p.calls > 0 && !strings.Contains(w.Body.String(), `"daily_snapshot_id":"45"`)) || !want && w.Code == 200 {
			t.Errorf("%s: %d %s", formula, w.Code, w.Body.String())
		}
	}
	run("CLOSE>0", true)
	if p.calls != 0 {
		t.Fatal("ordinary selection queried references")
	}
	const relative = "CLOSE/REF(CLOSE,10)-INDEX_CLOSE('000300')/REF(INDEX_CLOSE('000300'),10)>0.05"
	run(relative, true)
	run("INDEX_CLOSE('000001')>SECURITY('000001.SZ',CLOSE)", true)
	run("SECURITY('000001',CLOSE)>0", false)
	delete(p.refs[ix], "2025-01-10")
	run(relative, false)
	if p.calls != 3 {
		t.Errorf("reference batches %d", p.calls)
	}
}
