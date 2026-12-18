## 背景与价值
前端 origin/dev 的 3f8b9b6 中，账户菜单进入 /admin 后只有 /admin/mcp 额度卡片。deploy/production/logging/README.md 记录的查看流程需要 SSH 转发和 Grafana 登录。管理员发现报错后还要去 Explore 重新选择时段和来源。

## 变更能力与影响范围
新增 admin-observability。QuantLab-FE 扩展后台导航、监控和搜索，QuantLab 提供受权限限制的只读数据。复用现有 Loki、Prometheus 及 dashboards 中的指标口径。单纯外链仍需额外登录，完整开放 Grafana 会扩大查询范围，建议在站内提供常用视图。沿用 mcp-settings 和 mcp-quota-admin 的访问限制和额度行为。未核实生产数据源实时状态。
