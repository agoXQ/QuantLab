## Why

让站点负责人独立指定额度管理员，按账号控制 MCP 回测资源。会员、认证、创作者等级和账号状态均不授予管理权限。

## What Changes

新增 mcp-quota-admin，涉及站内受限页面、Gateway 身份校验、MCP 额度及审计。依赖默认日额度变更。管理操作不向 Agent 暴露。
