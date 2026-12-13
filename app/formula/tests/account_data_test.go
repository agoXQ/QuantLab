package tests

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	backteststrategy "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	formulahttp "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	"github.com/gin-gonic/gin"

	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

func TestTDXAccountFunctionsCatalog(t *testing.T) {
	engine := formula.WithDailyFieldsCapabilities(newService())
	ctx, _ := formulaprofile.With(context.Background(), "tdx_daily_v1")
	for _, name := range []string{"ZHBLOCK", "ZDBLOCK", "ZHBLOCKNUM", "ZDBLOCKNUM", "TOKENWORD"} {
		for _, tc := range []struct {
			ctx   context.Context
			expr  string
			valid bool
		}{
			{ctx, name, true}, {ctx, name + "()", true},
			{ctx, name + "(1)", false}, {context.Background(), name + "()", false},
		} {
			got, err := engine.Compile(tc.ctx, tc.expr)
			if err != nil || got == nil || got.Valid != tc.valid {
				t.Errorf("%s valid=%t: %+v (%v)", tc.expr, tc.valid, got, err)
			}
		}
	}
}

type accountTestPort struct {
	*dataport.InMemory
	domainEval.AccountDataPort
	domainEval.AccountCodePort
}

func TestPostgres_TDXAccountSnapshotAndAccess(t *testing.T) {
	dsn := os.Getenv("ACCOUNT_FORMULA_TEST_DSN")
	if dsn == "" {
		t.Skip("set ACCOUNT_FORMULA_TEST_DSN to a disposable database")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := accountstore.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := postgres.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}

	store := accountstore.Store{DB: db}
	owner := time.Now().UnixNano()
	other := owner + 1
	defer func() {
		for _, statement := range []string{
			"DELETE FROM market_account_formula_snapshot WHERE owner_id IN ($1,$2)",
			"DELETE FROM market_account_formula_access WHERE owner_id IN ($1,$2)",
		} {
			if _, err := db.Exec(statement, owner, other); err != nil {
				t.Error(err)
			}
		}
	}()
	first := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	second, third := first.AddDate(0, 0, 1), first.AddDate(0, 0, 2)
	code, twin := "600001.SH", "600001.SZ"
	sec := postgres.NewSecurityRepository(db)
	if err := sec.BulkUpsert(ctx, []*security.Security{{
		StockCode: "600001", StockName: "沪市样本", Exchange: "SSE", Market: valueobject.MarketCN,
		AssetType: valueobject.AssetTypeStock, ListingDate: first, Status: valueobject.StatusListed,
	}}); err != nil {
		t.Fatal(err)
	}
	repository, err := dataport.NewRepository(dataport.RepositoryConfig{
		Bars: postgres.NewMarketBarRepository(db), Factors: postgres.NewFactorRepository(db),
		DailyFieldsDB: db, Securities: sec,
	})
	if err != nil {
		t.Fatal(err)
	}
	port := &accountTestPort{InMemory: dataport.NewInMemory(), AccountDataPort: repository, AccountCodePort: repository}
	port.SetBars(code, mkBars(first, []float64{10, 20, 30}))
	port.SetBars(twin, mkBars(first, []float64{40, 50, 60}))
	port.SetBars("600001", mkBars(first, []float64{10, 20, 30}))
	svc, formulas := newCrossService(t)
	public := saveIndicator(t, formulas, owner, "公开标识", "信号:STRCMP(TOKENWORD,'甲')", true, first)
	saveIndicator(t, formulas, owner, "收盘样本", "数值:C", true, first)

	req := formula.EvaluateRequest{OwnerID: owner, FormulaProfile: "tdx_daily_v1",
		DataPort: port, Universe: []string{code}, AsOfDate: third, RuntimeCache: make(map[string]any)}
	eval := func(base formula.EvaluateRequest, expression string) *formula.EvaluateResult {
		t.Helper()
		base.Formula = expression
		got, err := svc.Evaluate(ctx, base)
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		return got
	}
	checkString := func(base formula.EvaluateRequest, expression, want string, known bool) *formula.EvaluateResult {
		t.Helper()
		got := eval(base, expression)
		if payload := got.Result.StringValues; payload == nil || len(payload.Values) != 1 ||
			payload.Values[0].Valid != known || payload.Values[0].Text != want ||
			(len(got.Result.HistoryInsufficient) == 0) != known {
			t.Fatalf("%s: got %+v, want %q / known %t", expression, got.Result.StringValues, want, known)
		}
		return got
	}
	checkNumber := func(base formula.EvaluateRequest, expression string, want float64) {
		t.Helper()
		got := eval(base, expression)
		if payload := got.Result.Values; payload == nil || len(payload.Values) != 1 || payload.Values[0] != want {
			t.Fatalf("%s: got %+v, want %g", expression, got.Result.Values, want)
		}
	}
	if got := checkString(req, "TOKENWORD", "", false); got.AccountSnapshotID != "0" {
		t.Fatalf("uninitialized snapshot: %q", got.AccountSnapshotID)
	}
	put := func(id int64, at time.Time, data accountdata.Data) string {
		t.Helper()
		rev, err := store.Replace(ctx, id, data)
		if err != nil {
			t.Fatal(err)
		}
		// Move the disposable fixture to a known time without introducing a production backdate API.
		if _, err := db.ExecContext(ctx, `UPDATE market_account_formula_snapshot SET visible_at=$1 WHERE owner_id=$2 AND revision=$3`, at, id, rev); err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(rev, 10)
	}
	idA := put(owner, second.Add(6*time.Hour), accountdata.Data{
		Portfolios: map[string][]string{"B组合": {code}, "A组合": {code}},
		Blocks:     map[string][]string{"观察": {code}, "空板块": {}},
		Markers:    map[string]string{code: "甲"},
	})
	idB := put(other, second, accountdata.Data{
		Blocks: map[string][]string{"观察": {twin}}, Markers: map[string]string{code: "乙"},
	})
	checkString(req, "ZHBLOCK", "A组合,B组合", true)
	checkString(req, "ZDBLOCK", "观察", true)
	checkNumber(req, "ZHBLOCKNUM", 2)
	checkNumber(req, "ZDBLOCKNUM", 1)
	checkNumber(req, "BLOCKSETNUM('MY.空板块')", 0)
	checkNumber(req, "BLOCKSETNUM('MY.观察')", 1)
	checkNumber(req, "IFN(INBLOCK('MY.观察'),1,0)", 0)
	checkNumber(req, "INSUM('MY.观察','收盘样本',1,0)", 30)
	foreign := req
	foreign.OwnerID = other
	checkString(foreign, "TOKENWORD", "乙", true)
	checkNumber(foreign, "INSUM('MY.观察','收盘样本',1,0)", 60)
	checkNumber(req, "CALCSTOCKINDEX('SH600001','公开标识',1)", 1)
	checkNumber(foreign, "CALCSTOCKINDEX('SH600001','公开标识',1)", 0)
	checkNumber(req, "STRLEN(TOKENWORD)", 2)

	history := req
	history.AsOfDate = second.Add(5 * time.Hour)
	checkString(history, "TOKENWORD", "", false)
	history.AsOfDate = first
	checkString(history, "TOKENWORD", "", false)
	checkString(req, "REF(TOKENWORD,1)", "甲", true)

	unmarked := req
	unmarked.Universe = []string{twin}
	checkString(unmarked, "TOKENWORD", "", true)
	checkString(unmarked, "ZHBLOCK", "", true)
	checkNumber(unmarked, "ZHBLOCKNUM", 0)
	checkNumber(unmarked, "ZDBLOCKNUM", 0)
	bare := req
	bare.Universe = []string{"600001"}
	checkString(bare, "TOKENWORD", "甲", true)

	checkDenied := func(base formula.EvaluateRequest, expression string) {
		t.Helper()
		base.Formula = expression
		if _, err := svc.Evaluate(ctx, base); !errors.Is(err, accountdata.ErrAccess) {
			t.Fatalf("%s: want access error, got %v", expression, err)
		}
	}
	wrong := foreign
	wrong.AccountSnapshotID = idA
	checkDenied(wrong, "TOKENWORD")
	anon := req
	anon.OwnerID = 0
	checkDenied(anon, "CALCSTOCKINDEX('SH600001','公开标识',1)")
	checkString(anon, "IFC(1,'普通分支',TOKENWORD)", "普通分支", true)

	pinned := req
	pinned.AccountSnapshotID = idA
	idLatest := put(owner, third.Add(4*time.Hour), accountdata.Data{Markers: map[string]string{code: "更新"}})
	if got := checkString(req, "TOKENWORD", "更新", true); got.AccountSnapshotID != idLatest {
		t.Fatalf("unexpected latest version: %q", got.AccountSnapshotID)
	}
	checkString(pinned, "TOKENWORD", "甲", true)
	checkNumber(req, "STRLEN(TOKENWORD)", 4)
	checkNumber(pinned, "STRLEN(TOKENWORD)", 2)

	screen := formula.NewScreenService(svc, repository, port)
	screened, err := screen.Screen(ctx, formula.ScreenRequest{
		OwnerID: owner, FormulaProfile: "tdx_daily_v1", AccountSnapshotID: idA,
		Formula: "STRCMP(TOKENWORD,'甲')", AsOfDate: third, DataVersion: "fixture",
		UniverseFilter: formula.UniverseFilter{StockCodes: []string{"600001"}},
	})
	if err != nil || screened.AccountSnapshotID != idA || len(screened.Items) != 1 ||
		!screened.Items[0].Selected || !strings.HasPrefix(screened.Items[0].StockCode, "600001") {
		t.Fatalf("fixed screen: %+v (%v)", screened, err)
	}

	executor := backteststrategy.NewFormulaExecutor(svc, port)
	bars := map[string][]dommarket.Bar{code: {{TradeDate: first, Close: 10}, {TradeDate: second, Close: 20}, {TradeDate: third, Close: 30}}}
	replay := domexec.Request{OwnerID: owner, FormulaProfile: "tdx_daily_v1", AccountSnapshotID: idA,
		Formula: "STRCMP(TOKENWORD,'甲')", Universe: []string{code}, AsOfDate: third, Bars: bars, LookbackBars: 3}
	if got, err := executor.Execute(ctx, replay); err != nil || len(got.Signals) != 1 {
		t.Fatalf("pinned replay: %+v (%v)", got, err)
	}

	if err := store.Revoke(ctx, owner); err != nil {
		t.Fatal(err)
	}
	checkDenied(pinned, "STRLEN(TOKENWORD)")
	checkDenied(req, "CALCSTOCKINDEX('SH600001','公开标识',1)")
	checkDenied(req, "INSUM('MY.观察','收盘样本',1,0)")
	if _, err := executor.Execute(ctx, replay); !errors.Is(err, accountdata.ErrAccess) {
		t.Fatalf("fixed replay after revocation: %v", err)
	}
	foreign.AccountSnapshotID = idB
	checkString(foreign, "TOKENWORD", "乙", true)
	checkNumber(foreign, "CALCSTOCKINDEX('SH600001','公开标识',1)", 0)
	public.Visibility = library.VisibilityPrivate
	public.UpdatedAt = third
	if err := formulas.Update(ctx, public); err != nil {
		t.Fatal(err)
	}
	foreign.IndicatorRevisionAt = second
	foreign.Formula = "CALCSTOCKINDEX('SH600001','公开标识',1)"
	if _, err := svc.Evaluate(ctx, foreign); err == nil || !strings.Contains(err.Error(), "不可用") {
		t.Fatalf("withdrawn public formula via old revision: %v", err)
	}

	router := gin.New()
	engine := formula.WithDailyFieldsCapabilities(newService())
	formulahttp.NewHandlerWithEvaluator(engine, svc, port).RegisterRoutes(router.Group("/formula"))
	httpResult := executeRequest(router, "POST", "/formula/evaluate", `{"formula":"TOKENWORD","formula_profile":"tdx_daily_v1","universe":["600001.SH"]}`)
	if httpResult.Code != 403 {
		t.Fatalf("anonymous HTTP account access: %d %s", httpResult.Code, httpResult.Body)
	}

	put(owner, third.Add(5*time.Hour), accountdata.Data{})
	checkDenied(pinned, "TOKENWORD")
	checkString(req, "TOKENWORD", "", true)
	checkString(history, "TOKENWORD", "", false)
}
