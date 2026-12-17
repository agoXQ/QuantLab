# mcp-capital Specification

## Purpose
允许 MCP 调用者按人民币元指定回测本金，使签名预检、确认、任务和报告使用同一金额，兼容省略本金的旧客户端。

## Requirements

### Requirement: 研究本金一致性
系统 SHALL 使用已确认的实际本金并保留旧请求默认值。
#### Scenario: AC-01 金额校验
- **WHEN** 客户端提交金额
- **THEN** 精确到分，省略取默认值，非法值拒绝
#### Scenario: AC-02 防篡改
- **WHEN** 签名请求改变本金或旧端不确认
- **THEN** 禁止以该请求生成可用确认
#### Scenario: AC-03 执行
- **WHEN** 10 万元预检成功并确认
- **THEN** 任务和报告可核对，重复提交不重复消耗
