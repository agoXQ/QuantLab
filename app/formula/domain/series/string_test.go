package series

import (
	"testing"
	"time"
)

func TestStringSeriesKeepsAxisAndMissingDistinction(t *testing.T) {
	d0 := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	d1 := d0.AddDate(0, 0, 1)
	dates := []time.Time{d0, d1}
	values := []StringValue{{Text: "", Valid: true}, {}}
	s, err := NewStringSeries(dates, values)
	if err != nil {
		t.Fatal(err)
	}
	dates[0] = d1
	values[0] = StringValue{}
	s.Timestamps()[0] = d1
	if s.Len() != 2 || !s.TimeAt(0).Equal(d0) || s.At(0) != (StringValue{Valid: true}) || s.Last().Valid {
		t.Fatalf("axis or observations changed: %+v", s)
	}
	if _, err := NewStringSeries(dates, values[:1]); err == nil {
		t.Fatal("mismatched strings and trading dates accepted")
	}
}
