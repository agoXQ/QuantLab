# retired-halts Specification

## Purpose
对存在价格或成交量差异的退市停牌证券，需要以多来源、派息及相邻交易日证据约束估值处理，维护新旧冻结文件的独立可复核性。

## Requirements

### Requirement: 有证据的估值例外
平台 SHALL 在双源停牌且重复量或派息价格经过复核后仅补充不可成交的估值。
#### Scenario: 数据存在冲突
- **WHEN** 复核条件不足或签名不匹配
- **THEN** 保持原来排除或拒绝，不回填假成交
