package indicators

import (
	"math"

	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func refDate(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs(function.RefDate, len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	source, err := asSeries(function.RefDate, 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	target, err := asSeries(function.RefDate, 1, args[1], anchor)
	if err != nil {
		return series.Series{}, err
	}
	if !source.AlignedWith(target) {
		return series.Series{}, fmtAlignError(function.RefDate)
	}

	visible := make(map[float64]float64, source.Len())
	out := make([]float64, source.Len())
	firstDay := math.NaN()
	for i := range out {
		day := source.TimeAt(i)
		if !day.IsZero() {
			date := float64(function.TDExchangeDate(day))
			if math.IsNaN(firstDay) {
				firstDay = date
			}
			visible[date] = source.At(i)
		}
		out[i] = math.NaN()
		date := target.At(i)
		if v, ok := visible[date]; ok {
			out[i] = v
		} else if date < firstDay {
			allowHistory(args[0], i)
		}
	}
	return source.WithValues(out)
}
