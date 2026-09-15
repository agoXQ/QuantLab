package tests

import (
	"context"
	"testing"
	"time"

	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	infraDataport "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	infraEvaluator "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	infraInd "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	infraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

func newEvaluatorService(t *testing.T) (appFormula.EvaluatorService, *infraDataport.InMemory) {
	t.Helper()
	svc := newService()
	port := infraDataport.NewInMemory()
	eval := infraEvaluator.New(infraInd.NewLibrary(), infraVar.NewRegistry())
	return appFormula.NewEvaluatorService(svc, eval), port
}

func mkBars(start time.Time, closes []float64) []series.Bar {
	bars := make([]series.Bar, len(closes))
	for i, c := range closes {
		bars[i] = series.Bar{
			Timestamp: start.AddDate(0, 0, i),
			Open:      c,
			High:      c,
			Low:       c,
			Close:     c,
			Volume:    1,
			Amount:    c,
		}
	}
	return bars
}

func TestEvaluator_FilterByFinancials(t *testing.T) {
	svc, port := newEvaluatorService(t)

	port.SetFinancials("000001", map[string]float64{"ROE": 20, "PE": 12})
	port.SetFinancials("000002", map[string]float64{"ROE": 5, "PE": 35})
	port.SetFinancials("000003", map[string]float64{"ROE": 16, "PE": 18})

	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:      "ROE > 15 AND PE < 20",
		Universe:     []string{"000001", "000002", "000003"},
		AsOfDate:     time.Now(),
		LookbackBars: 10,
		DataPort:     port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	if res.Result.Selection == nil {
		t.Fatal("expected Selection result")
	}
	got := res.Result.Selection.StockCodes
	if len(got) != 2 || got[0] != "000001" || got[1] != "000003" {
		t.Errorf("expected [000001 000003], got %v", got)
	}
}

func TestEvaluator_FilterByMA(t *testing.T) {
	svc, port := newEvaluatorService(t)

	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	// Strong uptrend -> MA5 should be above MA20 by the end.
	up := make([]float64, 30)
	for i := range up {
		up[i] = float64(i + 1)
	}
	// Flat series -> MA5 equals MA20.
	flat := make([]float64, 30)
	for i := range flat {
		flat[i] = 100
	}
	port.SetBars("UP", mkBars(start, up))
	port.SetBars("FLAT", mkBars(start, flat))

	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:      "MA(CLOSE, 5) > MA(CLOSE, 20)",
		Universe:     []string{"UP", "FLAT"},
		AsOfDate:     start.AddDate(0, 0, 29),
		LookbackBars: 30,
		DataPort:     port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	if res.Result.Selection == nil {
		t.Fatalf("expected selection result, got %+v", res.Result)
	}
	got := res.Result.Selection.StockCodes
	if len(got) != 1 || got[0] != "UP" {
		t.Errorf("expected [UP], got %v", got)
	}
}

func TestEvaluator_RankingPlan(t *testing.T) {
	svc, port := newEvaluatorService(t)

	port.SetFinancials("A", map[string]float64{"ROE": 10})
	port.SetFinancials("B", map[string]float64{"ROE": 30})
	port.SetFinancials("C", map[string]float64{"ROE": 20})

	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:  "ROE * 2",
		Universe: []string{"A", "B", "C"},
		AsOfDate: time.Now(),
		DataPort: port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	if res.Result.Ranking == nil {
		t.Fatal("expected Ranking result")
	}
	got := res.Result.Ranking.StockCodes
	if len(got) != 3 || got[0] != "B" || got[1] != "C" || got[2] != "A" {
		t.Errorf("expected ranking [B C A], got %v", got)
	}
}

func TestEvaluator_MissingFinancialFallsToNaN(t *testing.T) {
	svc, port := newEvaluatorService(t)
	port.SetFinancials("A", map[string]float64{"ROE": 25})
	// Stock B has no financials at all.

	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:  "ROE > 15",
		Universe: []string{"A", "B"},
		AsOfDate: time.Now(),
		DataPort: port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	got := res.Result.Selection.StockCodes
	if len(got) != 1 || got[0] != "A" {
		t.Errorf("expected only A, got %v", got)
	}
}

func TestEvaluator_RejectInvalidFormula(t *testing.T) {
	svc, port := newEvaluatorService(t)
	_, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:  "UNKNOWN_VAR > 15",
		Universe: []string{"A"},
		DataPort: port,
	})
	if err == nil {
		t.Fatal("expected error for invalid formula")
	}
}

