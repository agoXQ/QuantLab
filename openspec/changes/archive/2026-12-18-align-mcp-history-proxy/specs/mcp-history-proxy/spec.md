## ADDED Requirements
### Requirement: 研究回测长请求
内部代理 SHALL 对预检与签名提交设置 180 秒读取超时。
#### Scenario: AC-01
- **WHEN** 配置研究回测代理
- **THEN** 仅 Preflight 和 CreateFromPreview 两个精确路由获得 180 秒时限
