# sustained-replay Specification

## Purpose
持续全市场回测需要让长任务获得可控执行时间，预热热门窗口，按历史成员与行情证据核验每个样本，并保留此前已冻结的签名和报告。

## Requirements

### Requirement: 持续全市场研究
平台 SHALL 支持有界长任务、预热与历史证据冻结。
#### Scenario: 全池回测
- **WHEN** 两个已核验版本以十万元发起六年研究
- **THEN** 系统自动预热、重新验证提交证据、按可验证历史边界执行并对照原报告
#### Scenario: 数据变化
- **WHEN** 来源更新或身份冲突
- **THEN** 不复用失效证据，不覆盖旧报告，不把未知状态当作停牌
