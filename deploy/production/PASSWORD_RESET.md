# 管理员辅助重置密码 · 部署核对

默认不开启重置。会话版本检查随服务升级独立生效。以下是交付时的核对顺序，不会自动执行数据库变更。生产操作依照规格主仓的发布记录和对应授权。

1. 核实 User 的 PostgreSQL 主库为 quantlab_user，使用独立运行角色。备份并验证可回读。旧服务仍在时，用迁移角色在显式事务内执行 [增量迁移](../../app/user/infrastructure/repository/postgres/reset.sql)，设置短锁等待。检查旧用户两个版本均为 0、策略关闭、控制台和普通角色无权访问 auth_reset_*。原有登录、注册、用户资料和计数权限保持。禁止在生产直接以运行账号自动建表，AutoMigrate 设为 false。
2. 用非所有者且无特权、无多余继承权限的 User 角色作为 psql 标识符变量 runtime 执行 [最小授权](reset_grants.sql)。该角色对审计仅有追加权，对策略只有读取和行锁占位列更新权。核对角色和默认权限，专用发布角色负责维护策略。由受限维护角色每日执行 [到期清理](reset_maintenance.sql)，保留 90 天及未决证据。禁用请求体、绑定参数、SQL 错误参数、请求凭据与剪贴板的日志采集。
3. 先更新 User，再更新所有 Gateway。排空旧版本，确认内部 CheckSession 可用，旧令牌、刷新和匿名访问符合预期。核对 [Nginx 专用路径](nginx.conf) 已同步至 HTTPS 终止层，禁用请求转发重试与缓存。旧前端可继续使用。更新前端，校验最终 HTTPS 域名直接到达设密页。
4. 复核所有后台权限来源，按下方格式生成清单。两端装载相同只读字节，User 的独立密钥文件由密钥管理系统提供。指定专属运行目录，父目录仅两服务可访问，socket 模式 0660。使用进程管理器维护目录生命周期，异常残留时先查占用，不能覆盖活动 socket。
5. 核实配置后启动两端重置入口，库内策略仍关闭。单独获准开通后，将清单完整文本（包括尾换行）作为 psql 变量 manifest，将实测当前修订号作为 expected_revision，使用 ON_ERROR_STOP 执行 [条件启用](reset_activate.sql)。核对回读的修订递增、清单摘要和受保护 ID。入口仍拒绝时先核对上次提交及线上配置，不能盲目重发。
6. 全量撤回时，发布角色按观察到的 revision 条件将 auth_reset_policy.enabled 置为 false，核对影响恰好一行且所有待用链接失效。之后可关闭页面和进程入口。变更管理员配置前也先关停，重新构造并核实清单。关闭会使原链接永久失效。保留会话校验、字段级写入及所有新数据。首笔重置后不得回切到仅验签版本或恢复旧密码快照。通过隔离回归后再按发布流程决定是否开放。

## 配置

| 位置 | 配置项 | 值 |
| --- | --- | --- |
| 两端 | QUANTLAB_RESET_ENABLED | 只有 true 开放，默认关闭 |
| 两端 | QUANTLAB_RESET_ORIGIN | 固定 HTTPS 源，不能带路径或尾斜线 |
| 两端 | QUANTLAB_RESET_SOCKET | 同机专用 Unix socket 绝对路径 |
| 两端 | QUANTLAB_RESET_POLICY_FILE | 同一份只读权限清单绝对路径 |
| User | QUANTLAB_RESET_PROOF_KEY_FILE | 仅 User 可读的独立 32 字节随机值，轮换会使旧查询凭据失效 |

[reset_policy.py](reset_policy.py) 依次接收受审来源 JSON 和新清单路径，只输出摘要并创建清单，不连接线上。输入对象必须提供 MCP_QUOTA_ADMIN_ID、QUANTLAB_OPS_VIEWER_IDS、QUANTLAB_GRAFANA_EDITOR_IDS 和 SQL_CONSOLE。前三项取实际生效的十进制 ID 或逗号列表，第四项取 SQL 配置的 enabled 和每个 targets 的 admins、readers。关闭的来源显式给布尔 false，不确定时停办。清单中的 ID 1 始终保留。禁止在交接材料保存原始配置或密钥。

## 隔离验证

RESET_TEST_DSN 必须是空的专用 reset_flows。测试会清空该库夹具。USER_TEST_DSN 和 QL_SQL_TEST_DSN 另指各自的隔离库。resetbrowser 构建标签开启跨仓测试，RESET_BROWSER_TEST 指向前端已构建工作区的 scripts/password-reset-live.browser.mjs。resetload 标签要求单独的 reset_load 库和账号 42，默认预热一分钟后每轮五分钟，三轮同负载对照。均不可指向真实业务库。
