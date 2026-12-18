## Why
系统盘接近安全下限，行情修订明细约十三 GiB 且继续增长。跨六年历史预检的重复行情聚合导致等待过长，用户需要保留原回测并比较六个版本。
## What Changes
专用表空间、可失效历史聚合、核对缺口及六策略正式研究。
## Capabilities
### New Capabilities
- capacity-history
## Impact
生产 PostgreSQL 行情库、Compose 启动和 Backtest 查询。
