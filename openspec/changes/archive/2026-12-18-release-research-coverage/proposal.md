## Why
用户在小股票池因少量缺失无法提交，在多年市场研究中遇到请求超时。需要让缺口及排除影响可解释，长任务可查询，并维持签名与历史兼容。
## What Changes
- 研究模式按整股排除，提供全市场长查询处理及可用证据范围内的研究增强。
## Capabilities
### New Capabilities
- research-coverage-delivery
## Impact
优先部署可独立回退的 MCP 和 Backtest，验证证据、空间及历史结果，不操作数据库备份。
