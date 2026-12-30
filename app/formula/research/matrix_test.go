package research

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAdmissionMatrix(t *testing.T) {
	b, e := os.ReadFile("testdata/admission.tsv")
	if e != nil {
		t.Fatal(e)
	}
	end, _ := time.Parse(time.DateOnly, "2026-06-22")
	seen := map[string]bool{}
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		x := strings.Split(line, "\t")
		if len(x) != 3 || seen[x[0]] {
			t.Fatal(line)
		}
		seen[x[0]] = true
		r := AnalyzeThrough(t.Context(), "tdx_daily_v1", []Rule{{"selection", x[2]}}, end)
		status := "ready"
		for _, i := range r.Issues {
			if i.Deferred && i.Reason == "DEPENDENCY_UNVERIFIED" && i.Function == x[0] && i.Detail != "" {
				status = "deferred"
				break
			}
			status = i.Reason
		}
		if status == "deferred" {
			count++
		}
		if (status == "deferred") != (x[1] == "defer") || status == "FORMULA_INVALID" || r.Ready != (status == "ready") {
			t.Error(line, r.Issues)
		}
		if x[1] == "defer" && CapabilityFor(x[0]).Hint == "" {
			t.Error(x[0])
		}
		t.Logf("matrix %s %s", x[0], status)
	}
	if len(seen) != 168 || count != 39 {
		t.Fatal(len(seen), count)
	}
}
func BenchmarkAdmissionMatrix(b *testing.B) {
	data, e := os.ReadFile("testdata/admission.tsv")
	if e != nil {
		b.Fatal(e)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	end, _ := time.Parse(time.DateOnly, "2026-06-22")
	for _, version := range []string{"daily-dependencies-v7", Version} {
		b.Run(version, func(b *testing.B) {
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					for _, line := range lines {
						analyzeVersion(context.Background(), "tdx_daily_v1", []Rule{{"selection", strings.Split(line, "\t")[2]}}, end, version)
					}
				}
			})
		})
	}
}
func TestRestrictedAdmission(t *testing.T) {
	for _, path := range []string{"selection", "ranking", "buy", "sell", "risk", "position", "rebalance"} {
		for _, s := range []string{"IFC(FALSE,FINANCE(1),C)>0", "STRLEN(GETNAMEOFCODE(0,'300750'))>0", "STRLEN(MAINBUSINESS())>0", "INBLOCK('GN.储能')"} {
			r := Analyze(t.Context(), "tdx_daily_v1", []Rule{{path, s}})
			if r.Ready || len(r.Issues) == 0 || !r.Issues[0].Deferred || r.Issues[0].Rule != path {
				t.Error(path, s, r)
			}
		}
	}
	for _, s := range []string{"FINANCE(7)", "INBLOCK('MY.观察')", "TOTALHQINFO(5)"} {
		r := phaseAnalysis(t, s)
		if len(r.Issues) != 1 || r.Issues[0].Reason != "DEPENDENCY_UNVERIFIED" {
			t.Error(s, r.Issues)
		}
	}
}
