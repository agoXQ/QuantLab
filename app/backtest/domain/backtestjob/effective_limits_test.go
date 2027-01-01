package backtestjob

import (
	"testing"

	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func TestEffectiveEvidenceCompaction(t *testing.T) {
	c := Config{Sessions: &replaydata.Sessions{Opening: &replaydata.Opening{Checked: 3, Unknown: 1, Effective: &replaydata.OpeningCounts{Checked: 2}}}}
	c.Evidence = c.ProjectEvidence()
	if e := c.Evidence.Opening.Effective; e == nil || e.Checked != 2 || e.Unknown != 0 || !c.EvidenceValid() {
		t.Fatal("report lost retained sample proof")
	}
	c.Sessions = nil
	if !c.EvidenceValid() {
		t.Fatal("compacted report unreadable")
	}
	c.Evidence.Opening.Effective.Unknown++
	if c.EvidenceValid() {
		t.Fatal("changed counts not detected")
	}
}
