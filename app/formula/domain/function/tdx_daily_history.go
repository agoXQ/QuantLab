package function

import "time"

const RefDate = "REFDATE"

func RefDateDefinition() FunctionDefinition {
	return FunctionDefinition{
		Name: RefDate, Category: CategoryTimeSeries, ReturnType: TypeSeries,
		Description:      "按 DATE 的交易日编码引用 X。目标日在当前样本之后、超出已加载历史或无日线时返回未知。",
		DataDependencies: []string{"daily_price"},
		Args: []ArgDef{
			{Name: "series", ArgType: TypeSeries, Required: true},
			{Name: "date", ArgType: "Numeric", Required: true},
		},
	}
}

func TDExchangeDate(t time.Time) int {
	year, month, day := t.Date()
	return (year-1900)*10000 + int(month)*100 + day
}

// TDXDailyHistory exposes past-only operations in the daily compatibility profile.
func TDXDailyHistory() []FunctionDefinition {
	defs := []FunctionDefinition{RefDateDefinition()}
	entries := []struct {
		name, description string
		params            []string
	}{
		{"REFV", "按交易周期引用历史值。目标不存在时返回未知。", []string{"offset"}},
		{"TFILT", "保留起止交易日（含端点）内的数据。两个分时参数均须为 0。", []string{"start", "start_time", "end", "end_time"}},
		{"BARSLASTS", "倒数第 N 次条件成立距离当前的周期数。", []string{"n"}},
		{"BARSSINCEN", "最近 N 根中第一次条件成立距离当前的周期数。", []string{"n"}},
		{"BARSSINCE", "第一次条件成立距离当前的周期数。", nil},
		{"BARSLASTCOUNT", "截至当前连续满足条件的周期数。", nil},
		{"HOD", "当前值在 N 根内由高到低的名次。", []string{"n"}},
		{"LOD", "当前值在 N 根内由低到高的名次。", []string{"n"}},
		{"HHVLLV", "求历史区间的最高值（T=0）或最低值（T=1）。", []string{"t", "older", "newer"}},
		{"MULAR", "求最近 N 根的乘积。N=0 需要覆盖首个有效样本。", []string{"n"}},
		{"SUMBARS", "从当前向前累加达到目标所需的周期数，完整历史不足时取已覆盖周期数。", []string{"target"}},
		{"SUMBARSX", "从当前向前累加达到目标所需的周期数，未达到时返回未知。", []string{"target"}},
		{"TOPRANGE", "当前值在最近多少根内为最大值。", nil},
		{"LOWRANGE", "当前值在最近多少根内为最小值。", nil},
		{"FINDHIGH", "向前偏移 N 根的 M 根窗口内第 T 个最高值。", []string{"n", "m", "t"}},
		{"FINDHIGHBARS", "窗口内第 T 个最高值距当前的周期数。", []string{"n", "m", "t"}},
		{"FINDLOW", "向前偏移 N 根的 M 根窗口内第 T 个最低值。", []string{"n", "m", "t"}},
		{"FINDLOWBARS", "窗口内第 T 个最低值距当前的周期数。", []string{"n", "m", "t"}},
	}
	for _, entry := range entries {
		args := []ArgDef{{Name: "x", ArgType: TypeSeries, Required: true}}
		for _, name := range entry.params {
			args = append(args, ArgDef{Name: name, ArgType: "Numeric", Required: true})
		}
		defs = append(defs, FunctionDefinition{
			Name: entry.name, Category: CategoryTimeSeries, ReturnType: TypeSeries,
			Description: entry.description, Args: args,
		})
	}
	return defs
}

var tdxDailyHistoryNames = func() map[string]bool {
	names := make(map[string]bool)
	for _, def := range TDXDailyHistory() {
		names[def.Name] = true
	}
	return names
}()

func IsTDXDailyHistory(name string) bool { return tdxDailyHistoryNames[name] }

// TDXZeroWindow identifies legacy names that gain a zero window in TDX mode.
func TDXZeroWindow(name string) bool {
	switch name {
	case "SUM", "HHV", "LLV", "HHVBARS", "LLVBARS":
		return true
	}
	return false
}

func NeedsTDXHistoryStart(name string) bool {
	switch name {
	case RefDate, "REFV", "BARSSINCE", "BARSSINCEN", "BARSLASTS", "BARSLASTCOUNT", "HOD", "LOD", "HHVLLV",
		"MULAR", "SUMBARS", "SUMBARSX", "TOPRANGE", "LOWRANGE", "FINDHIGH", "FINDHIGHBARS", "FINDLOW", "FINDLOWBARS":
		return true
	}
	return TDXZeroWindow(name)
}
