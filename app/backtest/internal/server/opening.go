package server

import "github.com/agoXQ/QuantLab/pkg/replaydata"

func openingSummary(o *replaydata.Opening) fields {
	return fields{"source": "daoshare.stk_limit", "mode": "historical_open", "verified_bars": o.Checked, "unverified_bars": o.Unknown, "limit_up_opens": o.Up, "limit_down_opens": o.Down, "revision_digest": fingerprint(o), "warning": "按历史限价与开盘报价重建，非开盘时已发布证明。未核实的证券日不推定涨跌停。计数基于原始请求池。"}
}
