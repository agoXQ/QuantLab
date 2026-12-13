package series

import (
	"fmt"
	"time"
)

// StringValue separates a present empty string from a missing observation.
type StringValue struct {
	Text  string
	Valid bool
}

type StringSeries struct {
	timestamps []time.Time
	values     []StringValue
}

func NewStringSeries(timestamps []time.Time, values []StringValue) (*StringSeries, error) {
	if len(timestamps) != len(values) {
		return nil, fmt.Errorf("series: timestamps and string values length mismatch")
	}
	return &StringSeries{
		timestamps: append([]time.Time(nil), timestamps...),
		values:     append([]StringValue(nil), values...),
	}, nil
}

func (s *StringSeries) Len() int                { return len(s.values) }
func (s *StringSeries) TimeAt(i int) time.Time  { return s.timestamps[i] }
func (s *StringSeries) At(i int) StringValue    { return s.values[i] }
func (s *StringSeries) Timestamps() []time.Time { return append([]time.Time(nil), s.timestamps...) }

func (s *StringSeries) Last() StringValue {
	if s.Len() == 0 {
		return StringValue{}
	}
	return s.values[s.Len()-1]
}
