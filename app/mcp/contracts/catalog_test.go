package contracts

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSurface(t *testing.T) {
	b, _ := os.ReadFile("catalog.json")
	var c struct {
		Tools    map[string]any
		Protocol string
		Web      map[string]string
	}
	json.Unmarshal(b, &c)
	if len(c.Tools) != 19 || len(c.Web) != 7 || c.Protocol != "2025-11-25" {
		t.Fatalf("want 19 tools,7 control routes,2025-11-25; got %d %d %s", len(c.Tools), len(c.Web), c.Protocol)
	}
}
func TestEnvelopes(t *testing.T) {
	c := Load()
	if c.CheckVersion("2025-11-25") != nil || c.CheckVersion("old") == nil {
		t.Fatal("protocol")
	}
	for k, v := range c.Tools {
		s, err := v.Input().Resolve(nil)
		if err != nil {
			t.Fatal(k, err)
		}
		if s.Validate(map[string]any{"owner": "x"}) == nil {
			t.Fatal(k)
		}
	}
	s, _ := c.Tools["strategy_get"].Input().Resolve(nil)
	for _, bad := range []any{nil, float64(1), ""} {
		if s.Validate(map[string]any{"strategy_id": bad}) == nil {
			t.Fatal(bad)
		}
	}
	if err := s.Validate(map[string]any{"strategy_id": "9223372036854775807"}); err != nil {
		t.Fatal(err)
	}
}
