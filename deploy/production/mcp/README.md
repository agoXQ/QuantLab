# 单机 MCP 增量发布

仅供已批准的 quantlab.wang 首次发布。使用同一已复核快照。业务服务保留原配置与单元。前端保留 VITE_MARKET_BREADTH=true，行情保留 breadthfeed 构建标签。禁止执行全量安装。

1. 运行 python3 test_release.py、sh test-proxy.sh、bash test-bootstrap.sh。后两者使用临时容器。记录安装锁、发布锁、服务摘要、旧 Web 目标与站点配置。核对 PostgreSQL 角色、同名对象、表、活跃任务、备份与试恢复。任一不符即停。
2. 制品内将 `app/mcp/infrastructure/oauth/schema.sql`、`app/backtest/migrations/0003_mcp.sql` 和 `app/backtest/migrations/0006_preflight_delivery.sql` 放在 `bootstrap.sh` 同级。仅初装运行 `bash bootstrap.sh` 创建专用库和角色，策略与回测仅增量迁移。回测库先应用 0003 再应用 0006，确认 `backtest_preflight.delivery` 存在且旧凭证默认为 0。已有 0003 的环境按获批升级计划单独追加 0006，禁止重跑初装脚本覆盖密钥。证书有效 180 天，到期前协调轮换，保留业务密钥与未决回执。
3. 安装 quantlab-mcp.service，在 quantlab@{gateway,strategy,backtest}.service 各自实例的独立 drop-in 引入 EnvironmentFile=/etc/quantlab-mcp/<服务>.env。internal.conf 置于 Nginx http 上下文，public.inc 只在正式 HTTPS server 内 include。先 nginx -t，再重载。独立核验访问日志与非授权请求。禁止将私钥、数据库连接、令牌打包或写入日志。
4. 确认预检迁移已完成，内网代理允许 `PreflightBatch` 和 `AcknowledgePreview`。先更新 market、strategy、backtest，核实各报告读取方、工作进程和回收器均已兼容新证据，再更新独立 mcp 和 gateway，最后原子切换静态站。先用只读发现、拒绝请求及网站回归验证，再依次启用保存、对话框、比较、执行。后台预算表默认空，禁止擅自给用户分配额度。保持同一进程的会话亲和性。
5. 异常立即停止。先关闭新增写入口并保留撤权、恢复和查询。查清未决表单、已受理命令、派发与预留后才允许退回旧进程。静态站回指原链接，恢复原配置与二进制，验证 nginx -t、服务状态、健康接口及旧站分页。保留所有增量表、密钥和操作记录，不覆盖新业务数据。已有任务清理明细后，回滚版本须能读取精简报告证据并保护已确认的预检。保留 `delivery` 列，不从当前行情重建已清理的输入。
