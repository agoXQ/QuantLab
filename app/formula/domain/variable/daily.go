package variable

import "strings"

const (
	MainNetInflow           = "MAIN_NET_INFLOW"
	MainInflowRate          = "MAIN_INFLOW_RATE"
	DailyTurnover           = "DAILY_TURNOVER"
	DailyPETTM              = "DAILY_PE_TTM"
	DailyPB                 = "DAILY_PB"
	DailyFloatCap           = "DAILY_FLOAT_CAP"
	DailyPctChange          = "DAILY_PCT_CHANGE"
	DailyVolumeRatio        = "DAILY_VOLUME_RATIO"
	DailyFreeTurnover       = "DAILY_FREE_TURNOVER"
	DailyTotalShares        = "DAILY_TOTAL_SHARES"
	DailyFloatShares        = "DAILY_FLOAT_SHARES"
	DailyFreeShares         = "DAILY_FREE_SHARES"
	DailyDividendYieldTTM   = "DAILY_DIVIDEND_YIELD_TTM"
	DailyTotalCap           = "DAILY_TOTAL_CAP"
	DailyPSTTM              = "DAILY_PS_TTM"
	SuperLargeNetInflow     = "SUPER_LARGE_NET_INFLOW"
	LargeNetInflow          = "LARGE_NET_INFLOW"
	MediumNetInflow         = "MEDIUM_NET_INFLOW"
	SmallNetInflow          = "SMALL_NET_INFLOW"
	DailyInnerVolume        = "DAILY_INNER_VOLUME"
	DailyOuterVolume        = "DAILY_OUTER_VOLUME"
	DailyUpperLimit         = "DAILY_UPPER_LIMIT"
	DailyLowerLimit         = "DAILY_LOWER_LIMIT"
	DailyHitUpperLimit      = "DAILY_HIT_UPPER_LIMIT"
	DailyClosedAtUpperLimit = "DAILY_CLOSED_AT_UPPER_LIMIT"
	DailyHitLowerLimit      = "DAILY_HIT_LOWER_LIMIT"
	DailyClosedAtLowerLimit = "DAILY_CLOSED_AT_LOWER_LIMIT"
	DailyIsST               = "DAILY_IS_ST"
	DailyHasSuspension      = "DAILY_HAS_SUSPENSION"
)

var dailyFields = map[string]string{
	MainNetInflow:           "主力净流入额（元）",
	MainInflowRate:          "主力净流入占比（%）",
	DailyTurnover:           "日换手率（%）",
	DailyPETTM:              "滚动市盈率（倍）",
	DailyPB:                 "日市净率（倍）",
	DailyFloatCap:           "流通市值（元）",
	DailyPctChange:          "日涨跌幅（%）",
	DailyVolumeRatio:        "量比（倍）",
	DailyFreeTurnover:       "自由流通换手率（%）",
	DailyTotalShares:        "总股本（股）",
	DailyFloatShares:        "流通股本（股）",
	DailyFreeShares:         "自由流通股本（股）",
	DailyDividendYieldTTM:   "滚动股息率（%）",
	DailyTotalCap:           "总市值（元）",
	DailyPSTTM:              "滚动市销率（倍）",
	SuperLargeNetInflow:     "超大单净流入（元）",
	LargeNetInflow:          "大单净流入（元）",
	MediumNetInflow:         "中单净流入（元）",
	SmallNetInflow:          "小单净流入（元）",
	DailyInnerVolume:        "内盘成交量（股）",
	DailyOuterVolume:        "外盘成交量（股）",
	DailyUpperLimit:         "当日涨停价（元，未复权）",
	DailyLowerLimit:         "当日跌停价（元，未复权）",
	DailyHitUpperLimit:      "盘中触及涨停（1/0）",
	DailyClosedAtUpperLimit: "收盘封住涨停（1/0）",
	DailyHitLowerLimit:      "盘中触及跌停（1/0）",
	DailyClosedAtLowerLimit: "收盘封住跌停（1/0）",
	DailyIsST:               "当日在 ST 名单中（1/0）",
	DailyHasSuspension:      "当日有停牌记录（1/0，仅对有日 K 线的交易日求值）",
}

func IsDailyField(name string) bool {
	_, ok := dailyFields[strings.ToUpper(name)]
	return ok
}

func ListDailyFields() []VariableDefinition {
	definitions := make([]VariableDefinition, 0, len(dailyFields))
	for name, description := range dailyFields {
		definitions = append(definitions, VariableDefinition{
			Name: name, VarType: TypeSeries, Category: "DaoShare", Description: description,
		})
	}
	return definitions
}
