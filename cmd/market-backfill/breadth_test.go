package main

import (
	"slices"
	"testing"
)

func TestBreadthSources(t *testing.T) {
	old, weights := indexCodes, weightOrder
	defer func() {
		indexCodes = old
		weightOrder = weights
		delete(maintainedWeightCodes, "000905.SH")
		delete(maintainedWeightCodes, "000852.SH")
	}()
	enableBreadthIndices()
	for code, n := range map[string]int{"000905.SH": 500, "000852.SH": 1000} {
		if !slices.Contains(indexCodes, code) || maintainedWeightCodes[code] != n {
			t.Errorf("missing %s", code)
		}
	}
}
