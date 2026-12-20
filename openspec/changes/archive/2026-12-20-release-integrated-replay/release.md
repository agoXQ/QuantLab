2026-12-20 生产准备，尚未切换。后端 7b60ec0e2ae953e4ab64b11446831445f4ad9817、前端 e876e07fe9d45f3c9a91fcc7c74ca3d823766962。两仓 origin/dev 96c22e5 / 9b3528a 与线上模拟账户回执一致。按 design.md 加锁复核、备份旧配置与程序、三库隔离还原、增量迁移、切换和冒烟，异常停止并回切，保留新增数据。保持双 Worker 及线上资源、模拟账户。
/private/tmp/ql-release-1220-2149 16777234/29261374 本机构建或测试
/private/tmp/ql-release-1220-2149/test8 16777234/29655106 本机构建或测试
/private/tmp/ql-release-1220-2149/build8 16777234/29658026 本机构建或测试
/private/tmp/ql-release-1220-2149/webtest8 16777234/29660952 本机构建或测试
/private/tmp/ql-release-1220-2149/webbuild8 16777234/29661422 本机构建或测试

## 生产交付成功 · replay-7b60ec0-e876e07-01

2026-12-20 CST。联合锁内两次检查 origin/dev、两仓生产准入、生产进程与配置。22:20:30 核对旧版本，22:21:27 开始行情备份和独立实例流式恢复，期间停止相关调度，保持旧服务可读，写计数相同。22:46:15 比对行情修订、日线与有效索引 327。22:47:17 切换窗口开始，已排空，停止 MCP、回测，再备份与还原两库。任务、成交、报告、模拟账户及账本、命令、审计行数与内容摘要相同。三库隔离实例迁移通过，停市场进程，生产按 market_ingest、0003_mcp、核实 forward、MCP OAuth 迁移，三触发器与角色检查通过。保留历史版本和旧账本。生产备份 /opt/quantlab/backups/replay-7b60ec0-e876e07-01，保留 globals、配置、旧二进制、Web 链接、Nginx、Grafana 数据库及三库恢复点。

|对象|SHA-256|
|---|---|
|行情|a36d5f252a62c67058e454e1b827aecc8a592cc73c2df0ab1994dfd43aff3639|
|回测|21ed7de05726f8447fd10612f693238d43904dd7a7180aaf1ec990d2b2f4b176|
|MCP 库|09329fc37c97a5fafafea09308b9360497161d288951cb417f18dc9fbd3ecf0c|
|backtest|14fcb1a41f15d7eb258571f5ef2fa17f7770adadd3dfcf6d80c10c219695119d|
|market|bcef283bcb758026ef3829a6d6154aba9bd15fb4f58422d022b261144e1ef822|
|mcp|2ef90ba9543135418b693d248e735b626bcbba729f1742b5f11aea0626af05d3|
|gateway|ddb7f470da930555a03792473c28dbbfec611a135f1c198638c8a232f72b1b9e|
|Web 首页|7988f1d267ffebe1f4a0755331802c5afd00565d4cf71805bc09474ab6cea6f1|

22:48:16 SWITCH_OK，SSH 退出 0。/var/www/quantlab/releases/replay-7b60ec0-e876e07-01 64514/2491256。首页与 JS 逐字节相同。健康、监控摘要、MCP 发现、公开赛 200，私有账户匿名 401。配置仅改 Workers=2，Buffer=16、600 秒、GOMAXPROCS=1、GOMEMLIMIT=768MiB，模拟账户开关不变。心跳与 Prometheus 2，Grafana 双组织 21 面板且两数据源实查正常，UID quantlab-backtests。12 个业务服务、12 个计时器，MCP 运行，四个目标进程无重启和关键日志错误，回测 oom_kill=0。MCP 实测 capabilities 返回权限，#54、#61 逐笔仍阻塞。#57 历史失败未回填、未退款。未在生产发起付费回测或五年压力测试。未回切。

### 临时目录清理

锁内复核生产 /opt/quantlab/replay-7b60ec0-e876e07-01 64514/137949 上传解包与 /srv/quantlab-data/replay-7b60ec0-e876e07-01 64528/1703937 隔离实例，核实无挂载、进程、容器及生效链接引用后清除。系统盘可用 17427873792 → 17892327424 B，数据盘 20180553728 → 57048387584 B，健康正常、Worker 2。保留备份和正式版本。本机 /private/tmp/ql-release-1220-2149 下 binaries8 16777234/29670796、build8/package 16777234/29670805 已与 tgz 比对后清理，58345963520 → 58985304064 B。保留工作树、运行记录和归档制品。

### 同步计划

两仓分别推送已验证的原始提交至 dev 并检查可达性，归档仅包括 release-integrated-replay 及对应规格。原七项的分项交付记录不替代集成回执。
