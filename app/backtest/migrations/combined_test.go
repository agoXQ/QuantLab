package migrations

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"
)

// Independent of the model package so even duplicate Go declarations can be diagnosed.
func TestCombinedStoredConfig(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "../domain/backtestjob/backtestjob.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	ast.Inspect(f, func(n ast.Node) bool {
		x, ok := n.(*ast.TypeSpec)
		if !ok || x.Name.Name != "Config" {
			return true
		}
		for _, field := range x.Type.(*ast.StructType).Fields.List {
			if field.Tag == nil {
				continue
			}
			key := strings.Split(reflect.StructTag(strings.Trim(field.Tag.Value, "`")).Get("json"), ",")[0]
			counts[key]++
		}
		return false
	})
	for _, k := range []string{"snapshot_id", "snapshot_format", "retry_of_job_id", "execution", "required_bars", "comparison_proof_v1"} {
		if counts[k] != 1 {
			t.Errorf("stored %s count=%d want 1", k, counts[k])
		}
	}
}
