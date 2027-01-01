package postgres

import (
	"context"

	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// A wide scan finishes all days of one security together. Keep only the
// delta of the four counters, never a second copy of hits or prices.
func counts(o *replaydata.Opening) replaydata.OpeningCounts {
	return replaydata.OpeningCounts{Checked: o.Checked, Unknown: o.Unknown, Up: o.Up, Down: o.Down}
}

func subtract(a, b replaydata.OpeningCounts) replaydata.OpeningCounts {
	a.Checked -= b.Checked
	a.Unknown -= b.Unknown
	a.Up -= b.Up
	a.Down -= b.Down
	return a
}

func bindOpening(ctx context.Context, c *CoverageDetails, strict bool) {
	s := c.SessionsProof
	if s == nil || s.Opening == nil || !currentVenues(ctx) {
		return
	}
	s.VenueVersion = venueVersion(ctx)
	if strict || len(c.MissingCodes) == 0 || c.excludedOpening == (replaydata.OpeningCounts{}) {
		return
	}
	effective := subtract(counts(s.Opening), c.excludedOpening)
	s.Opening.Effective = &effective
}
