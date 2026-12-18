# research-analysis Specification

## Purpose
基于已冻结的成交与权益曲线提供成本、持仓、交易归因和信号质量分析，标注时间留出的已见样本限制，保持历史报告及访问控制不变，并验证预检与同步保护。

## Requirements

### Requirement: Explain a completed replay
Reports SHALL preserve ownership and immutable inputs, state missing evidence, and separate observed returns from cost estimates.
#### Scenario: Already reviewed holdout
- **WHEN** the user reviews a past period
- **THEN** label the retrospective split and do not claim an independent test
