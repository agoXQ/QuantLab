package research

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
)

func TestPhaseOneCatalogue(t *testing.T) {
	ds, err := f.WithDailyFieldsCapabilities(f.NewService(nil, nil, nil, nil, nil, function.NewRegistry())).ListFunctions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range ds {
		if CapabilityFor(d.Name).Backtest {
			n++
		}
	}
	if len(ds) != 168 || n != 136 || Version == "daily-dependencies-v2" || !CapabilityFor("EMA").Backtest || !CapabilityFor("FINANCE").Backtest {
		t.Fatalf("catalogue=%d enabled=%d version=%s", len(ds), n, Version)
	}
}
func phaseAnalysis(t *testing.T, text string) Report {
	return Analyze(t.Context(), "tdx_daily_v1", []Rule{{"buy", text}})
}
func TestPhaseOneRules(t *testing.T) {
	r := phaseAnalysis(t, "X:=AMO(); ROUND2(X,2)>0")
	if !r.Ready || !slices.Contains(r.Fields, "amount") {
		t.Errorf("missing amount: %+v", r)
	}
	for _, s := range []string{"IFC(TRUE,1,REF(C,-1))", "IFC(FALSE,FINANCE(1),C)", "STRCAT('A','B')", "CODE()", "'abc'", "EMA(C,10)>0", "SUM(C,0)>0", "LAST(C>0,0,0)", "MULAR(C,0)>0", "REFV(C,-1)>0", "MA(C,10001)>0"} {
		if r := phaseAnalysis(t, s); r.Ready || len(r.Issues) == 0 || r.Issues[0].Rule != "buy" {
			t.Errorf("unsafe %s %+v", s, r)
		}
	}
}
func TestPhaseOneWindows(t *testing.T) {
	for s, w := range map[string]int{"X:=MA(C,20);REF(X,1)>0": 21, "FINDHIGH(MA(C,5),2,4,1)>0": 10, "HHVLLV(C,0,9,1)>0": 10, "LAST(C>0,4,1)": 5, "EXISTR(C>O,3,1)": 4, "ROC(C,10)>0": 11, "UPNDAY(C,3)": 4, "NDAY(C,O,3)": 3, "REFV(C,3)>0": 4, "MA(C,10000)>0": 10000, "REF(AMO(),5)>0": 6, "MA(IFN(C>0,C,O),5)>0": 5} {
		if r := phaseAnalysis(t, s); !r.Ready || r.Bars != w {
			t.Errorf("%s want %d got %+v", s, w, r)
		}
	}
}
func TestPhaseOneSection(t *testing.T) {
	for _, s := range []string{"RANK(ROUND2(C,2))>0", "UNIVERSE_AVG(ABS(C))>0", "PERCENT_RANK(ROUND2(C,2))>0"} {
		r := phaseAnalysis(t, s)
		if !r.Ready {
			t.Error(s, r)
		}
	}
}
func TestPhaseOnePendingData(t *testing.T) {
	r := phaseAnalysis(t, "C>0")
	m := map[string]any{}
	r.AddTo(m)
	if m["data_status"] != "pending" || !strings.HasPrefix(r.Digest, "sha256:") {
		t.Fatal(m)
	}
}

func TestPhaseOneRejectNestedSection(t *testing.T) {
	for _, expr := range []string{"RANK(UNIVERSE_AVG(C))>0", "X:=RANK(C); PERCENT_RANK(X)>0"} {
		if r := phaseAnalysis(t, expr); r.Ready {
			t.Errorf("section not executable: %s", expr)
		}
	}
}

func TestPhaseOneWindowDiagnostics(t *testing.T) {
	for _, expr := range []string{"REFDATE(C,1240105)>0", "MA(C,10001)>0", "X:=C;REFV(C,X)>0", "MA(C,0)>0"} {
		r := phaseAnalysis(t, expr)
		if r.Ready || len(r.Issues) != 1 || r.Issues[0].Function == "" {
			t.Errorf("%s: %+v", expr, r)
		}
		if strings.HasPrefix(expr, "REFDATE") {
			out := map[string]any{}
			r.AddTo(out)
			if out["data_status"] != "pending" {
				t.Error(out)
			}
		}
	}
}

func TestPhaseOneFoldedPeriods(t *testing.T) {
	for text, w := range map[string]int{"MA(C,2+3)>0": 5, "REF(C,1+2)>0": 4, "WMA(C,3*2)>0": 6} {
		if r := phaseAnalysis(t, text); !r.Ready || r.Bars != w {
			t.Errorf("%s: %+v", text, r)
		}
	}
	if r := phaseAnalysis(t, "FALSE AND REF(C,0-1)>0"); r.Ready || len(r.Issues) == 0 || r.Issues[0].Reason != "FUTURE_REFERENCE" {
		t.Error(r)
	}
}

func TestPhaseOneRollback(t *testing.T) {
	if os.Getenv("QL_FORMULA_PHASE_ONE") != "off" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPhaseOneRollback$")
		cmd.Env = append(os.Environ(), "QL_FORMULA_PHASE_ONE=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return
	}
	ds, err := f.WithDailyFieldsCapabilities(f.NewService(nil, nil, nil, nil, nil, function.NewRegistry())).ListFunctions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	enabled := 0
	for _, d := range ds {
		if CapabilityFor(d.Name).Backtest {
			enabled++
		}
	}
	if enabled != 20 || Version == "daily-dependencies-v3" || phaseAnalysis(t, "WMA(C,5)>0").Ready || !phaseAnalysis(t, "MA(C,5)>0").Ready {
		t.Fatal(enabled, Version)
	}
}
