# mcp-proxy-host Specification

## Purpose
在保持公网域名及 HTTPS 限制的同时，让授权客户端通过反向代理正常初始化并使用本机 MCP 服务。

## Requirements

### Requirement: 可信入口转发
系统 SHALL 在保留现有访问限制的情况下支持官方域名的 MCP 初始化。

#### Scenario: AC-1.1 合法授权
- **WHEN** 已授权客户端通过正式 HTTPS 地址连接
- **THEN** 有状态与无状态连接均通过 Host 检查并可发现授权工具

#### Scenario: AC-1.2 保留限制
- **WHEN** 请求使用非许可域名、明文连接或缺少授权
- **THEN** 拒绝工具访问并保持网页和 OAuth 分流
