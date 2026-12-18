"""Compare two complete MCP reports. Keep fractional returns in decimal units."""
from decimal import Decimal


def compare(a, b):
    for key in ("initial_capital", "start", "end", "adjustment", "benchmark",
                "execution_mode", "commission_rate", "slippage_rate",
                "max_position_count", "data_quality_mode", "rebalance_frequency"):
        if a["config"].get(key) is None or a["config"][key] != b["config"].get(key):
            raise ValueError(key)
    for key in ("strategy_id", "version_id"):
        if not a.get(key) or a[key] != b.get(key):
            raise ValueError(key)
    return {k: str(Decimal(b["metrics"][k]["value"]) - Decimal(a["metrics"][k]["value"]))
            for k in ("total_return", "max_drawdown")}
