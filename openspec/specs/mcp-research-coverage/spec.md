# mcp-research-coverage Specification

## Purpose
为研究回测提供可复核的开市日证据和明确的固定股票池，保证预检、提交及执行范围一致，并在授权刷新遇到并发请求时保留令牌轮换与重放保护。

## Requirements

### Requirement: 日历核验
系统 SHALL 核对休市证据并拒绝未解释缺失。

#### Scenario: AC-2.1 日历只存开市日
- **WHEN** 存在逐日交易所日历
- **THEN** 仅在开市记录完全一致时接受休市证据

### Requirement: 显式样本
预检 SHALL 保留用户明确选择的股票池。

#### Scenario: AC-2.2 提交
- **WHEN** 客户端指定股票池
- **THEN** 冻结同一范围，非法输入不得退回全市场

### Requirement: 竞争刷新
刷新服务 SHALL 区分在途竞争与事后重放。

#### Scenario: AC-2.3 同一刷新令牌竞争
- **WHEN** 行锁已被刷新事务持有
- **THEN** 竞争者收到重试提示且不获取令牌，完成后重放仍撤销
