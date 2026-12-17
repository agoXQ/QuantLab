package transport

import (
	"encoding/json"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"testing"
)

func TestFeePrecisionAndEcho(t *testing.T) {
	for _, raw := range []string{`{"commission_rate":0}`, `{"slippage_rate":1}`, `{"slippage_rate":0.0000001}`, `{"min_commission":null}`, `{"min_commission":0.001}`, `{"stamp_duty_mode":"historical","stamp_duty_rate":0}`, `{"stamp_duty_mode":"fixed"}`} {
		f := FeeOptions{}
		if json.Unmarshal([]byte(raw), &f) != nil || f.apply(&bt.ResearchPreview{}) {
			t.Fatal(raw)
		}
	}
	q := &bt.ResearchPreview{}
	f := FeeOptions{Mode: json.RawMessage(`"historical"`)}
	if !f.apply(q) || q.RunOptions.GetStampDutyMode() != "historical" {
		t.Fatal("historical rejected")
	}
	q = &bt.ResearchPreview{}
	f = FeeOptions{Minimum: json.RawMessage("0"), Commission: json.RawMessage("2e-4")}
	if !f.apply(q) || q.RunOptions.MinCommissionFen == nil || q.RunOptions.GetCommissionPpm() != 200 {
		t.Fatal("wire")
	}
	d := object{"sources": object{"min_commission": "options", "commission_rate": "options"}, "config": object{"min_commission": 0.0, "commission_rate": 0.0002}}
	if !feesConfirmed(d, q.RunOptions) {
		t.Fatal("echo")
	}
	d["config"].(object)["commission_rate"] = 0.0003
	if feesConfirmed(d, q.RunOptions) {
		t.Fatal("ignored fee")
	}
}
