package series

import (
	"testing"
	"time"
)

func TestWithValuesPreservesImmutability(t *testing.T) {
	date := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	times := []time.Time{date}
	input := []float64{10}
	s := MustNewSeries(times, input)
	values := []float64{20}
	derived, err := s.WithValues(values)
	if err != nil {
		t.Fatal(err)
	}
	times[0] = time.Time{}
	input[0], values[0] = 99, 99
	derived.Timestamps()[0] = time.Time{}
	derived.Values()[0] = 99
	if s.At(0) != 10 || derived.At(0) != 20 || !derived.TimeAt(0).Equal(date) || !s.AlignedWith(derived) {
		t.Fatal("input or returned slices mutated immutable series")
	}
	if _, err := s.WithValues(nil); err == nil {
		t.Fatal("accepted mismatched values")
	}
	if empty, err := (Series{}).WithValues(nil); err != nil || !empty.Empty() {
		t.Fatal("empty series failed")
	}
}
