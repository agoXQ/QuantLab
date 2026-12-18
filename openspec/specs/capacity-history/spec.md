# capacity-history Specification

## Purpose
按证券和日期核实行情历史输入，建立可失效的预检聚合，保持正式回测与历史证据可核查。使用独立表空间处理行情修订增长并在缺盘时阻止数据库启动，保留回退验证记录。

## Requirements

### Requirement: Frozen historical replay
Storage changes SHALL preserve historical data and every verified report.
#### Scenario: Missing disk or stale data
- **WHEN** the assigned disk is missing or a historical input has changed
- **THEN** block startup for missing storage or recompute stale coverage from source
