## Why
MCP 预检固定 100 万元。完整配置候选强制读取线上空基准表，可能阻断旧流程。
## What Changes
仅增加可选本金，沿用原有基准和行情校验、预检冻结、确认与幂等。
## Capabilities
### New Capabilities
- mcp-capital
## Impact
仅 MCP 和 backtest 两程序，私有 gRPC 兼容。排除网关、前端、补数及迁移。
