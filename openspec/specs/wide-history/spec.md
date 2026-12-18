# wide-history Specification

## Purpose
核实历史停牌与上市区间，确保回测依据可复核。每份报告均保留对应数据版本，区分已核验停牌、缺少行情与区间外证券，避免用今日上市状态覆盖历史持仓和既有报告。

## Requirements

### Requirement: Frozen history
The service SHALL apply only verified historical evidence to the selected immutable universe version.
#### Scenario: Missing evidence
- **WHEN** any required session remains unresolved
- **THEN** exclude and disclose that symbol without rewriting prior reports
