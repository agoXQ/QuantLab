package dataport

import (
	"encoding/json"
	v "github.com/agoXQ/QuantLab/app/formula/domain/variable"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"testing"
)

func TestShareHistoryExact(t *testing.T) {
	for raw, want := range map[string]float64{"1.2345": 12345, "0.00009": 0, "-1": 0, "0": 0, "900719925474.0993": 0, "null": 0} {
		r := snapshotDailyRows{rows: map[snapshotRowKey]map[string]json.RawMessage{{"A", "D", "daily_basic"}: {"total_share": json.RawMessage(raw)}}}
		n, ok := r.value("A", "D", v.DailyTotalShares)
		if ok != (want > 0) || ok && n != want {
			t.Errorf("%s got %g %v", raw, n, ok)
		}
	}
}
func TestIndependentSector(t *testing.T) {
	for count, want := range map[string]bool{"2": true, "1": false, "null": false} {
		obs := []market.BlockObservation{{Dataset: "dc_index"}, {Dataset: "dc_member"}, {Dataset: "dc_index", Code: "BK0989.DC", Payload: []byte(`{"name":"储能","idx_type":"概念板块","idx_count":` + count + "}")}, {Dataset: "dc_member", Code: "BK0989.DC", Payload: []byte(`{"count":2,"matching":["300750.SZ"]}`)}}
		d, e := DecodeBlockDay(obs, nil)
		if e != nil || d.Blocks["BK0989.DC"].Complete != want || d.Blocks["BK0989.DC"].Name != "储能" {
			t.Error(count, e, d.Blocks["BK0989.DC"])
		}
	}
}
