package backtestjob

import (
	"time"

	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
)

// HistoricalStampDutyVersion identifies this immutable A-share sell-side schedule.
// A different coverage window or rate table requires a separate version.
const HistoricalStampDutyVersion = "cn-a-duty-20261216.1"

func ValidStampDutyRange(start, end time.Time) bool {
	return !end.Before(start) && start.Format(time.DateOnly) >= "2020-01-01" && end.Format(time.DateOnly) < "2026-12-17"
}

func (c Config) validDuty(start, end time.Time) bool {
	switch c.StampDutyMode {
	case "", "fixed":
		return c.StampDutyVersion == ""
	case "historical":
		return c.StampDutyVersion == HistoricalStampDutyVersion && c.StampDutyRate == 0 && ValidStampDutyRange(start, end)
	default:
		return false
	}
}

// SellDutyRate uses the exchange date of the fill, not the preceding signal.
func (c Config) SellDutyRate(day time.Time) (float64, error) {
	if !c.validDuty(day, day) {
		return 0, bterr.ErrInvalidConfig
	}
	if c.StampDutyMode != "historical" {
		return c.StampDutyRate, nil
	}
	if day.Format(time.DateOnly) < "2023-08-28" {
		return 0.001, nil
	}
	return 0.0005, nil
}
