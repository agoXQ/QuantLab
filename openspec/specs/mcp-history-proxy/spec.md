# mcp-history-proxy Specification

## Purpose
内部研究代理需要允许完整的覆盖预检和签名校验执行到服务端规定的时限，并保持现有双向证书校验、精确路由和默认拒绝规则。

## Requirements

### Requirement: 研究回测长请求
内部代理 SHALL 对预检与签名提交设置 180 秒读取超时。
#### Scenario: AC-01
- **WHEN** 配置研究回测代理
- **THEN** 仅 Preflight 和 CreateFromPreview 两个精确路由获得 180 秒时限
