package breadth

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestMissingCode(t *testing.T) {
	d, e := Coverage(context.Background(), fixture(t), "2024-01-02", "2024-01-02")
	check(t, e)
	raw, _ := json.Marshal(d)
	if !strings.Contains(string(raw), "000001.SZ") {
		t.Fatalf("missing factor not identified: %s", raw)
	}
}
