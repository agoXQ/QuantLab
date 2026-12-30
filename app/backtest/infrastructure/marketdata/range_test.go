package marketdata

import (
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"testing"
	"time"
)

func TestBoundedRangeCopy(t *testing.T) {
	p := NewInMemory()
	var src []m.Bar
	d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 99; i >= 0; i-- {
		src = append(src, m.Bar{TradeDate: d.AddDate(0, 0, i), Close: float64(i)})
	}
	p.SetBars("a", src)
	q := m.BarsRequest{StockCodes: []string{"a", "b"}}
	q.Range.Start = d.AddDate(0, 0, 10)
	q.Range.End = d.AddDate(0, 0, 69)
	read := func() []m.Bar {
		r, err := p.LoadBars(t.Context(), q)
		if err != nil || r["b"] != nil {
			t.Fatal(err)
		}
		return r["a"]
	}
	got := read()
	if len(got) != 60 || got[59].Close != 69 {
		t.Fatal(len(got))
	}
	got[0].Close = -1
	if read()[0].Close != 10 {
		t.Fatal("aliased")
	}
	if n := testing.AllocsPerRun(5, func() { read() }); n > 4 {
		t.Fatalf("range allocations %.0f, want <=4", n)
	}
	q.Range.End = d
	if x := read(); len(x) != 0 || x == nil {
		t.Fatal("expected existing empty series")
	}
}
