package handler

import (
	"encoding/json"
	pb "github.com/agoXQ/QuantLab/app/formula/pb"
	"strings"
	"testing"
)

func TestCatalogueAdmission(t *testing.T) {
	raw, err := json.Marshal(describeFunction(&pb.FunctionDefinition{Name: "GNBLOCK"}))
	if err != nil || !strings.Contains(string(raw), `"supports_backtest":false`) || !strings.Contains(string(raw), "backtest_hint") {
		t.Fatal(string(raw), err)
	}
}
