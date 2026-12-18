// Package contracts is the versioned MCP boundary shared with control clients.
package contracts

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/google/jsonschema-go/jsonschema"
	"strings"
)

//go:embed catalog.json
var catalog []byte

type Tool struct {
	Scopes []string
	Args   []string
}
type Catalog struct {
	Protocol string
	Tools    map[string]Tool
	Web      map[string]string
}

func Load() Catalog {
	var c Catalog
	if err := json.Unmarshal(catalog, &c); err != nil {
		panic(err)
	}
	return c
}

// Input defines a closed envelope. Each domain validates its nested DTO.
func (t Tool) Input() *jsonschema.Schema {
	s := &jsonschema.Schema{Type: "object", Properties: map[string]*jsonschema.Schema{}, AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}}}
	for _, arg := range t.Args {
		k, optional := strings.CutSuffix(arg, "?")
		if !optional {
			s.Required = append(s.Required, k)
		}
		p := &jsonschema.Schema{Type: "string", MinLength: ptr(1)}
		switch k {
		case "previews", "runs":
			name := "backtest_preview"
			if k == "runs" {
				name = "backtest_run"
			}
			p = &jsonschema.Schema{Type: "array", MinItems: ptr(1), MaxItems: ptr(6), Items: Load().Tools[name].Input()}
		case "page":
			p = &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}}, Properties: map[string]*jsonschema.Schema{"cursor": {Type: "string"}, "limit": {Type: "integer", Minimum: ptr(1.0), Maximum: ptr(100.0)}}}
		case "draft", "target", "objective", "range", "options":
			p = nested(k)
		case "expected_changes":
			p = &jsonschema.Schema{Type: "array", Items: &jsonschema.Schema{Type: "string"}}
		case "operation_id":
			p.Pattern = "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"
		}
		s.Properties[k] = p
	}
	return s
}
func ptr[T any](v T) *T { return &v }
func (c Catalog) CheckVersion(version string) error {
	if version != c.Protocol {
		return fmt.Errorf("unsupported MCP protocol %q", version)
	}
	return nil
}
