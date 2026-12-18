## Why
已上线退市数据仍有两只证券缺一天估值。需严格利用相邻报价、派现事件、复权变化和停牌旁证恢复全样本，避免成交量污染、放宽全局限制或破坏已有凭证。
## What Changes
新增 retired-halts。离线规范化两类停牌，并按摘要隔离新版文件。
## Capabilities
### New Capabilities
- retired-halts
## Impact
只涉及 Backtest 与只读数据包。不改真实行情或旧报告。
