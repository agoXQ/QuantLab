## Why

七个分支各自覆盖同一服务，逐包安装会丢失之前的改动。用户已验收后端 7b60ec0e2ae953e4ab64b11446831445f4ad9817、前端 e876e07fe9d45f3c9a91fcc7c74ca3d823766962，要求以一个变更上线。

## What Changes

- 仅绑定已验收的七项功能、生产配置生成修复、双 Worker 和回测 Grafana 看板，保留已上线的模拟账户结算。
- 不新增产品能力、权限、资源配置或历史账务操作。#54、#61 逐笔对账仍受权限阻塞。

## Capabilities

### New Capabilities

- integrated-replay-delivery 统一交付与验证

## Impact

QuantLab、QuantLab-FE、三库增量脚本及现有监控栈。原变更为 fix-replay-snapshot-isolation、expose-research-failure-reasons、fix-backtest-failure-quota、improve-performance-metrics、improve-experiment-comparability、optimize-wide-market-replay、extend-mcp-research-evidence。
