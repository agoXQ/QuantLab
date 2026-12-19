package transport

import (
	"encoding/json"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"slices"
)

type peerKey struct{}

func warmupPeers(items []any, i int) []*bt.WarmupPeer {
	key := func(item object) string {
		var opts struct {
			Universe []string `json:"universe"`
			Quality  string   `json:"data_quality_mode"`
		}
		b, _ := json.Marshal(item["options"])
		if json.Unmarshal(b, &opts) != nil {
			return ""
		}
		slices.Sort(opts.Universe)
		b, _ = json.Marshal([]any{item["start"], item["end"], opts})
		return string(b)
	}
	k := key(items[i].(object))
	var out []*bt.WarmupPeer
	for _, raw := range items {
		v := raw.(object)
		if k != "" && key(v) == k {
			out = append(out, &bt.WarmupPeer{StrategyId: positive(v["strategy_id"]), VersionId: positive(v["version_id"])})
		}
	}
	return out
}
