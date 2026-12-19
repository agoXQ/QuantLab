## 背景与价值
QuantLab 管理员能在 /admin/monitor 看固定指标，手动更新并跳转到 /admin/logs 搜索。新增图表仍需改代码，查看原生 Grafana 需额外连接和登录。让授权管理员从后台使用已部署的 Grafana，并让轻量概览自动刷新。

## 变更能力与影响范围
- 调整 admin-observability，保留原权限组合、概览、快捷搜索、额度页和下钻，增加原生入口与概览刷新控制。
- 新增 admin-grafana，提供受独立权限保护的内嵌及新窗口单点登录、原生看板管理和 Explore。影响 QuantLab-FE、QuantLab Gateway、Nginx 及 Grafana 配置。
- 采用原生能力以复用现有看板、编辑器和数据源。仅放外链无法解决重复登录，另建编辑器将重复实现图表与布局。
