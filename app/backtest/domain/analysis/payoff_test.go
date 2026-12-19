package analysis

import "testing"

func TestPayoff(t *testing.T) {
	var fills []Fill
	var days []Day
	for i, p := range []float64{200, 300, 50} {
		fills = append(fills, Fill{Index: 2 * i, Code: "A", Quantity: 1, Side: "BUY", Price: 100}, Fill{Index: 2*i + 1, Code: "A", Quantity: 1, Side: "SELL", Price: p})
		days = append(days, Day{MV: map[string]float64{"A": 100}}, Day{})
	}
	r := Attribute(fills, days, 250)
	if r["payoff_ratio"] != 3.0 || r["profit_factor"] != 6.0 || r["sell_count"] != 3 {
		t.Fatal(r)
	}
}
func TestPartialSales(t *testing.T) {
	fills := []Fill{
		{Index: 0, Code: "A", Quantity: 2, Side: "BUY", Price: 10, Commission: 5},
		{Index: 1, Code: "A", Quantity: 1, Side: "SELL", Price: 11, Commission: 5},
		{Index: 2, Code: "A", Quantity: 1, Side: "SELL", Price: 11, Commission: 5},
	}
	r := Attribute(fills, []Day{{MV: map[string]float64{"A": 20}}, {MV: map[string]float64{"A": 11}}, {}}, -13)
	if r["sell_count"] != 2 || r["profitable_sells"] != 2 || r["closed_cycles"] != 1 || r["cycle_win_rate"] != float64(0) || r["mean_loss"] != float64(13) || r["payoff_ratio"] != nil {
		t.Fatalf("partial sales %v", r)
	}
}

func TestFlatRemovalAndOpen(t *testing.T) {
	fills := []Fill{
		{Index: 0, Code: "A", Quantity: 1, Side: "BUY", Price: 10},
		{Index: 0, Code: "D", Quantity: 1, Side: "BUY", Price: 10},
		{Index: 1, Code: "A", Quantity: 1, Side: "SELL", Price: 10},
		{Index: 1, Code: "B", Quantity: 1, Side: "BUY", Price: 10},
	}
	days := []Day{{MV: map[string]float64{"A": 10, "D": 10}}, {MV: map[string]float64{"B": 10}}}
	a := Attribute(fills, days, -10)
	if a["non_sale_removals"] != 1 || a["open_positions"] != 1 || a["sell_count"] != 1 || a["closed_cycles"] != 1 || a["cycle_win_rate"] != float64(0) || a["profit_factor"] != nil {
		t.Fatal(a)
	}
	if a["profit_factor_reason"] != "NO_LOSING_CYCLES" {
		t.Errorf("missing denominator explanation: %v", a["profit_factor_reason"])
	}
	empty := Attribute(nil, []Day{{}}, 0)
	if empty["cycle_win_rate"] != nil || empty["cycle_win_rate_reason"] != "NO_CLOSED_CYCLES" || empty["win_rate_reason"] != "NO_SALES" {
		t.Fatal("missing no-sample reasons", empty)
	}
}
