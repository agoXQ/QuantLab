package migrations

import (
	"os"
	"strings"
	"testing"
)

func TestOrderedMigrationFiles(t *testing.T) {
	var parts []string
	for _, file := range []string{"0006_preflight_delivery.sql", "0007_cash.sql", "0008_report_capacity.sql"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, string(src))
	}
	if !strings.HasSuffix(Schema(), strings.Join(parts, "\n")) {
		t.Fatal("schema must preserve preflight, cash, then report capacity")
	}
}
