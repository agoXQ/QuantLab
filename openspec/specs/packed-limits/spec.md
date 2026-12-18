# packed-limits Specification

## Purpose
全市场历史开盘撮合需要按证券身份、日期和原始版本区分限价证据，确保新签名使用补充数据的同时不改变此前已冻结的研究任务及其报告。

## Requirements

### Requirement: 紧凑历史限价
回测 SHALL 只在新的全市场研究模式签名中选用已核验的补充限价，旧签名保持原语义。
#### Scenario: AC-01
- **WHEN** 下限为零
- **THEN** 不形成开盘交易限制
#### Scenario: AC-02
- **WHEN** 主来源已撤回日期或旧签名无新增文件
- **THEN** 不使用补充记录
