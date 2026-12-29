package marketingest

import (
	"math"
	"testing"
)

func quoteValue(v float64) *float64 { return &v }

func TestStockBars(t *testing.T) {
	days := []stockQuote{
		{Date: "2024-01-31", Open: 10, High: 12, Low: 9, Close: 11, Volume: quoteValue(2), Amount: quoteValue(20)},
		{Date: "2024-02-01", Open: 11, High: 14, Low: 10, Close: 13, Volume: quoteValue(3), Amount: quoteValue(36)},
	}
	calc := func(period string, cal map[string]bool) []stockBar {
		t.Helper()
		bars, err := stockBars(days, nil, period, "none", "2024-02-01", 0, cal)
		if err != nil {
			t.Fatal(err)
		}
		return bars
	}
	bars := calc("week", map[string]bool{"2024-02-02": true})
	if len(bars) != 1 {
		t.Fatal(bars)
	}
	b := bars[0]
	if b.PeriodStart != "2024-01-29" || b.FirstDate != "2024-01-31" || b.TradeDate != "2024-02-01" || b.Completion != "open" ||
		b.Open != 10 || b.High != 14 || b.Low != 9 || b.Close != 13 || *b.Volume != 5 || *b.Amount != 56 ||
		b.Previous != nil || b.Change != nil || b.Amplitude != nil {
		t.Fatal(b)
	}
	if bars = calc("month", nil); len(bars) != 2 || bars[0].Completion != "closed" || bars[1].Completion != "unknown" || *bars[1].Previous != 11 {
		t.Fatal(bars)
	}
	days[0].Amount = nil
	if b = calc("week", nil)[0]; b.Amount != nil || *b.Volume != 5 || b.Completion != "unknown" {
		t.Fatal(b)
	}
	days[0].Amount = quoteValue(20)
	days[1].Volume = nil
	if b = calc("week", map[string]bool{"2024-02-02": false, "2024-02-03": false, "2024-02-04": false})[0]; *b.Amount != 56 || b.Volume != nil || b.Completion != "closed" {
		t.Fatal(b)
	}
}

func TestStockBarsAdjustment(t *testing.T) {
	days := []stockQuote{
		{Date: "2024-03-04", Open: 9, High: 12, Low: 8, Close: 10, Factor: 1, Volume: quoteValue(2), Amount: quoteValue(20)},
		{Date: "2024-03-06", Open: 5, High: 7, Low: 4, Close: 6, Factor: 2, Volume: quoteValue(3), Amount: quoteValue(36), Previous: quoteValue(7), Change: quoteValue(-14.29)},
	}
	for _, tc := range []struct {
		mode     string
		a, b, ma float64
	}{
		{"none", 10, 6, 8}, {"pre", 5, 6, 5.5}, {"post", 10, 12, 11},
	} {
		bars, e := stockBars(days, nil, "day", tc.mode, "2024-03-06", 2, nil)
		if e != nil || len(bars) != 2 || bars[0].Close != tc.a || bars[1].Close != tc.b || (bars[0].Close+bars[1].Close)/2 != tc.ma || bars[1].RawClose != 6 || *bars[0].Volume != 2 || *bars[1].Amount != 36 {
			t.Fatal(tc, bars, e)
		}
		if tc.mode == "none" {
			if *bars[1].Previous != 7 || *bars[1].Change != -14.29 {
				t.Fatal(bars)
			}
		} else if *bars[1].Previous != tc.a || math.Abs(*bars[1].Change-20) > 1e-9 || *bars[1].Amplitude != 60 {
			t.Fatal(bars)
		}
	}
	bars, e := stockBars(days, &stockQuote{Close: 8, Factor: 1}, "week", "pre", "2024-03-06", 2, map[string]bool{"2024-03-07": true})
	if e != nil || len(bars) != 1 || bars[0].High != 7 || bars[0].Low != 4 || bars[0].Open != 4.5 || bars[0].Close != 6 || *bars[0].Previous != 4 || *bars[0].Change != 50 || *bars[0].Amplitude != 75 || bars[0].Completion != "open" {
		t.Fatal(bars, e)
	}
}
