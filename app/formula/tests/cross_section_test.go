package tests

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	domainVar "github.com/agoXQ/QuantLab/app/formula/domain/variable"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/library/memory"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

func TestTDXCrossSectionCatalog(t *testing.T) {
	engine := formula.WithDailyFieldsCapabilities(newService())
	ctx, _ := formulaprofile.With(context.Background(), "tdx_daily_v1")
	for _, expr := range []string{
		"CALCSTOCKINDEX('SH600000','样本',2)", "HORCALC(HYBLOCK,103,2,0)",
		"INSORT('GN.样本','样本',1,0)", "INSUM('GN.样本','样本',1,5)",
	} {
		result, err := engine.Compile(ctx, expr)
		if err != nil || result == nil || !result.Valid {
			t.Errorf("%s should compile in the daily profile: %+v (%v)", expr, result, err)
		}
		result, err = engine.Compile(context.Background(), expr)
		if err != nil || result == nil || result.Valid {
			t.Errorf("%s must stay outside the legacy catalogue: %+v (%v)", expr, result, err)
		}
	}
	for _, expr := range []string{"CALCSTOCKINDEX('SH600000','样本',0)", "INSUM('样本','样本',1,6)",
		"INSORT('样本','样本',1,3)", "HORCALC('样本',107,1,2)", "CALCSTOCKINDEX('SH600000',STKNAME,1)"} {
		result, err := engine.Compile(ctx, expr)
		if err != nil || result == nil || result.Valid {
			t.Errorf("%s should reject its unsupported arguments: %+v (%v)", expr, result, err)
		}
	}
}

type testIndicators struct {
	source  library.IndicatorSource
	lookups map[string]int
}

func (l testIndicators) FindIndicator(ctx context.Context, owner int64, name string, at time.Time) (*library.SavedFormula, error) {
	l.lookups[name]++
	return l.source.FindIndicator(ctx, owner, name, at)
}

type crossTestPort struct {
	*dataport.InMemory
	boards                           map[string]*domainEval.BlockDay
	weights                          map[domainEval.CrossFieldPoint]map[string]float64
	barCalls, boardCalls, fieldCalls int
	started                          chan struct{}
}

func (p *crossTestPort) LoadBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	p.barCalls++
	return p.InMemory.LoadBars(ctx, req)
}

