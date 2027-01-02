package main

import (
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
)

func TestWindowEvidence(t *testing.T) {
	proof := &replaydata.Opening{Checked: 10, Unknown: 1, Effective: &replaydata.OpeningCounts{Checked: 9}}
	if !complete(3, 1, 2, 1, 1, proof) {
		t.Fatal("missing three-way reconciliation of historical additions, daily exclusions and effective opening checks")
	}
	for _, bad := range []*replaydata.Opening{nil, {}, {Effective: &replaydata.OpeningCounts{Checked: 9, Unknown: 1}}} {
		if complete(3, 1, 2, 1, 1, bad) {
			t.Error("unknown or absent proof counted as zero")
		}
	}
	if complete(3, 1, 2, 0, 1, proof) || complete(4, 1, 2, 1, 1, proof) {
		t.Fatal("incorrect partition accepted")
	}
}
