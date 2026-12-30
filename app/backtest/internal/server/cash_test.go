package server

import (
	"testing"

	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func TestOpeningProof(t *testing.T) {
	for _, o := range []*replaydata.Opening{nil, {}, {Checked: 1, Unknown: 1}} {
		if hasOpeningProof(&replaydata.Sessions{Opening: o}) {
			t.Fatal("accepted incomplete opening evidence")
		}
	}
	if !hasOpeningProof(&replaydata.Sessions{Opening: &replaydata.Opening{Checked: 1}}) {
		t.Fatal("lost verified opening")
	}
}
