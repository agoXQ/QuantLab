package postgres

import (
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
)

func TestTimeline(t *testing.T) {
	x := interval{"2020-01-02", "2025-01-03"}
	if x.active("2020-01-01") || !x.active("2020-01-02") || x.active("2025-01-03") {
		t.Fatal("boundary")
	}
	h := &replaydata.History{}
	if reconcileDay(h, 2, "10,10,10,10,0,0,2)", true) != "" || reconcileDay(h, 2, "10,10,10,10,1,10,2)", true) != "halt_conflict" || reconcileDay(h, 2, "10,10,10,10,1,10,3)", false) != "factor_conflict" {
		t.Fatal("evidence")
	}
}
