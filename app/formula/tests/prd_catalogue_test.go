package tests

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

func TestTDXApprovedPRDCatalogue(t *testing.T) {
	prd, err := os.ReadFile("../../../openspec/changes/archive/2026-12-14-expand-tdx-daily-formulas/prd.md")
	if err != nil {
		t.Fatal(err)
	}
	group := regexp.MustCompile("(?m)^\\| (AC-(?:1\\.[1-4]|2\\.[1-5])) \\| [^`\\n]*`([A-Z0-9_ ]+)`")
	matches := group.FindAllStringSubmatch(string(prd), -1)
	if len(matches) != 9 {
		t.Fatalf("expected nine PRD function groups, found %d", len(matches))
	}
	ctx, err := formulaprofile.With(context.Background(), string(formulaprofile.TDXDailyV1))
	if err != nil {
		t.Fatal(err)
	}
	engine := formula.WithDailyFieldsCapabilities(newService())
	defs, err := engine.ListFunctions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	catalogue := make(map[string]bool, len(defs))
	for _, def := range defs {
		catalogue[def.Name] = true
	}
	syntax := map[string]string{"AMOUNT": "AMOUNT", "NOT": "NOT(C>O)"}
	for _, match := range matches {
		for _, name := range strings.Fields(match[2]) {
			t.Run(match[1]+"/"+name, func(t *testing.T) {
				if expression, ok := syntax[name]; ok {
					got, err := engine.Compile(ctx, expression)
					if err != nil || got == nil || !got.Valid {
						t.Fatalf("syntax entry %s does not compile: %+v %v", name, got, err)
					}
				} else if !catalogue[name] {
					t.Fatalf("%s missing from the published daily catalogue", name)
				}
			})
		}
	}
}
