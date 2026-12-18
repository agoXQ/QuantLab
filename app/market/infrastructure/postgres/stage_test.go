package postgres

import (
	"github.com/agoXQ/QuantLab/app/market/pb"
	"testing"
)

func TestStageCache(t *testing.T) {
	q := &pb.CoverageRequest{Start: "2020-01-01"}
	var c previewSlot
	d := &CoverageDetails{CoverageResult: &pb.CoverageResult{Fingerprint: "a"}, MissingCodes: []string{"X"}}
	c.put("A", q, false, d)
	d.MissingCodes[0] = "Y"
	x := c.get("A", q, false)
	if x == nil || x.MissingCodes[0] != "X" || x.Fingerprint != "a" {
		t.Fatal("lost frozen details")
	}
	if c.get("B", q, false) != nil || c.get("A", q, true) != nil {
		t.Fatal("stale")
	}
	q.End = "2020-02-01"
	if c.get("A", q, false) != nil {
		t.Fatal("range")
	}
}
