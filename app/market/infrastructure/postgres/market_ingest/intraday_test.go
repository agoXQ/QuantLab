package marketingest

import (
	"testing"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func TestParseMinutesUsesFieldNamesAndSorts(t *testing.T) {
	data := tushare.ResponseData{
		Fields: []string{"ts_code", "trade_time", "open", "close", "high", "low", "vol", "amount"},
		Items: [][]any{
			{"000158.SZ", "2026-12-04 15:00:00", 24.2, 24.19, 24.2, 24.19, 6446100.0, 155931152.0},
			{"000158.SZ", "2026-12-04 09:30:00", 23.0, 23.25, 23.25, 23.0, 100.0, 2325.0},
		},
	}
	result, err := parseMinutes(data, "000158.SZ", "2026-12-04")
	if err != nil || len(result) != 2 || result[0].Time != "09:30" ||
		result[0].Price != 23.25 || result[1].Volume != 6446100 || result[1].Amount != 155931152 {
		t.Fatalf("unexpected minutes: %+v, %v", result, err)
	}
	data.Items[1][1] = "2026-12-03 09:30:00"
	if _, err := parseMinutes(data, "000158.SZ", "2026-12-04"); err == nil {
		t.Fatal("accepted a minute from a different trading day")
	}
	data.Items[1] = data.Items[0]
	if _, err := parseMinutes(data, "000158.SZ", "2026-12-04"); err == nil {
		t.Fatal("accepted duplicate minutes")
	}
}
