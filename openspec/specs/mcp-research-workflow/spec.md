# mcp-research-workflow Specification

## Purpose
让远程 MCP 客户端在没有本地技能包的情况下发现研究工具参数、按授权安全续期，并在限定时间内完成回测数据核验，保留用户确认与重复请求保护。

## Requirements

### Requirement: 有界回测
服务 SHALL 在预检和创建时核验数据并保持幂等。

#### Scenario: AC-1.1 慢查询
- **WHEN** 合法行情核验超过两秒但未超过专项预算
- **THEN** 允许完成核验，缺失或变化仍拒绝提交

### Requirement: 自描述研究工具
MCP SHALL 提供策略和回测嵌套字段与有效示例。

#### Scenario: AC-1.2 无本地技能
- **WHEN** 授权客户端读取工具与指引
- **THEN** 能构造含完整 V2 计划的可预览草稿及比较请求

### Requirement: 资源绑定续期
授权服务 SHALL 只在原客户端原资源及有效授权范围内轮换刷新令牌。

#### Scenario: AC-1.3 续期
- **WHEN** 客户端刷新单资源授权
- **THEN** 允许合法续期，拒绝错配、撤销及重放
