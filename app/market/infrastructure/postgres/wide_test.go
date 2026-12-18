package postgres

import (
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"slices"
	"testing"
)

func TestDatedPool(t *testing.T) {
	v := &series{members: map[string]interval{"600000": {"2010-01-01", "2022-01-01"}, "600100": {"2026-01-01", ""}}}
	b := replaydata.RetiredBook{"920001": {First: "2025-12-31"}, "920002": {First: "2026-01-01"}}
	got := datedPool(v, b, []string{"600100", "920002", "920001", "920001", "920003"}, "2020-01-01", "2025-12-31")
	if !slices.Equal(got, []string{"600000", "920001", "920003"}) {
		t.Fatal(got)
	}
}
