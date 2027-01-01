package server

import (
	"testing"

	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func TestOpeningProof(t *testing.T) {
	for _, o := range []*replaydata.Opening{nil, {}, {Checked: 1, Unknown: 1}} {
		if hasOpeningProof(&replaydata.Sessions{Opening: o}, false) {
			t.Fatal("accepted incomplete opening evidence")
		}
	}
	if !hasOpeningProof(&replaydata.Sessions{Opening: &replaydata.Opening{Checked: 1}}, false) {
		t.Fatal("lost verified opening")
	}
	mixed := &replaydata.Sessions{Opening: &replaydata.Opening{Checked: 1, Unknown: 1, Effective: &replaydata.OpeningCounts{Checked: 1}}}
	if hasOpeningProof(mixed, false) || !hasOpeningProof(mixed, true) {
		t.Fatal("only a research sample can use retained counts")
	}
}
