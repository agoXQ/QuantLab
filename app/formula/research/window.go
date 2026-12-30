package research

import (
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
)

// The catalogue and the preflight must agree on which bounded calls exist.
// A window adds bars to the longest input, including assigned expressions.
type windowKind uint8

const (
	point windowKind = iota
	rolling
	previous
	change
	offset
	bands
	interval
	extreme
	dateFilter
	dateReference
)

var windows = map[string]windowKind{
	"MA": rolling, "WMA": rolling, "STD": rolling, "AVG": rolling, "SUM": rolling, "COUNT": rolling,
	"HHV": rolling, "LLV": rolling, "HHVBARS": rolling, "LLVBARS": rolling, "BARSSINCEN": rolling,
	"MULAR": rolling, "HOD": rolling, "LOD": rolling, "CCI": rolling, "WR": rolling,
	"EVERY": rolling, "EXIST": rolling, "NDAY": rolling,
	"CROSS": previous, "CROSSDOWN": previous, "TR": previous, "UPDOWN": previous,
	"LONGCROSS": change, "UPNDAY": change, "DOWNNDAY": change, "ROC": change,
	"REF": offset, "REFV": offset,
	"BOLL": bands, "BOLL_MID": bands, "BOLL_UP": bands, "BOLL_DOWN": bands,
	"LAST": interval, "EXISTR": interval, "HHVLLV": interval,
	"FINDHIGH": extreme, "FINDHIGHBARS": extreme, "FINDLOW": extreme, "FINDLOWBARS": extreme,
	"TFILT": dateFilter, "REFDATE": dateReference,
}

const maxBars = 10000

// Unknown or unbounded periods cannot be truncated to the default lookback.
func (kind windowKind) extra(args []ast.Node, end time.Time) (int, string) {
	const invalid = "DEPENDENCY_UNVERIFIED"
	integer := func(i int) (int, bool) {
		if i < 0 || i >= len(args) {
			return 0, false
		}
		x := optimizer.ConstantNumber(args[i])
		if x == nil || x.Value < 0 || x.Value > 9999999 || float64(int(x.Value)) != x.Value {
			return 0, false
		}
		return int(x.Value), true
	}
	last := len(args) - 1
	switch kind {
	case point:
		return 0, ""
	case previous:
		return 1, ""
	case offset:
		if last != 1 {
			return 0, invalid
		}
		if negative(args[1]) {
			return 0, "FUTURE_REFERENCE"
		}
		n, ok := integer(1)
		if !ok {
			return 0, invalid
		}
		return n, ""
	case dateReference:
		d, ok := integer(1)
		if !ok || d < 101 {
			return 0, invalid
		}
		y, m, day := 1900+d/10000, time.Month(d/100%100), d%100
		start := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
		if start.Year() != y || start.Month() != m || start.Day() != day {
			return 0, invalid
		}
		if end.IsZero() {
			return 0, "DATE_RANGE_REQUIRED"
		}
		// A calendar day bound also covers holidays and suspended sessions.
		stop := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
		return max(0, int(stop.Sub(start)/(24*time.Hour))), ""
	case dateFilter:
		a, ok := integer(2)
		b, valid := integer(4)
		if !ok || !valid || a != 0 || b != 0 {
			return 0, invalid
		}
		return 0, ""
	case interval:
		older, ok := integer(last - 1)
		newer, valid := integer(last)
		if !ok || !valid || older <= 0 || older < newer {
			return 0, invalid
		}
		if last == 3 {
			if mode, ok := integer(1); !ok || mode > 1 {
				return 0, invalid
			}
		}
		return older, ""
	case extreme:
		skip, ok := integer(1)
		width, valid := integer(2)
		rank, known := integer(3)
		if !ok || !valid || !known || rank < 1 || rank > width {
			return 0, invalid
		}
		return skip + width - 1, ""
	case bands, rolling, change:
		if kind == bands {
			last = 1
		}
		n, ok := integer(last)
		if !ok || n <= 0 {
			return 0, invalid
		}
		if kind == change {
			return n, ""
		}
		return n - 1, ""
	default:
		return 0, invalid
	}
}
