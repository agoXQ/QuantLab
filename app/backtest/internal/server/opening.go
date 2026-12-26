package server

import "github.com/agoXQ/QuantLab/pkg/replaydata"

func openingSummary(o *replaydata.Opening) fields {
	return openingFields(o, fingerprint(o))
}
func openingFields(o *replaydata.Opening, digest string) fields {
	result := fields{"source": "daoshare.stk_limit", "mode": "historical_open", "verified_bars": o.Checked, "unverified_bars": o.Unknown, "limit_up_opens": o.Up, "limit_down_opens": o.Down, "revision_digest": digest, "warning": "按历史限价与开盘报价重建，非开盘时已发布证明。未核实的证券日不推定涨跌停。计数基于原始请求池。"}
	if o.HistorySHA != "" {
		result["history_sha256"] = o.HistorySHA
	}
	return result
}

// Describe evidence available for this snapshot, including older runs without limits.
func marketWarnings(s *replaydata.Sessions, adjustment string) []string {
	warnings := []string{"停牌仅按已核实记录处理，未核实的行情缺口不能推定为停牌。"}
	if s == nil || s.Opening == nil || s.Opening.Checked == 0 {
		warnings = append(warnings, "未记录有效的历史开盘限价证据，无法确认涨跌停限制覆盖。")
	} else if s.Opening.Unknown > 0 {
		warnings = append(warnings, "部分证券日没有可靠限价，未核实日不推定涨跌停，可能高估成交。")
	}
	if adjustment == "none" {
		warnings = append(warnings, "使用未复权行情，除权除息可能影响信号和收益。")
	} else {
		warnings = append(warnings, "复权口径以任务配置为准，因子未全部跨源核实。")
	}
	return warnings
}
