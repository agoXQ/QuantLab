package analysis

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"testing"
	"time"
)

func TestStageYears(t *testing.T) {
	p := []report.EquityPoint{{TradeDate: time.Date(2020, 12, 31, 0, 0, 0, 0, time.UTC), TotalAsset: 120}, {TradeDate: time.Date(2021, 1, 4, 0, 0, 0, 0, time.UTC), TotalAsset: 108}}
	x := Years(p, 100)
	if x == nil || x.Returns["2021"] != "-0.100000" || x.BestShare != "1.000000" || x.FinalYear != "2021" {
		t.Fatal(x)
	}
	if Years(p, 0) != nil {
		t.Fatal("zero capital")
	}
}
