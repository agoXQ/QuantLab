package variable

import "strings"

const (
	MainNetInflow  = "MAIN_NET_INFLOW"
	MainInflowRate = "MAIN_INFLOW_RATE"
	DailyTurnover  = "DAILY_TURNOVER"
	DailyPETTM     = "DAILY_PE_TTM"
	DailyPB        = "DAILY_PB"
	DailyFloatCap  = "DAILY_FLOAT_CAP"
	DailyPctChange = "DAILY_PCT_CHANGE"
)

func IsDailyField(name string) bool {
	switch strings.ToUpper(name) {
	case MainNetInflow, MainInflowRate, DailyTurnover, DailyPETTM, DailyPB, DailyFloatCap, DailyPctChange:
		return true
	}
	return false
}
