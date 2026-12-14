package breadth

import (
	"encoding/json"

	"os"
	"os/exec"
	"testing"
)

func TestAuditCommand(t *testing.T) {
	dsn := os.Getenv("BREADTH_TEST_DSN")
	if dsn == "" {
		t.Skip("requires seeded disposable fixture")
	}
	seed(t)
	cmd := exec.Command("go", "run", "../../../../../cmd/market-breadth", "-plan", "-to", "2025-01-04", "-points", "1", "-max-requests", "2")
	cmd.Env = append(os.Environ(), "MARKET_BREADTH_DSN="+dsn, "DAOSHARE_API_KEY=")
	out, e := cmd.Output()
	var p Plan
	if e != nil || json.Unmarshal(out, &p) != nil || p.Points != 1 || p.Limit != 2 || len(p.Digest) != 64 || len(p.Days) != 250 {
		t.Fatal("invalid plan", e)
	}
}
