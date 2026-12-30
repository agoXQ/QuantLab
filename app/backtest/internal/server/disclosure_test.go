package server

import (
	"encoding/json"
	"strings"
	"testing"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func TestDisclosureReport(t *testing.T) {
	x := &evidence{j: &job.BacktestJob{Config: job.DefaultConfig()}, report: &report.PerformanceReport{}, complete: true, engine: engine}
	r := &replaydata.Snapshot{}
	x.j.Config.ReplayData = r
	prior := comparisonProof(x.j, "market", "2026-01-01")
	if _, ok := x.summary()["config"].(fields)["disclosure_reconstruction"]; ok {
		t.Fatal("direct report changed")
	}
	r.Extended = &replaydata.Extended{AccountMode: replaydata.FixedAccountMode, Owner: 3, Grant: 1}
	cfg := x.summary()["config"].(fields)
	if cfg["account_mode"] != replaydata.FixedAccountMode || cfg["account_warning"] == nil || comparisonProof(x.j, "market", "2026-01-01") == prior {
		t.Error("missing fixed configuration disclosure or proof")
	}
	r.Extended = nil
	r.IndexEvidence = map[string]map[string]int64{"index:000001.SH:amount": {"2026-12-22": 998877, "2026-12-25": 998878}}
	info, _ := json.Marshal(x.summary()["config"].(fields)["index_reconstruction"])
	if !strings.Contains(string(info), "2026-12-22") || !strings.Contains(string(info), "2026-12-25") || strings.Contains(string(info), "998877") {
		t.Error("missing or unsafe index report")
	}
	r.IndexEvidence = nil
	r.Disclosures = []replaydata.DisclosureProof{{Symbol: "private-symbol", Dataset: "dividend", Decision: "2026-12-25", Revision: 7}}
	raw, err := json.Marshal(x.summary()["config"].(fields)["disclosure_reconstruction"])
	if err != nil || !strings.Contains(string(raw), "2026-12-25") || strings.Contains(string(raw), "private-symbol") {
		t.Fatal(string(raw), err)
	}
	if comparisonProof(x.j, "market", "2026-01-01") == prior {
		t.Fatal("reconstruction missing from comparison")
	}
}
