package indicators

import (
	"fmt"
	"math"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func tdxFilter(args []domainInd.Arg) (series.Series, error) {
	in, err := windowArgs("FILTER", args, 2)
	if err != nil {
		return series.Series{}, err
	}
	s := in[0]
	n, err := asFloat("FILTER", 1, args[1])
	if err != nil || !finite(n) || n < 0 || n >= float64(math.MaxInt) || float64(int(n)) != n {
		return series.Series{}, fmt.Errorf("FILTER: N must be a nonnegative integer")
	}
	out := unknownSeries(s.Len())
	known := allowHistory(args[0], -1)
	period, cooldown, zeros := int(n), 0, 0
	permanent, started := false, false
	start := 0
	cur := args[0].Filter
	if cur != nil && known {
		cur.Mu.Lock()
		defer cur.Mu.Unlock()
		// Revisions and retroactive adjustments invalidate the previous prefix.
		if cur.Period == period && cur.Input.Len() <= s.Len() {
			start = cur.Input.Len()
			for i := 0; i < start; i++ {
				if !cur.Input.TimeAt(i).Equal(s.TimeAt(i)) || math.Float64bits(cur.Input.At(i)) != math.Float64bits(s.At(i)) {
					start = 0
					break
				}
			}
			if start > 0 {
				copy(out, cur.Output)
				cooldown, zeros, permanent, started, known = cur.Cooldown, cur.Zeros, cur.Permanent, cur.Started, cur.Known
			}
		}
		cur.Advanced += s.Len() - start
		defer func() {
			cur.Input, cur.Output = s, out
			cur.Period, cur.Cooldown, cur.Zeros, cur.Permanent, cur.Started, cur.Known = period, cooldown, zeros, permanent, started, known
		}()
	}
	for i := start; i < len(out); i++ {
		x := s.At(i)
		if permanent {
			out[i] = 0
			continue
		}
		if cooldown > 0 {
			cooldown--
			if finite(x) {
				out[i] = 0
			}
			continue
		}
		if !finite(x) {
			if started {
				known, zeros = false, 0
			}
			continue
		}
		started = true
		if x == 0 {
			out[i] = 0
			zeros++
			if period > 0 && zeros >= period {
				known = true
			}
			continue
		}
		if known {
			out[i] = 1
			cooldown = period
		}
		zeros = 0
		permanent = period == 0
	}
	if last := len(out) - 1; last >= 0 && !finite(out[last]) && finite(s.At(last)) {
		allowHistory(args[0], last)
	}
	return s.WithValues(out)
}

func tdxTradeFilter(name string, directions int) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		in, err := windowArgs(name, args, directions+1)
		if err != nil {
			return series.Series{}, err
		}
		s := in[0]
		value, err := asFloat(name, directions, args[directions])
		if err != nil || !finite(value) || value < 0 || value > float64(directions) || value != float64(int(value)) {
			return series.Series{}, fmt.Errorf("%s: N must select 0 or one of the signal codes", name)
		}
		mode := int(value)
		out := unknownSeries(s.Len())
		if !tdxFromHistory(s, args[0]) {
			return s.WithValues(out)
		}
		position := 0
		started := false
		for i := range out {
			var active [4]bool
			valid := true
			for k := 0; k < directions; k++ {
				v := in[k].At(i)
				valid = valid && finite(v)
				active[k] = finite(v) && v != 0
			}
			if !valid {
				if started {
					// A missing open or close may have changed the position.
					break
				}
				continue
			}
			started = true
			event := 0
			switch position {
			case 1:
				if active[1] {
					event, position = 2, 0
				}
			case -1:
				if active[3] {
					event, position = 4, 0
				}
			default:
				if active[0] && !active[2] {
					event, position = 1, 1
				} else if active[2] && !active[0] {
					event, position = 3, -1
				}
			}
			out[i] = 0
			if mode == 0 || mode == event {
				out[i] = float64(event)
			}
		}
		return s.WithValues(out)
	}
}

func (l *library) registerTDXState() {
	l.register("UPDOWN", tdxDirection)
	l.register("UPNDAY", tdxConsecutive("UPNDAY", 2, 1))
	l.register("DOWNNDAY", tdxConsecutive("DOWNNDAY", 2, -1))
	l.register("NDAY", tdxConsecutive("NDAY", 3, 1))
	l.register("EXISTR", tdxConditionInterval("EXISTR", false))
	l.register("LAST", tdxConditionInterval("LAST", true))
	l.register("ISVALID", tdxIsValid)
	l.register("IFN", tdxIfNot)
	l.register("VALUEWHEN", tdxValueWhen)
	for _, name := range []string{"TDX_EMA", "EXPMA", "EXPMEMA", "MEMA", "DMA", "AMA"} {
		l.register(name, tdxSmooth(name, 2))
	}
	l.register("TMA", tdxSmooth("TMA", 3))
	l.register("SAR", tdxSAR("SAR", false))
	l.register("SARTURN", tdxSAR("SARTURN", true))
	l.register("TDX_FILTER", tdxFilter)
	l.register("TFILTER", tdxTradeFilter("TFILTER", 2))
	l.register("TTFILTER", tdxTradeFilter("TTFILTER", 4))
}

func tdxIsValid(args []domainInd.Arg) (series.Series, error) {
	in, err := windowArgs("ISVALID", args, 1)
	if err != nil {
		return series.Series{}, err
	}
	s := in[0]
	out := make([]float64, s.Len())
	for i := range out {
		if finite(s.At(i)) {
			out[i] = 1
		}
	}
	return s.WithValues(out)
}
