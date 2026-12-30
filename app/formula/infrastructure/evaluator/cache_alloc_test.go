package evaluator

import "testing"

func TestSimpleStockAllocations(t *testing.T) {
	var stock *stockContext
	n := testing.AllocsPerRun(200, func() {
		stock = newStockContext("000001", nil, nil, nil)
		stock.cacheFunction("day|0|MA", cachedFunction{value: numberValue(1)})
	})
	if n > 1 || stock == nil {
		t.Fatalf("single-call stock context allocated %.0f objects", n)
	}
}
