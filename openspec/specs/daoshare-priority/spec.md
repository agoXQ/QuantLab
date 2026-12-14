# daoshare-priority Specification

## Purpose
在共享请求额度、运行时间和磁盘空间内优先保障每日增量，先补最近一年的可用数据，再逐批恢复更早的历史。

## Requirements

### Requirement: AC-01 每日更新优先
系统 SHALL 为每日增量保留预算和运行时间。
#### Scenario: 余量不足
- **WHEN** 剩余预算不足或接近增量时窗或磁盘不足
- **THEN** 历史让出资源并保留已完成日期

### Requirement: AC-02 近年优先
系统 SHALL 先处理近一年缺口，每轮六类副图各不超过 120 个交易日。
#### Scenario: 跨年缺口
- **WHEN** 同一数据集近年和更早年份都有未尝试日期
- **THEN** 先处理近年日期，跳过已完成日期

### Requirement: AC-03 缺口处理
系统 SHALL 区分可重试缺口与经核实的无覆盖区间。
#### Scenario: 板块空批
- **WHEN** 上游在连续历史区间无数据
- **THEN** 保留原始状态，避免每日重复请求，独立失败日期仍可补偿