func TestEvaluator_RequiresDataPort(t *testing.T) {
	svc, _ := newEvaluatorService(t)
	_, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:  "ROE > 15",
		Universe: []string{"A"},
		AsOfDate: time.Now(),
	})
	if err == nil {
		t.Fatal("expected error when DataPort is nil")
	}
}

func TestEvaluator_CrossSignal(t *testing.T) {
	svc, port := newEvaluatorService(t)

	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	// Flat 50 for 25 bars, then a single jump to 60 on bar index 25.
	// MA5 jumps to 52, MA20 inches to 50.5 -> CROSS fires on that bar.
	closes := []float64{50, 50, 50, 50, 50, 50, 50, 50, 50, 50,
		50, 50, 50, 50, 50, 50, 50, 50, 50, 50,
		50, 50, 50, 50, 50, 60}
	port.SetBars("X", mkBars(start, closes))

	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:      "CROSS(MA(CLOSE, 5), MA(CLOSE, 20))",
		Universe:     []string{"X"},
		AsOfDate:     start.AddDate(0, 0, 25),
		LookbackBars: 30,
		DataPort:     port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	if res.Result.Selection == nil {
		t.Fatal("expected Selection result for SIGNAL plan")
	}
	if len(res.Result.Selection.StockCodes) != 1 {
		t.Errorf("expected X selected on cross, got %v", res.Result.Selection.StockCodes)
	}
}

func TestEvaluator_ChineseAssignmentsAndDynamicRef(t *testing.T) {
	svc, port := newEvaluatorService(t)
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	completeWave := mkBars(start, []float64{10, 11, 12, 13})
	completeWave[0].High = 11 // false, then two true bars, then false
	completeWave[3].High = 14
	port.SetBars("COMPLETE", completeWave)

	truncatedWave := mkBars(start, []float64{10, 11, 12, 13})
	truncatedWave[3].High = 14 // starts with true, so the pre-wave bar is unknown
	port.SetBars("TRUNCATED", truncatedWave)

	const formula = `ZT:=C=H;
连板计数:=BARSLAST(NOT(ZT));
连板结束:=NOT(ZT) AND REF(ZT,1);
完整波:=连板结束 AND REF(NOT(ZT),REF(连板计数,1)+1);
选股:完整波;`
	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:      formula,
		Universe:     []string{"COMPLETE", "TRUNCATED"},
		AsOfDate:     start.AddDate(0, 0, 3),
		LookbackBars: 4,
		DataPort:     port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	if res.Result.Selection == nil {
		t.Fatalf("expected selection result, got %+v", res.Result)
	}
	got := res.Result.Selection.StockCodes
	if len(got) != 1 || got[0] != "COMPLETE" {
		t.Fatalf("expected [COMPLETE], got %v", got)
	}
}

func TestEvaluator_NewP0FunctionsComposeInFormula(t *testing.T) {
	svc, port := newEvaluatorService(t)

	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	port.SetBars("X", mkBars(start, []float64{1, 2, 3, 4}))
	port.SetBars("Y", mkBars(start, []float64{4, 3, 2, 1}))

	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:      "WMA(CLOSE, 3) > MA(CLOSE, 3) AND ROC(CLOSE, 2) > 50 AND CCI(HIGH, LOW, CLOSE, 3) > 0 AND WR(HIGH, LOW, CLOSE, 3) < 20 AND OBV(CLOSE, VOL) > 0",
		Universe:     []string{"X", "Y"},
		AsOfDate:     start.AddDate(0, 0, 3),
		LookbackBars: 4,
		DataPort:     port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	got := res.Result.Selection.StockCodes
	if len(got) != 1 || got[0] != "X" {
		t.Errorf("expected [X], got %v", got)
	}
}

