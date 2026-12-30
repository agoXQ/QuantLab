package evaluator

import (
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"testing"
)

func TestSectorRename(t *testing.T) {
	const label = "GN.储能"
	d := &domain.BlockDay{Blocks: map[string]domain.BlockMembership{"BK0989.DC": {Kind: "概念板块", Name: "储能", Complete: true, Count: 347}, "old.TDX": {Kind: "概念板块", Name: "储能", Count: 1, Complete: true}}}
	if blockByName(d, label) != "" {
		t.Fatal("ambiguous")
	}
	delete(d.Blocks, "old.TDX")
	d.BoundLabels = map[string]string{label: blockByName(d, label)}
	d.Blocks["BK0989.DC"] = domain.BlockMembership{Name: "改名", Kind: "概念板块", Count: 391, Complete: true}
	d.Blocks["BK0002.DC"] = domain.BlockMembership{Name: "储能", Kind: "概念板块", Count: 2, Complete: true}
	if n := namedBlockSample(d, "", "BLOCKSETNUM", label); n != 391 {
		t.Fatal(n)
	}
	delete(d.Blocks, "BK0989.DC")
	if blockByName(d, label) != "" {
		t.Fatal("rebound")
	}
}
