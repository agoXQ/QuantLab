# research-core-release Specification

## Purpose
让研究者在不迁移数据库的条件下使用持仓卖出规则、公式依赖检查、可追溯费用与缺失行情诊断，并保持历史结果兼容。

## Requirements

### Requirement: 可独立发布的研究能力
平台 SHALL 保留已上线本金、鉴权及历史结果，并按已验证边界交付。
#### Scenario: AC-01
- **WHEN** 核对研究交付范围
- **THEN** 解决七处冲突，保留已发布本金与签名。
#### Scenario: AC-02
- **WHEN** 核对研究交付范围
- **THEN** 核对六服务实际来源，不能确认的服务不得覆盖。
#### Scenario: AC-03
- **WHEN** 核对研究交付范围
- **THEN** 排除强制迁移和补历史依赖，保证旧请求兼容。
#### Scenario: AC-04
- **WHEN** 核对研究交付范围
- **THEN** 优先接入 FILTER、兼容提示、持仓与费用。无有效状态时明确拒绝，禁止伪造数据。
#### Scenario: AC-05
- **WHEN** 核对研究交付范围
- **THEN** 核对缺失诊断和研究留痕可交付边界，失败不产生虚构任务。
#### Scenario: AC-06
- **WHEN** 核对研究交付范围
- **THEN** 前后端、历史结果与回退验证。通过后发布合格子集，保留未完成项。
