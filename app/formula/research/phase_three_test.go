package research

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestThirdEvidence(t *testing.T) {
	b, e := os.ReadFile("../../backtest/testdata/phase_three.txt")
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		n, tail, _ := strings.Cut(line, " ")
		_, expr, _ := strings.Cut(tail, " ")
		if seen[n] {
			t.Fatal(n)
		}
		seen[n] = true
		t.Run(n, func(t *testing.T) {
			r := phaseAnalysis(t, expr)
			if r.Ready || !slices.Contains(r.Fields, "snapshot:extended:"+n) || CapabilityFor(n).Backtest != (admissionHint(n) == "" || partial(n)) {
				t.Errorf("missing required evidence %s %+v", n, r)
			}
		})
	}
	if len(seen) != 35 {
		t.Fatal(len(seen))
	}
}

func TestThirdRollback(t *testing.T) {
	if os.Getenv("QL_FORMULA_PHASE_THREE") != "off" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestThirdRollback$")
		cmd.Env = append(os.Environ(), "QL_FORMULA_PHASE_THREE=off")
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, out)
		}
		return
	}
	if Version != "daily-dependencies-v6-phase-two" || CapabilityFor("GNBLOCK").Backtest || !CapabilityFor("FINANCE").Backtest || phaseAnalysis(t, "GNBLOCKNUM()").Ready {
		t.Fatal("rollback mismatch")
	}
}
