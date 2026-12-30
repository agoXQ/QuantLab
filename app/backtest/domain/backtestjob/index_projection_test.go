package backtestjob

import (
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
)

func TestLegacyIndexProjection(t *testing.T) {
	c := Config{ReplayData: &replaydata.Snapshot{IndexEvidence: map[string]map[string]int64{"index:000300": {"2024-04-01": 3, "2024-04-03": 7}}}}
	c.Evidence = c.ProjectEvidence()
	if !c.EvidenceValid() || c.Evidence.IndexRanges["index:000300"] != (IndexRange{"2024-04-01", "2024-04-03", 2}) {
		t.Fatal("index range not preserved")
	}
	c.Evidence.IndexRanges = nil
	c.Evidence.Checksum = ""
	c.Evidence.Checksum = evidenceDigest(c.Evidence)
	if !c.EvidenceValid() {
		t.Fatal("legacy index digest must still verify")
	}
	c.ReplayData.IndexEvidence["index:000300"]["2024-04-03"]++
	if c.EvidenceValid() {
		t.Fatal("changed revision accepted")
	}
}
