# SQL 控制台隔离部署模板

本目录只提供安装模板和隔离回归。现有生产安装脚本不引用此目录。默认关闭，空名单，凭据和真实目标由受控环境单独提供。生产实施前另行核准版本、环境、备份、恢复点、发布窗口和回滚责任人。

## 构建与本地验证

在确认过的后端版本根目录执行下列离线配置检查。首个命令只需要 Python 3 标准库。Compose 只做语法检查。

```sh
python3 -B deploy/production/sql-console/test_deployment.py
SQL_CONSOLE_VERSION=offline-check docker compose -f deploy/production/sql-console/compose.yaml config -q
docker build -f deploy/production/sql-console/Dockerfile app/sqlconsole
```

独立 Go 模块使用锁定的 Linux Go 构建镜像、go.sum、cgo 和静态链接。只允许模块清单、入口和内部应用代码进入构建上下文。依赖下载校验后断网编译，最终 scratch 镜像仅有执行文件，不含 CA、密钥、测试或迁移工具。发布前验证镜像摘要与 CPU 架构，按获准版本固定 `SQL_CONSOLE_VERSION`，在目标机禁用即席重建。网关沿用原构建流程。

```sh
python3 -B deploy/production/sql-console/isolated.py
```

该回归要求独立本地 Docker、OpenSSL、Go 和本地镜像 `alpine:3.21`、`nginx:1.28-alpine`、已交付的 PG16 监控镜像 `quantlab-postgres-monitor:e8a86ea`。适配 ARM 主机时需能执行该镜像对应架构。脚本编译带测试标签的真实网关，替换 User RPC，生成临时 JWT、证书和测试凭据。独立内部网络上的 PG16 数据放在 tmpfs，Nginx 和网关共享无外网的网络命名空间，仅通过专用 socket 访问执行器。无宿主端口、生产挂载或已运行服务依赖。退出时仅释放本次创建的容器、卷和网络。不会清理镜像缓存。测试覆盖双向链路的 TLS 服务器认证、受限角色、拒绝异常对端、读写开关、预览、确认、约束冲突、取消、撤权与日志。慢查询及超时由测试角色直接在临时库触发，调用真实 PG 监控扩展核对慢事件。浏览器与实际外部监控采集链须分别验证。

## 安装前核对

1. 单独规划 Gateway UID 10001、执行器 UID 10003 和共享 socket GID 10010，核对主机与容器的用户命名空间映射，避免和现有账号冲突。将 `tmpfiles.conf` 作为专用 tmpfiles.d 配置，目录应为 0750，socket 为 0660。只有 Gateway 进程加入 `quantlab-sql-socket`，执行器在 Linux 核对连接方 UID。禁止对外提供 TCP 转发或给整组业务进程授权。
2. `gateway.conf` 仅适用于 `quantlab@gateway.service` 的 drop-in。单独建立 `quantlab-gateway` 用户和同名主组。先按当前版本梳理必要的原网关环境、配置只读权限、已有 ops socket 和 Grafana 代理权限。将所需环境单独放入 `/etc/quantlab/gateway.env`，不再继承所有进程共享的 .env。将 `gateway.env.example` 放在 `/etc/quantlab/sql-console/gateway.env`，确保服务仍仅监听回环地址。复查其他模块健康、登录、额度、日志、Grafana 和监控。
3. 将 `config.example.json` 作为 `/etc/quantlab/sql-console/config.json` 起点，核准 HTTPS Origin、网关 UID 和人员 ID。每个目标使用独立别名和数据库，按下节选择授权方式。别名不重用。每次策略、停写、恢复或密钥变化递增 revision，切主或恢复须先停写核实并换 generation。新配置需重启单实例执行器，避免并行加载两代策略。
4. 独立目录 `/etc/quantlab/sql-console/secrets` 由 UID 10003 读取，目录 0700，文件 0600，禁止符号链接。ctl、read、write 各含独立 PG URL，用户名及口令按 URL 编码，主库 DNS 名必须和 CA 验证相符。查询参数限定为 `sslmode=verify-full&sslrootcert=/run/secrets/ca.pem`。hmac 由密钥管理系统生成至少 32 字节高熵密钥。不要写入仓库、构建参数、命令行或共享环境。Compose 隔离网络 `quantlab-sql-pg` 仅允许连接经审查的 PG 主库端点，须事先规划目标端网络、DNS 和 pg_hba 主机与角色限制。未接入数据库时保持入口关闭。
5. 使用 `python3 -B deploy/production/sql-console/check.py /etc/quantlab/sql-console/config.json --secrets /etc/quantlab/sql-console/secrets` 检查已暂存配置。检查不连库，角色属性、主机所有者、文件实际访问、TLS、授权交集及主库代次均需另行验证。浏览器与网关必须使用一致的 HTTPS 来源。将上级 nginx.conf 的专用日志格式和 SQL 前缀同步到实际 TLS 终止处，普通 HTTP 请求须被拒绝。核实更外层代理同样禁止缓存、请求及响应落盘、追踪请求体和自动重试。

## 目标授权方式

**按数据库权限直接执行 SQL**　保留示例顶层的 `"enabled": false` 和网关关闭状态，将 `targets` 中的示例目标整体换成下列只读目标。配置前核实 ID 1 对应的管理员身份。