func TestEvaluator_TimeframeUsesSubLevelBars(t *testing.T) {
	svc, port := newEvaluatorService(t)

	day := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	port.SetBars("X", mkBars(day.AddDate(0, 0, -4), []float64{10, 10, 10, 10, 10}))
	port.SetBars("Y", mkBars(day.AddDate(0, 0, -4), []float64{10, 10, 10, 10, 10}))
	port.SetBarsForTimeframe("X", "5m", []series.Bar{
		{Timestamp: day.Add(9*time.Hour + 30*time.Minute), Open: 10, High: 10, Low: 10, Close: 10, Volume: 1, Amount: 10},
		{Timestamp: day.Add(9*time.Hour + 35*time.Minute), Open: 11, High: 11, Low: 11, Close: 11, Volume: 1, Amount: 11},
		{Timestamp: day.Add(9*time.Hour + 40*time.Minute), Open: 12, High: 12, Low: 12, Close: 12, Volume: 1, Amount: 12},
	})
	port.SetBarsForTimeframe("Y", "5m", []series.Bar{
		{Timestamp: day.Add(9*time.Hour + 30*time.Minute), Open: 12, High: 12, Low: 12, Close: 12, Volume: 1, Amount: 12},
		{Timestamp: day.Add(9*time.Hour + 35*time.Minute), Open: 11, High: 11, Low: 11, Close: 11, Volume: 1, Amount: 11},
		{Timestamp: day.Add(9*time.Hour + 40*time.Minute), Open: 10, High: 10, Low: 10, Close: 10, Volume: 1, Amount: 10},
	})

	res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
		Formula:      `TF("5m", CLOSE > MA(CLOSE, 2))`,
		Universe:     []string{"X", "Y"},
		AsOfDate:     day,
		LookbackBars: 5,
		DataPort:     port,
	})
	if err != nil {
		t.Fatalf("Evaluate err: %v", err)
	}
	got := res.Result.Selection.StockCodes
	if len(got) != 1 || got[0] != "X" {
		t.Errorf("expected [X], got %v", got)
	}
}

func TestEvaluator_TimeframeAggregators(t *testing.T) {
	svc, port := newEvaluatorService(t)

	day := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	port.SetBars("X", mkBars(day.AddDate(0, 0, -2), []float64{10, 10, 10}))
	port.SetBars("Y", mkBars(day.AddDate(0, 0, -2), []float64{10, 10, 10}))
	port.SetBarsForTimeframe("X", "5m", []series.Bar{
		{Timestamp: day.AddDate(0, 0, -1).Add(14 * time.Hour), Open: 100, High: 100, Low: 100, Close: 100, Volume: 1, Amount: 100},
		{Timestamp: day.Add(9*time.Hour + 30*time.Minute), Open: 10, High: 10, Low: 10, Close: 10, Volume: 1, Amount: 10},
		{Timestamp: day.Add(9*time.Hour + 35*time.Minute), Open: 11, High: 11, Low: 11, Close: 11, Volume: 1, Amount: 11},
		{Timestamp: day.Add(9*time.Hour + 40*time.Minute), Open: 12, High: 12, Low: 12, Close: 12, Volume: 1, Amount: 12},
	})
	port.SetBarsForTimeframe("Y", "5m", []series.Bar{
		{Timestamp: day.AddDate(0, 0, -1).Add(14 * time.Hour), Open: 100, High: 100, Low: 100, Close: 100, Volume: 1, Amount: 100},
		{Timestamp: day.Add(9*time.Hour + 30*time.Minute), Open: 10, High: 10, Low: 10, Close: 10, Volume: 1, Amount: 10},
		{Timestamp: day.Add(9*time.Hour + 35*time.Minute), Open: 9, High: 9, Low: 9, Close: 9, Volume: 1, Amount: 9},
		{Timestamp: day.Add(9*time.Hour + 40*time.Minute), Open: 8, High: 8, Low: 8, Close: 8, Volume: 1, Amount: 8},
	})

	cases := []struct {
		name    string
		formula string
		want    string
	}{
		{name: "any ignores previous day", formula: `ANY_TF("5m", CLOSE > 11)`, want: "X"},
		{name: "every requires all current-day bars", formula: `EVERY_TF("5m", CLOSE >= 10)`, want: "X"},
		{name: "last projects latest sub-bar value", formula: `LAST_TF("5m", CLOSE) > CLOSE`, want: "X"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
				Formula:      tc.formula,
				Universe:     []string{"X", "Y"},
				AsOfDate:     day,
				LookbackBars: 10,
				DataPort:     port,
			})
			if err != nil {
				t.Fatalf("Evaluate err: %v", err)
			}
			got := res.Result.Selection.StockCodes
			if len(got) != 1 || got[0] != tc.want {
				t.Errorf("expected [%s], got %v", tc.want, got)
			}
		})
	}
}
