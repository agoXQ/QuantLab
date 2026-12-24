//go:build breadthfeed

package breadth

import (
	"strings"
	"testing"
)

func TestRestrictedRows(t *testing.T) {
	for name, q := range map[string]string{"coverage": revisions, "stocks": inputs} {
		if strings.Contains(q, ".daily_revision_row") || !strings.Contains(q, "revision_rows(") {
			t.Errorf("%s still joins full detail view", name)
		}
	}
}
