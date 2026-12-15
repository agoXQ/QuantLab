## Why
生产日历仅存开市日，默认股票池缺失历史资料，Codex 并发刷新疑似重复消费令牌。
## What Changes
mcp-research-coverage 扩展日历验证和显式股票池，隔离并发刷新。仅 Backtest 与 MCP。
