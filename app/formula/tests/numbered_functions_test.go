package tests

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/domain/variable"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	infraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

func TestNumberedFunctionCapabilities(t *testing.T) {
	ctx := context.Background()
	public := formula.WithDailyFieldsCapabilities(newService())
	for _, input := range []string{
		"FINANCE(33)", "FINANCE(1.5)", "FINANCE(C)", "FINANCE(1+0)",
		"FINANCE()", "DYNAINFO(7)", "DYNAINFO(88)", "DYNAINFO(26,27)",
		"FALSE AND DYNAINFO(7) > 0",
	} {
		result, err := public.Validate(ctx, input)
		if err != nil || result.Valid || len(result.Errors) == 0 {
			t.Fatalf("%s should be rejected: %+v %v", input, result, err)
		}
		compiled, err := public.Compile(ctx, input)
		if err != nil || compiled.Valid {
			t.Fatalf("%s should not compile: %+v %v", input, compiled, err)
		}
	}

	priceOnly := formula.WithOHLCVCapabilities(newService())
	for _, input := range []string{"FINANCE(1)", "DYNAINFO(26)", "DYNAINFO(27)"} {
		result, err := priceOnly.Validate(ctx, input)
		if err != nil || result.Valid || len(result.Errors) == 0 || !strings.Contains(result.Errors[0].Message, "DaoShare") {
			t.Fatalf("%s should require daily fields: %+v %v", input, result, err)
		}
	}
	if def, err := priceOnly.GetFunction(ctx, "FINANCE"); err != nil || def != nil {
		t.Fatalf("unexpected financial catalog entry: %+v %v", def, err)
	}
	if def, err := priceOnly.GetFunction(ctx, "dynainfo"); err != nil || def == nil || strings.Contains(def.Description, "26") {
		t.Fatalf("amount-only catalog entry: %+v %v", def, err)
	}
	if def, err := public.GetFunction(ctx, "dynainfo"); err != nil || def == nil || !strings.Contains(def.Description, "26") {
		t.Fatalf("expected limit-price catalog entry: %+v %v", def, err)
	}
	node, err := public.GetAST(ctx, "finance(46)")
	if err != nil || node.String() != "FINANCE(46)" {
		t.Fatalf("source AST should retain the call: %v %v", node, err)
	}
}

func TestNumberedFunctionsEvaluateAsOfDate(t *testing.T) {
	ctx := context.Background()
	asOf := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	bars := mkBars(asOf.AddDate(0, 0, -3), []float64{11, 13, 17, 19, 1000})
	bars[1].DailyFields = map[string]float64{variable.DailyTotalShares: 0}
	bars[2].DailyFields = map[string]float64{variable.DailyFreeShares: 350}
	bars[3].DailyFields = map[string]float64{
		variable.DailyTotalShares: 900, variable.DailyFloatShares: 700,
		variable.DailyFloatCap: 13_300, variable.DailyFreeShares: 400,
		variable.DailyUpperLimit: 19, variable.DailyLowerLimit: 15,
	}
	bars[4].DailyFields = map[string]float64{variable.DailyFreeShares: 9000}
	port := numberedDailyPort{dataport.NewInMemory()}
	port.SetBars("S", bars)
	svc := formula.NewEvaluatorService(formula.WithDailyFieldsCapabilities(newService()), evaluator.New(indicators.NewLibrary(), infraVar.NewRegistry()))
	req := formula.EvaluateRequest{Universe: []string{"S"}, AsOfDate: asOf, DataPort: port, LookbackBars: 100}
	for input, want := range map[string]float64{
		"finance(1)": 900, "FINANCE(7)": 700, "FINANCE(40)": 13_300, "FINANCE(46)": 400,
		"REF(FINANCE(46),1)": 350, "DYNAINFO(26)": 19, "DYNAINFO(27)": 15,
		"DYNAINFO(93)": 17, "DYNAINFO(94)": 49, "REF(DYNAINFO(94),1)": 41,
	} {
		req.Formula = input
		result, err := svc.Evaluate(ctx, req)
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		values := result.Result.Values
		if values == nil || len(values.Values) != 1 || values.Values[0] != want {
			t.Fatalf("%s: got %+v, want %g", input, values, want)
		}
	}

	req.Formula = "FINANCE(46) > 0 AND C = DYNAINFO(26)"
	result, err := svc.Evaluate(ctx, req)
	if err != nil || result.Result.Selection == nil || len(result.Result.Selection.StockCodes) != 1 {
		t.Fatalf("expected combined price and financial filter to match: %+v %v", result, err)
	}

	req.AsOfDate = bars[1].Timestamp
	for _, input := range []string{"FINANCE(46)", "DYNAINFO(26)", "DYNAINFO(94)"} {
		req.Formula = input
		result, err := svc.Evaluate(ctx, req)
		if err != nil || result.Result.Values == nil || len(result.Result.Values.Values) != 1 ||
			!math.IsNaN(result.Result.Values.Values[0]) {
			t.Fatalf("%s: missing data should stay unknown: %+v %v", input, result, err)
		}
		if input != "DYNAINFO(94)" && (len(result.Result.HistoryInsufficient) != 1 || result.Result.HistoryInsufficient[0] != "S") {
			t.Fatalf("%s: expected missing daily field diagnostic, got %v", input, result.Result.HistoryInsufficient)
		}
	}
	req.Formula = "FINANCE(1)"
	result, err = svc.Evaluate(ctx, req)
	if err != nil || result.Result.Values == nil || len(result.Result.Values.Values) != 1 ||
		result.Result.Values.Values[0] != 0 || len(result.Result.HistoryInsufficient) != 0 {
		t.Fatalf("observed zero must not be diagnosed as missing: %+v %v", result, err)
	}
}

