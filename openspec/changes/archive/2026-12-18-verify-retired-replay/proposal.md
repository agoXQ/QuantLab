## Why
全市场六年 206 只退市样本均被排除，复权因子缺少旁证，冷扫描约七十秒，研究者难判断限价和样本变化各自对结果的影响。
## What Changes
新增 retired-replay，按日核验退市原价、停牌、相邻因子与终止持仓。优化预检并报告证据覆盖。
## Capabilities
### New Capabilities
- retired-replay
## Impact
Backtest 及 MCP 回执、扩容盘隔离数据文件，禁止覆盖历史及数据库备份。
