package replaydata

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"
)

const RunStart = "run_start_v1"

// FilterRun belongs to one replay attempt or one private copy of a forward
// checkpoint. Only successfully committed closes become visible to a worker.
type FilterRun struct {
	Keep          int
	mu            sync.Mutex
	Version       int
	Start, Digest string
	States        map[string]*FilterState
}
type FilterState struct {
	Period, Remaining int
	Permanent         bool
	Last              string
	Outputs           []FilterOutput
}
type FilterOutput struct {
	Day   string
	Value int8
}

func NewFilterRun(start, digest string) *FilterRun {
	return &FilterRun{Version: 1, Start: start, Digest: digest, States: map[string]*FilterState{}}
}
func (r *FilterRun) Check(start, digest string) error {
	if r == nil || r.Version != 1 || r.Keep < 0 || r.Start != start || r.Digest != digest || digest == "" || r.States == nil {
		return errors.New("FILTER checkpoint mismatch")
	}
	if _, err := time.Parse(time.DateOnly, start); err != nil {
		return err
	}
	for _, s := range r.States {
		if s == nil || s.Period < 0 || s.Remaining < 0 || s.Remaining > s.Period || s.Permanent && s.Period != 0 || len(s.Outputs) == 0 || s.Last != s.Outputs[len(s.Outputs)-1].Day {
			return errors.New("invalid FILTER checkpoint")
		}
		prev := ""
		for _, v := range s.Outputs {
			if v.Day < start || v.Day <= prev || v.Value < -1 || v.Value > 1 {
				return errors.New("invalid FILTER result")
			}
			prev = v.Day
		}
	}
	return nil
}

type filterKey struct{}

func WithFilters(ctx context.Context, r *FilterRun) context.Context {
	return context.WithValue(ctx, filterKey{}, r)
}
func Filters(ctx context.Context) *FilterRun { r, _ := ctx.Value(filterKey{}).(*FilterRun); return r }

// FilterStep is independent of order submission and fill outcomes. -1 means
// an outer expression has no usable input yet.
func FilterStep(remaining int, permanent bool, n int, x float64) (int, bool, int8) {
	if permanent {
		return 0, true, 0
	}
	known := !math.IsNaN(x) && !math.IsInf(x, 0)
	if remaining > 0 {
		if !known {
			return remaining - 1, false, -1
		}
		return remaining - 1, false, 0
	}
	if !known {
		return 0, false, -1
	}
	if x == 0 {
		return 0, false, 0
	}
	return n, n == 0, 1
}

// Evaluate consumes only today's sample. Earlier timestamps align committed
// outputs for outer REF/MA calls. Repeated section passes read the same value.
func (r *FilterRun) Evaluate(key, day string, n int, x float64, times []time.Time, keep int) ([]float64, error) {
	out := make([]float64, len(times))
	for i := range out {
		out[i] = math.NaN()
	}
	if len(times) == 0 || day < r.Start || times[len(times)-1].Format(time.DateOnly) != day {
		return out, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Keep > 0 {
		keep = r.Keep
	}
	s := r.States[key]
	if s == nil {
		s = &FilterState{Period: n}
		r.States[key] = s
	}
	if s.Period != n || day < s.Last {
		return nil, errors.New("FILTER period or close out of sequence")
	}
	if day > s.Last {
		var value int8
		s.Remaining, s.Permanent, value = FilterStep(s.Remaining, s.Permanent, n, x)
		s.Last = day
		s.Outputs = append(s.Outputs, FilterOutput{day, value})
		if len(s.Outputs) > max(1, keep) {
			s.Outputs = s.Outputs[len(s.Outputs)-max(1, keep):]
		}
	}
	for i, j := len(times)-1, len(s.Outputs)-1; i >= 0 && j >= 0; i-- {
		d := times[i].Format(time.DateOnly)
		for j >= 0 && s.Outputs[j].Day > d {
			j--
		}
		if j >= 0 && s.Outputs[j].Day == d {
			if s.Outputs[j].Value >= 0 {
				out[i] = float64(s.Outputs[j].Value)
			}
			j--
		}
	}
	return out, nil
}