type numberedDailyPort struct{ *dataport.InMemory }

func (p numberedDailyPort) LoadDailyFieldBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	return p.LoadBars(ctx, req)
}

// Fixture bars already carry the daily data from their own trading date.
func (p numberedDailyPort) LoadDailyFields(context.Context, time.Time, []string, map[string][]series.Bar) error {
	return nil
}

type snapshotDailyPort struct {
	numberedDailyPort
	reads []string
}

func (p *snapshotDailyPort) LatestDailySnapshot(context.Context) (string, error) { return "14", nil }
func (p *snapshotDailyPort) LoadDailyFields(ctx context.Context, asOf time.Time, fields []string, bars map[string][]series.Bar) error {
	p.reads = append(p.reads, domainEval.DailySnapshot(ctx))
	return p.numberedDailyPort.LoadDailyFields(ctx, asOf, fields, bars)
}

func TestTDXFormulaReturnsDailySnapshot(t *testing.T) {
	ctx := context.Background()
	asOf := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	port := &snapshotDailyPort{numberedDailyPort: numberedDailyPort{dataport.NewInMemory()}}
	bars := mkBars(asOf, []float64{12})
	bars[0].DailyFields = map[string]float64{variable.DailyTotalShares: 10}
	port.SetBars("S", bars)
	compiler := formula.WithDailyFieldsCapabilities(newService())
	svc := formula.NewEvaluatorService(compiler, evaluator.New(indicators.NewLibrary(), infraVar.NewRegistry()))
	req := formula.EvaluateRequest{Formula: "FINANCE(1)", FormulaProfile: "tdx_daily_v1",
		Universe: []string{"S"}, AsOfDate: asOf, DataPort: port}
	for _, tc := range []struct{ requested, want string }{{"", "14"}, {"9", "9"}, {"0", "0"}} {
		req.DailySnapshotID = tc.requested
		out, err := svc.Evaluate(ctx, req)
		if err != nil || out.DailySnapshotID != tc.want || port.reads[len(port.reads)-1] != tc.want {
			t.Fatalf("snapshot %q wanted %q: response %+v, reads %v, error %v", tc.requested, tc.want, out, port.reads, err)
		}
	}
	req.DailySnapshotID, req.FormulaProfile = "", "quantlab_v1"
	out, err := svc.Evaluate(ctx, req)
	if err != nil || out.DailySnapshotID != "" || port.reads[len(port.reads)-1] != "" {
		t.Fatalf("legacy formula should retain unversioned reader: %+v, error %v", out, err)
	}
}
