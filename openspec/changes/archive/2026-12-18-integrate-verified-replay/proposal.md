## Why
已核实的停牌记录与上市区间尚未参与回测，导致预检和持仓估值失真。研究人员需要明确区分收盘后历史重建与原时点已发布的指数数据，并可复核冻结证据。
## What Changes
新预检与执行读取冻结证据，按日校验补数。
## Capabilities
- verified-replay
## Impact
后端 Backtest、市场覆盖、行情维护与 systemd。保留现有任务、原表和备份。