```json
{
  "targetId": "demo",
  "env": "prod",
  "database": "demo",
  "generation": 1,
  "directSql": true,
  "admins": ["1"],
  "readers": [],
  "readFile": "/run/secrets/read",
  "writeEnabled": false
}
```

每个直接执行的目标只允许上述管理员和空读者名单。`tables` 可省略或填 `[]`，禁止与逐表规则混用。执行器按专用读写角色的实际权限发现对象。新建业务表获得相应授权后无需改清单。重新加载目录核对新表、同名表与撤权结果。不得为方便检索而扩大角色权限或暴露凭据、账号权限、审计和系统对象。

全局 `enabled` 和网关开关控制入口。只读验证时保持 `writeEnabled` 为 `false`。完成下述写库初始化、授权和回执验证后，才可按获准范围配置独立 `writeFile` 并将目标的 `writeEnabled` 改为 `true`。新增、修改和删除仍须逐次预览确认。仅允许可核对影响的操作，确认时权限或结构已变化须重新预览。核对各库实际允许的动作，记录无主键、触发器等造成的覆盖缺口。

**按固定清单执行**　省略 `directSql` 或设为 `false` 时继续使用原有规则，必须配置非空 `tables`。人员名单从空开始，写操作仅允许 admins。示例不授予 DELETE。由数据库负责人以只读方式运行 `app/sqlconsole/migrations/pins.sql`，按 schema、table 核准表列、动作、主键顺序及结构摘要，填写 primaryKey 和 structureVersion。示例全零摘要不能启用，禁止自动接受结构漂移。

## 最小授权和日志

- 在新建、无业务对象的 `ql_console_control` 上以单独迁移所有者应用 `app/sqlconsole/migrations/control.sql`，核实定义后使用 `control-grants.sql`。事件表禁止应用更新和删除。在每个可写库应用 `app/sqlconsole/migrations/target.sql`，迁移将 ql_console.instance 留空。核实主库、目标别名和恢复点后，只有部署负责人能初始化对应的唯一代次记录。演示库为 `INSERT INTO ql_console.instance(target,generation) VALUES('demo',1)`，禁止自动覆盖原记录。写角色对 instance 仅有 SELECT，对 receipt 仅有 SELECT 和 INSERT。只读目标可省略回执、写凭据与写权限。对已有同名对象先核对所有者、列、约束和索引，禁止直接覆盖。控制库与回执须纳入一致恢复和受限保存策略。
- 新建 sql_ctl、sql_ro、sql_rw 独立 LOGIN NOINHERIT 角色，不得有成员关系、对象所有权、超级用户、建库、建角色、复制或绕开 RLS 权限。每目标读写账号独立。通过 pg_hba、CONNECT、TEMP、模式授权和 PUBLIC 权限检查限制可连库及可见对象。逐角色使用 `psql -X -v ON_ERROR_STOP=1 -v role=sql_ro -f deploy/production/sql-console/role-policy.sql` 的方式设置专用日志策略，替换为实际新建角色名，随后重新建连校验。仅针对控制台专属角色，禁止全局降级业务审计。读角色使用只读事务。
- `demo-grants.sql` 为测试样例，要求已创建专用 NOLOGIN、无成员的 sql_locker。示例仅授指定列的 SELECT、INSERT、UPDATE。两种角色还对该写表获准读取 xmin、ctid 核对版本，禁止在控制台中对外展示这两列。固定清单模式下，实际操作还需匹配逐表配置。仅有列级写权限时需要按表 OID 生成固定单表、无参、受限所有者的锁函数，禁止接受动态表名、开放 PUBLIC 执行或给应用扩大写权。若确需 DELETE，单独评审。生成列涉及的序列只对获准路径授予 USAGE。演练撤权、回执和恢复后 OID 变化。
- 核对专属角色生效的慢语句、语句、错误、参数、DETAIL、扩展和全链路日志。用唯一测试标记覆盖普通、慢查询、取消、超时和唯一冲突，逐层检查代理、PG 原始日志、采集、Grafana、应用、前端存储和埋点。任一链路不可确认则保持关闭。

## 启用与停用

先核实备份可恢复，完成隔离负载、故障及撤权回归。按获准版本先部署停用的执行器和网关，再部署前端。检查旧接口与权限，先只读，核实实际授权和保护边界后再按批准范围开放写入。不得以真实业务数据进行写入演示。单实例资源和连接预算、池峰值与并发限制以批准的技术设计及实测为准。

发生异常先关闭写入并提高策略版本，阻止新确认，保留所需核实凭据与原代主库。严重问题先关闭网关 SQL 入口，有未决记录时执行器保持运行以核实。按操作号核对 EXECUTING、UNKNOWN、回执和控制库终态，绝不补发 DML。恢复点不明、换主、回执冲突或核实超限交由人工处理。切换或恢复前隔离旧主库和 DNS、断开并阻止应用连接，核对备份、原代次回执、未决操作和恢复点。确认新主库唯一身份后由授权部署者同步提高 instance.generation、目标 generation 和 revision，再复查实际证书与解析结果。克隆或还原会连同旧代次标记一起复制，单看代次不足以证明主库身份。不得用新库回执缺失推断历史操作失败。排空后撤权并依次回退前端、网关、独立执行器和配置，保留控制库与回执。确认旧模块恢复。回退应用不撤销已提交业务行，数据修复必须另行核准。
