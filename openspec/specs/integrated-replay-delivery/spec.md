# integrated-replay-delivery Specification

## Purpose
将七项回测能力、双 Worker 与监控作为同一已验收版本交付，避免分项部署互相覆盖，并在切换失败时保护回测结果、额度流水与模拟账户结算。

## Requirements

### Requirement: AC-1.1 七项同版交付

系统 SHALL 满足下列交付约束。

#### Scenario: 七项同版交付

- **WHEN** 运维检查待发布版本
- **THEN** 两仓交付内容与验收树一致，快照、失败额度、诊断、收益指标、可比性、全市场调度与明细权限均可核对，保留模拟账户结算和入口

### Requirement: AC-1.2 双 Worker 与监控

系统 SHALL 满足下列交付约束。

#### Scenario: 双 Worker 与监控

- **WHEN** 用户提交两项可并发回测
- **THEN** 单实例配置为两个 Worker，保留生产缓冲 16、超时 600 秒和 Go 限额，Grafana 回测看板可读取排队、工作槽和终态数据

### Requirement: AC-1.3 阻止不一致切换

系统 SHALL 满足下列交付约束。

#### Scenario: 阻止不一致切换

- **WHEN** 版本漂移、恢复点不可用或验证失败
- **THEN** 停止扩大切换范围，记录实际版本，保留账户结算、回测结果和额度流水，按已授权回滚方案恢复