func (p *crossTestPort) LoadBlockDays(ctx context.Context, asOf time.Time, req domainEval.BlockQuery) (map[time.Time]*domainEval.BlockDay, error) {
	p.boardCalls++
	if p.started != nil {
		close(p.started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	out := make(map[time.Time]*domainEval.BlockDay)
	for _, day := range req.Days {
		if day.IsZero() {
			out[day] = p.boards[asOf.Format(time.DateOnly)]
		} else {
			out[day] = p.boards[day.Format(time.DateOnly)]
		}
	}
	return out, nil
}

func (p *crossTestPort) LoadCrossFields(ctx context.Context, _ time.Time, requested []domainEval.CrossFieldPoint, _ []string) (map[domainEval.CrossFieldPoint]map[string]float64, error) {
	p.fieldCalls++
	out := make(map[domainEval.CrossFieldPoint]map[string]float64)
	for _, key := range requested {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[key] = p.weights[key]
	}
	return out, nil
}

func newCrossService(t *testing.T) (formula.EvaluatorService, *memory.Repository) {
	t.Helper()
	engine := formula.WithDailyFieldsCapabilities(newService())
	repo := memory.NewRepository()
	return formula.NewEvaluatorServiceWithIndicators(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()), repo), repo
}

func saveIndicator(t *testing.T, repo library.Repository, owner int64, name, expr string, pub bool, at time.Time) *library.SavedFormula {
	t.Helper()
	visibility := library.VisibilityPrivate
	if pub {
		visibility = library.VisibilityPublic
	}
	f := &library.SavedFormula{OwnerID: owner, Name: name, Expression: expr, Visibility: visibility, RuleType: "stock_select",
		FormulaProfile: "tdx_daily_v1", CreatedAt: at, UpdatedAt: at}
	if err := repo.Create(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTDXCrossSectionAlignmentAndDeduplication(t *testing.T) {
	ctx := context.Background()
	first := time.Date(2025, 6, 2, 0, 0, 0, 0, time.UTC)
	second, third := first.AddDate(0, 0, 1), first.AddDate(0, 0, 2)
	a, b, c, d := "000001.SZ", "600001.SH", "600002.SH", "920001.BJ"
	engine := formula.WithDailyFieldsCapabilities(newService())
	repo := memory.NewRepository()
	source := testIndicators{source: repo, lookups: make(map[string]int)}
	svc := formula.NewEvaluatorServiceWithIndicators(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()), source)
	saveIndicator(t, repo, 71, "多线", "保留:=C*10; 第一:C; 第二:C*2", false, first)
	saveIndicator(t, repo, 71, "外层", "CALCSTOCKINDEX('SH600001','多线',1)+1", false, first)
	port := &crossTestPort{InMemory: dataport.NewInMemory(), boards: make(map[string]*domainEval.BlockDay), weights: make(map[domainEval.CrossFieldPoint]map[string]float64)}
	port.SetBars(a, mkBars(first, []float64{10, 20, 30}))
	barsB := mkBars(first, []float64{12, 99, 35})
	barsB[0].Timestamp = first.Add(-7 * time.Hour) // UTC previous date, same Shanghai trade date.
	port.SetBars(b, []series.Bar{barsB[0], barsB[2]})
	port.SetBars(c, mkBars(first, []float64{12, 20, 30}))
	port.SetBars(d, mkBars(first, []float64{40, 24, 20}))
	addBoard := func(day time.Time, codes ...string) {
		members := make(map[string]bool)
		for _, code := range codes {
			members[code] = true
		}
		port.boards[day.Format(time.DateOnly)] = &domainEval.BlockDay{Blocks: map[string]domainEval.BlockMembership{
			"880001.TDX": {Name: "样本", Kind: "概念板块", Count: len(codes), Complete: true, Matching: members},
		}}
	}
	addBoard(first, a, b, c)
	addBoard(second, a, b, c)
	addBoard(third, a, c, d)
	port.weights[domainEval.CrossFieldPoint{Code: a, Date: third.Format(time.DateOnly)}] = map[string]float64{domainVar.DailyTotalShares: 2}
	port.weights[domainEval.CrossFieldPoint{Code: d, Date: third.Format(time.DateOnly)}] = map[string]float64{domainVar.DailyTotalShares: 1}
	req := formula.EvaluateRequest{OwnerID: 71, FormulaProfile: "tdx_daily_v1", Universe: []string{a}, AsOfDate: third, LookbackBars: 8, DataPort: port}
	eval := func(expr string, day time.Time, want float64, missing bool) {
		t.Helper()
		input := req
		input.Formula, input.AsOfDate = expr, day
		got, err := svc.Evaluate(ctx, input)
		if err != nil || got == nil || got.Result.Values == nil || len(got.Result.Values.Values) != 1 {
			t.Fatalf("%s returned %+v, %v", expr, got, err)
		}
		n := got.Result.Values.Values[0]
		if !(math.IsNaN(n) && math.IsNaN(want)) && math.Abs(n-want) > 1e-9 || math.IsNaN(n) != math.IsNaN(want) {
			t.Errorf("%s on %s = %v, want %v", expr, day, n, want)
		}
		found := len(got.Result.HistoryInsufficient) > 0
		if found != missing {
			t.Errorf("%s coverage diagnostic=%t, want %t", expr, found, missing)
		}
	}
	eval("CALCSTOCKINDEX('SH600001','多线',2)", second, math.NaN(), true)
	eval("REF(CALCSTOCKINDEX('600001.SH','多线',2),1)", third, math.NaN(), true)
	eval("REF(CALCSTOCKINDEX('600001.SH','多线',2),2)", third, 24, false)
	eval("CALCSTOCKINDEX('SH600001','外层',1)", third, 36, false)
	eval("INSORT('GN.样本','多线',1,0)", third, 1, false)
	eval("INSORT('GN.样本','多线',1,1)", third, 2, false)
	eval("INSUM('样本','多线',1,0)", second, 40, true)
	eval("INSUM('样本','多线',1,0)", third, 80, false)
	eval("INSUM('样本','多线',1,1)", third, 80.0/3, false)
	eval("INSUM('样本','多线',1,2)", third, 30, false)
	eval("INSUM('样本','多线',1,3)", third, 20, false)
	eval("INSUM('样本','多线',1,4)", third, 1, false)
	eval("INSUM('样本','多线',1,5)", third, 3, false)
	eval("HORCALC('样本',103,0,2)", third, 80, false)
	eval("HORCALC('样本',103,1,2)", third, 1, false)
	eval("HORCALC('样本',103,2,0)", third, 80.0/3, true)
	eval("HORCALC('样本',103,2,2)", third, 80.0/3, false)
	clear(source.lookups)
	port.barCalls, port.boardCalls, port.fieldCalls = 0, 0, 0
	eval("ABS(INSUM('样本','多线',1,0)+INSUM('样本','多线',1,1)+CALCSTOCKINDEX('SH600001','多线',1)+CALCSTOCKINDEX('600001.SH','多线',2))", third, 80+80.0/3+35+70, false)
	if source.lookups["多线"] != 1 || port.barCalls != 2 || port.boardCalls != 1 || port.fieldCalls != 0 {
		t.Fatalf("duplicate dependency load: indicators=%v quotes=%d boards=%d fields=%d", source.lookups, port.barCalls, port.boardCalls, port.fieldCalls)
	}
	order := req
	order.Universe = []string{d, c, a}
	order.Formula = "INSORT('GN.样本','多线',1,0)"
	sorted, err := svc.Evaluate(ctx, order)
	if err != nil || sorted == nil || sorted.Result.Values == nil ||
		!reflect.DeepEqual(sorted.Result.Values.StockCodes, order.Universe) ||
		!reflect.DeepEqual(sorted.Result.Values.Values, []float64{3, 2, 1}) {
		t.Fatalf("ranking should retain request output order and a stable ordinal for ties: %+v (%v)", sorted, err)
	}

}

func TestTDXCrossSectionCyclesAndCancellation(t *testing.T) {
	svc, repo := newCrossService(t)
	at := time.Date(2025, 6, 2, 0, 0, 0, 0, time.UTC)
	saveIndicator(t, repo, 71, "甲", "CALCSTOCKINDEX('SH600001','乙',1)", false, at)
	saveIndicator(t, repo, 71, "乙", "INSUM('样本','甲',1,0)", false, at)
	saveIndicator(t, repo, 72, "私有", "C", false, at)
	saveIndicator(t, repo, 72, "公开", "CALCSTOCKINDEX('SH600001','私有',1)", true, at)
	port := &crossTestPort{InMemory: dataport.NewInMemory(), started: make(chan struct{})}
	req := formula.EvaluateRequest{OwnerID: 71, FormulaProfile: "tdx_daily_v1", Universe: []string{"000001.SZ"}, AsOfDate: at, DataPort: port}
	for _, tc := range []struct{ expr, want string }{
		{"CALCSTOCKINDEX('600001.SH','甲',1)", "甲 → 乙 → 甲"},
		{"CALCSTOCKINDEX('600001.SH','公开',1)", "私有 不存在或不可用"},
		{"CALCSTOCKINDEX('600001.SH','公开',9)", "输出序号"},
	} {
		req.Formula = tc.expr
		_, err := svc.Evaluate(context.Background(), req)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %s", tc.expr, err, tc.want)
		}
	}
	if port.barCalls != 0 || port.boardCalls != 0 {
		t.Fatal("invalid graph should fail before market I/O")
	}

	req.Formula = "HORCALC('样本',103,0,2)"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := svc.Evaluate(ctx, req); done <- err }()
	select {
	case <-port.started:
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("no board dependency request")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled with %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled evaluation did not finish")
	}
}
