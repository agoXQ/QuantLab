# MCP 生产增量发布 · 2026-12-16

目标 https://quantlab.wang，43.139.151.228:22，mcp-1802450-749021e-01。仅此一次，双仓互斥切换。初始状态为准备中。验收与授权见 review.md。
- B 18024504e66dd588996fac0c664ada5068d13591，mcp-1802450.tgz SHA-256 8ca79e5f089e3bb4b6a4f1ab68c90c4c3120b63d107c3bea7ad7a4aee6c5f709。
- F 749021e2ad04340d9ecd1db60d1ec76cbae6bb1a，web-749021e.tgz SHA-256 0f7af089ee6af5fa84f11722f1bf69ac3f0931078ab4f1da4061e5ba1c4cfef2。
- 远端及实测映射 B 020d71f7f183929b23d007ebde826dda6adfecd6。market、gateway 与 ed08f03 breadthfeed 归档及重编逐字节一致，其后仅文档。strategy、backtest、formula 与 ql-center.ShDkJWSx 的原发行包逐字节相同，三服务源码与 ed08f03 逐文件一致，user 重编一致。旧 release-versions 不用作实测。F 81d04316f67af47d053f614183cb74de52296fef，实测 /var/www/quantlab/releases/pages-ed08f03-81d0431-01，入口摘要 6a27900ff81963e2825e29aa1426e1c8b97f0e61e801464c1e9cb817b52e8aef。
- 两仓同一候选测试 1、构建 2。持有 /run/quantlab-release.lock 与 /run/quantlab-install.lock 重读基线和定时任务，重跑远端守卫。备份至 /opt/quantlab/backups/mcp-1802450-749021e-01，对将写入的策略和回测库做 pg_dump 并隔离还原，保留原程序、服务和代理配置、旧 Web 链接。其他库不做迁移。
- 预计短暂重启 market、strategy、backtest、gateway。新建独立 OAuth 库与最小权限角色，策略与回测增量迁移。本机 mTLS 代理，限定 MCP 路径只接受正式域名 HTTPS。新服务先关闭，依次探测发现、未授权访问与健康指标，再启用写入与执行开关，不发放额度。站点原子切换。静态包、分页、健康、OAuth、登录边界均需验证。
- 失败停止，先关新入口，保留撤权查单与后台恢复。核清未决命令与任务后回切链接、旧进程和配置，复查健康，保留新增库表与密钥，禁止整库覆盖现有业务。

## 生产回执

2026-12-16T00:50:00+08:00 mcp-1802450-749021e-01 CUTOVER_OK。两仓在执行锁内复拉 dev 与生产检查通过。saved.sha256 校验成功，临时无网络容器试恢复分别 4、8 张业务表，恢复副本试迁移通过。正式初装完成。备份 saved 保留。线上 Nginx 1.18 两次 nginx -t 成功，四个本地 TLS 端点拒绝非许可方法，服务进程与交付文件一致。启用 MCP、保存、对话框、比较与执行，compute_limits 为 0 条。内部证书到期时间 2027-06-13 16:49:38 UTC，须提前协调轮换。

Web /var/www/quantlab/releases/mcp-1802450-749021e-01 入口 a2853b72631eff2a2e038076c320f0f604b8b80f9624d7435e270f1db5c29142。外网 HTML、rc.2 整包与构建文件逐字节一致。元数据、健康、dashboard 与股票两页各 12 条通过，MCP 未授权和 grants 401、外来 Origin 403。未使用生产账号写策略、开回测、实测客户端或做性能测试。

|运行服务|SHA-256|
|---|---|
|market|e9e844906c8a70f1cb0e80d0784cd86840c11844348c4945267ac751aefb3e5f|
|gateway|899376995ef5d4dbebf6ef1b921e6f4547245a2b13607e00b7f919ab81ff8e15|
|mcp|d99a3991a4a6a9bf53b997215db7930ad6e9d4f9dd86119a326af586c700ccf3|
|strategy|a72c34a29fbaabd2859da41d58fde67ea37b97aafdc06783422ed0764b9b0ae6|
|backtest|2390d568c3ef1baa97a9b7039cf6c0af077e45622fa245c6edb2c7a5c5ffca8d|

生产备份目录设备 64514、inode 1310841。仅清理其下 stage 1310868 与上传副本 1310865、1310866，剩余 19567370240 → 20164665344 字节。清理后服务仍 active，健康 ok。开发机仅清理 /private/tmp/ql16-live.k8pCf6 16777234:22812640，剩余 20787081216 → 21689937920 字节。保留验收证据 /private/tmp/add-quantlab-mcp-skills-1802450-749021e 16777234:22816126。封存后按顺序快进两仓 dev，再单独提交正式规格和归档，核验后释放绑定。
