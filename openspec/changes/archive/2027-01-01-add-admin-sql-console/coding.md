# 管理后台 SQL 控制台 · 开发与验证记录

## 2027-01-01 · 复测与部署脚本

应用代码按原版本重放，[差异范围](deploy-0101/range.txt)。测试用例和部署工具独立于候选。匿名探针原先将缺少会话头误判为已到登录校验，[复现](deploy-0101/red.log)后区分有无会话头和读写标志，[真实网关处理器回归](deploy-0101/green.log)。保留 [03 批故障](deploy-1230/production-attempt-03.log)。分别固定 Docker 清单和配置摘要，保留架构、层、入口、用户和可执行文件校验。按最终范围校验备份表和序列。新基线只更新两份只读目录断言，未改权限。切换脚本在本机 Bash 3.2 [空数组失败](deploy-0101/driver-red.log)，改为始终传入锁描述符，再附加包路径。[本地回归](deploy-0101/driver.log)通过。

2026-12-28，变更 `add-admin-sql-console`，对应 [技术设计 v1](design.md) 和 [任务](tasks.md)。本页记录 Coding 阶段的实际断言和复测。正式验收与生产授权仍需按流程单独记录。

## 工作区与复现条件

- [工作树绑定](isolation.json) 中的 QuantLab 和 QuantLab-FE 都是第一代。基线分别为 `62e483567c827f692e1efad228fa04eff9852fad` 与 `0db737b347b1c0406b416780186a6b2e79389b20`。没有引入共享主目录的未提交改动。已交付监控版本 `e8a86ea` 和 `ba9bc15` 不在这两个基线上，发布前需在包含监控的基线上重新集成、验证。
- 入口使用原网关、令牌与用户 RPC。执行器的独立 Go 模块位于 `app/sqlconsole`。下文模块命令在该目录运行，使用 `GOWORK=off` 和 cgo。解析、受限结构和 SQL 生成在 `internal/engine`，HTTP、授权、控制事务和目标事务在 `internal/console`，Linux socket 与退出处理在 `cmd/sqlconsole`。部署说明见后端 `deploy/production/sql-console/README.md`。
- 仅使用本地临时 PG16 和合成数据。模块测试的 `QL_SQL_TEST_DSN` 必须指向回环地址的临时 ql_test 实例，用户与库名均为 ql_test。引擎在回滚事务中构造数据，控制台用例创建随机命名的控制库、目标库和独立角色，结束清理。两份迁移均执行两次。真实凭据不进仓库。缺依赖、启动、文件权限、暂存镜像版本不一致等环境问题均未充当行为失败。
- 前端在独立工作树运行 Node 26.9.0、npm 11.19.1、Playwright 1.61.0 和 Chromium。浏览器契约测试使用同源 D7 测试响应，未访问业务环境。对接执行器和 PG 的验证另列。

## 1.1　AC-01、07　独立身份与默认拒绝

- 首次 `go test -count=1 ./app/gateway -run TestSQLConsole -v` 在网关收到 access 404，期望 200，query 故障 404，期望 503。执行器 `go test -count=1 ./internal/console -run TestAccess` 同样为 404，未区分授权角色。
- 新增独立 SQL 路由、验证过的签发人、用户、令牌代次和失效时间，逐次回查用户状态，重建到固定 UDS 的内部头。访问名单、管理员与写开关由执行器独立检查。重跑通过。新接口保持旧 Verify 调用行为。
- 回归伪造头、来源、重定向、匿名访问、缺 jti、错误签发人、失效账号、超长请求、RPC 故障、默认关闭和 panic。TestSQLConsoleLogScope 曾发现成功请求携带用户号，修正后仅已验身份的失败事件附带账号。网关与用户模块测试及 vet 通过。

## 1.2　AC-02、04　对象与列的授权交集

- `go test -count=1 ./internal/console -run 'TestCatalog|TestAudit' -v` 首次目录返回 0 张表，期望 4 张。补齐 PG 元数据、主键顺序、列权限、表类型和副作用筛查后通过。没有获准列的表不显示，未全面授权的表不能写。当前保守开放普通表，未准入分区、继承写入、自定义默认值或触发器。
- TestPolicyInput、TestDriftAndEpoch 最初放过错误来源、重复表、类型变更和退回旧策略。增加配置校验、部署方离线核准的 `pins.sql` 结构摘要、主键声明及只追加的策略代次，重跑通过。逐表检查读写角色和真实权限。角色、结构、主库凭证缺失时拒绝相关操作。运行期不会自动信任新结构。
- 仅列级 SELECT 的真实 PG16 初测在 LOCK TABLE 得到 403。改用已授权列的零行 SELECT 获取 AccessShareLock，再复查 OID 及定义，TestDriftAndEpoch 与 Linux 联调通过。写表另授 xmin 与 ctid 供内部版本比对。

## 1.3　AC-07　会话和审计

- 同一命令中 open 初次返回 403，期望 200。增加独立控制库、短会话、摘要、事件、意图与访问验证。TestAudit 复测查目录、无效会话、注销后拒绝、控制库关闭时预览返回 503，原数据未动。
- TestHistoryOrdering 初测同时间事件顺序错误，翻页跳号。改为按创建时间和 ID 倒序，游标签名绑定本人。TestRevokedWorkspace 揭示撤权后无法撤销，增加仅限本人及原令牌的清理通道。复测相同时间翻页、游标篡改、撤权后重复撤销和清空确认摘要通过。
- 控制库无原始 SQL、行值、令牌或确认明文。网关拒绝日志使用固定动作与服务端编号。运行角色不得更新或删除已写事件。历史查询的实时撤权测试见 5.1。

## 2.1　AC-02、03、04　SQL 解析与生成

- `go test -count=1 ./internal/engine` 的授权 JOIN 汇总最初得到 UNSUPPORTED。接入固定版本的 pg_query_go/v5、严格节点和字段白名单，解析成受限计划，再生成限定名及占位参数，重跑通过。输入和别名不直接拼接给 PG。
- 覆盖歧义列、隐藏列、条件、排序、别名、聚合、注释、分号、多语句、写 CTE、系统对象、不可证明有界的改删与树深。写范围限有效等值、有限 IN、同一整数列上下界合取。PG 对照、竞态与 vet 通过。执行 `go test -count=1 -run '^$' -fuzz '^FuzzParse$' -fuzztime=25s -parallel=2 ./internal/engine`，434523 次未发现失败。

## 2.2　AC-03　只读查询

- 初测 TestPGQuery 查询 42 得到 UNSUPPORTED，TestPGSize 未报 TOO_LARGE。执行器 `go test -count=1 ./internal/console -run 'TestRead|TestPreview|TestSingleUse|TestApplyAtomic|TestRace' -v` 查询为 400，期望 200。
- 增加只读事务、授权复查、PG 端单行长度限制与客户端整包限制。按位置编码字符串或 null，仅用第 501 行判断是否截断。复测 42 关联两标签计数 2，99 空集，499、500、501 行仅末组截断。回归 LIMIT 0、同名列、大整数、小数、NULL、累计溢出、单元格超过 2 MiB、超时和取消。

## 2.3　AC-05　无副作用预览

- `go test -count=1 -run 'TestPG(Preview|Check)' ./internal/engine` 初测需要两行差异返回 0 行和 UNSUPPORTED。TestPreview 初测 400，期望 200。实现只读枚举、常量规范化、主键规范排序、版本及逐行前后值摘要，重跑通过。
- 预览新增 43、改删 42，原记录与序列未变。0 行不发凭证，1、99、100 行可确认，101 行拒绝整批。回归多值、显式键、重复键、精度损失、超大差异与待生成身份列。TestSerialPreview 最初拒绝受审的序列默认值。限定为该主键列自有序列、精确默认表达式和 USAGE 后，预览不推进序列，提交得到首个生成键。

## 3.1　AC-01、05、06　一次性确认

- TestSingleUse 的取消初测 403，期望 200。按会话、令牌、操作者、目标、请求字节、凭证与期限建立绑定。控制库锁定会话和意图，受理时清空凭证，按表设未决唯一约束。重跑通过。
- 取消、篡改、到期拒绝，结果不写。TestRace 验证两个并发确认和完成后重复确认仅写入一行。TestReaderRevokedBetweenPreviewAndConfirm 初次因只复核写角色而留下 1 条回执。改为在写事务内同时复核读角色的模式和列权限，撤读后确认得到拒绝，原行未变且成功回执为 0。

## 3.2　AC-06　目标事务与回执

- TestApplyAtomic 在受理后返回 400 UNSUPPORTED，原值变化应为 409。`go test -count=1 -run 'TestPG(Apply|Composite)' ./internal/engine` 的写入、RETURNING 及复合主键初测同样未实现。
- 增加目标回执、固定表锁、重读候选与版本、按主键写入和 RETURNING 核对。回归原值变化、等量替换主键、新增行、同表锁忙、第二行唯一约束失败整笔回滚、复合键、生成顺序及增改删重查。锁内不访问控制库或用户服务。确认凭证不在记录中出现。
- TestUntrustedReceiptTable 初次错误允许写角色修改主库代次列。改为同时检查表级与列级权限后拒绝。只有部署身份能在核实主库后初始化实例代次。

## 3.3　AC-06、07　未知提交与恢复

- `go test -count=1 ./internal/console -run 'TestSingleUse|TestApplyAtomic|TestInterrupted' -v` 中，模拟控制库已受理后中断，初次状态始终 202 EXECUTING，预期终态 200。增加后台扫描、唯一回执竞争、字段比对和分批核实。TestInterrupted 重跑通过，APPLIED 与 CLOSED 互斥，迟到写入不能越过已关闭编号。
- TestUnverifiedPrimary 初测缺少主库证明仍写入 CLOSED 并误判未提交。改为强制验证受限主库代次证明，缺失时保持 UNKNOWN。TestConflictAndRetryLimit 回归矛盾回执、六次核实后仍不确定、同表禁写及无额外 DML。
- `go test -count=1 ./internal/console -run TestLostCommitReply -v` 六项通过。在真实 PG16 事务上经驱动边界模拟受理、目标提交和终态回填三个位置丢失答复，每处分别令底层提交或回滚。重启服务后核对业务行、成功回执和唯一终态事件。此项注入的是驱动错误，未断开真实生产链路。

## 4.1　AC-01、07　管理入口和身份切换

- 初次 `node scripts/sql-console.browser.mjs` 在 SQL-only 账号下找不到导航及卡片，实得 0，期望 2。补齐能力探测、懒加载独立路由、同源 POST 和内存会话，`node scripts/sql-console.browser.mjs 4.1` 通过。监控与 Grafana 夹具按完整路径匹配。
- 复测无权、旧网关 404、账户菜单、原站点刷新、同账号换令牌、换号、跨页退出、页面恢复、撤销及迟到响应。清理工作区，不自动重发写入。

## 4.2　AC-02、03　查询工作区

- 同一基线初测授权页目录 0，期望 1。加入对象树、表草稿、CodeMirror SQL、分页排序和主动复制，`node scripts/sql-console.browser.mjs 4.2` 通过。
- 初版格式化未识别字符串尾引号，首次修正后撤销又回到了更早输入。修正字符串识别并隔离格式化撤销事务，4.2-editor 通过。覆盖空集、超时、双击、切库、迟到响应、刷新不重跑、同名列、数值精度、转义与复制。1440、1366、1024、820、390、360、320 像素视口无页面溢出。

## 4.3　AC-05、06、07　预览、确认与核实

- 初测管理员写入模式 0，期望 1。实现差异弹窗、删除警告、取消、独立确认、本人记录和按编号核实。复测 Esc、双击、401、断线与手动复查。4.3-status 最初编辑后可绕开待核实提示，改为按目标和表保留未决编号，重跑通过。
- 4.3-uncertain 初测确认后审计失败丢失编号。4.3-history 初测普通查询错误显示写入核实操作。修正错误分类及可主动关闭意图的操作类型。503、429、202、403 分别回归保留编号、查证未受理后取消、待核实、清敏并重新验权。未自动重发确认。
- 最终 `node scripts/sql-console.browser.mjs` 与 `SQL_TEST_DIST=1 node scripts/sql-console.browser.mjs` 各 10 组通过。离线 npm ci、tsc --noEmit、变更文件 ESLint、`VITE_FORWARD_ENABLED=true node_modules/.bin/vite build` 通过。另回归 ops.browser.mjs 5 组、grafana.browser.mjs 5 组、MCP 额度管理 1 组和 forward.browser.mjs 构建版 4 组。新增 SQL 语言支持及命令依赖，图标和样式来自已确认原型，未迁入演示数据或模拟解释器。

## 5.1　AC-07　隔离联调和停用

- 网关初测缺少 Nginx 专用前缀，前端初测停写标识 0，期望 1。新增固定路由和日志格式、禁缓存及重试、专用 UID 与 Unix socket、受限构建及配置检查。部署测试先后检出主键和实例证明缺失。修复后 `python3 -B deploy/production/sql-console/test_deployment.py` 4 项通过，Compose 配置、原部署配置测试、前端只读与存储脱敏回归通过。
- TestRevokedJoin 初次撤销 JOIN 条件列后历史仍可见，按编号 200。为引用的每张表记录授权摘要，读取时重查 PG 授权并在分页前过滤，改后本人历史为空、按编号 403。审计拒绝时不会回显目标和原文。
- `python3 -B deploy/production/sql-console/isolated.py` 在 Linux 内部网络运行 Nginx TLS、真实网关与临时 JWT、用户 RPC 替身、Linux 执行器、PG16 verify-full 与本机监控扩展镜像。非网关 UID、读写角色隔离、停写只读、查询身份禁写、取消、正常写入、唯一约束失败、撤关联列授权、停写重启核实、停服、旧健康页及清理通过。代理、网关、执行器、PG 日志、控制库和监控扩展事件未见敏感样本。慢查询、超时直接在隔离 PG 角色上触发。
- 未接真实用户服务、外部日志采集器、在线 Grafana 或生产库。生产核准前需验证实际入口、身份隔离、主库与备份恢复点、逐表业务约束、审计保留、日志链和资源余量，不能直接套用示例授权。默认关闭入口及写入。
- 另做 Chromium → 构建版前端 → 真实执行器 → PG16.16 联调。使用合成身份替代登录和 Gateway，其他 SQL 接口走真实执行器。TestBrowserExecutorPG 首次运行 3.98 秒，10 次 HTTP 200，查询 42、修改前后差异、一次确认、主键复查、删除预览取消、本人历史均通过。实库直接核对更新值与唯一 APPLIED 回执。此项与网关整栈互补。
- 后端工作树首版开发复查执行 `go test -count=1 ./app/gateway/... ./app/user/...` 和 `go vet ./app/gateway/... ./app/user/...`。模块内 `go mod verify`、`go test -count=1 -v ./...`、`go test -race -count=1 -v ./...`、`go vet ./...`、`go build ./...` 均通过。34 个顶层 Test 通过，另有 FuzzParse 种子。TestSQLPressure 由单独的长测脚本启用。首版复核的网关整栈开发镜像 `sha256:ec357847741c60426b7ddcc0347d1b2fa03bc93f9f9a103be8b9f77aa9c60ff3` 通过，未部署。

- 已将浏览器联调固化为显式 `browser` 构建标签和 `scripts/browser.cjs`。执行 `python3 -B scripts/check_local.py --frontend /Users/agoxq/.codex/worktrees/ql-sql-1228/QuantLab-FE`，使用全新临时 PG16 再跑模块验证、vet、构建、竞态与浏览器联调，均退出 0。浏览器用例 7.39 秒，复核只提交一次，已自动清理实例。

## 5.2　AC-03、06、07　隔离压力与故障

- `go test -count=1 -run '^TestPressureBudget$' ./internal/console` 初测错误接受目标连接峰值 3，追加残留事务样本时也错误放过 1 个残留事务。增加总量和单库配额、动态拨号拒绝、按人限制及实测预算校验后通过。TestCapacity 初次第三个连接返回 200，修复后为 429，仍能撤销会话。
- TestPressureRecovery 真实长读取消曾超过 2 秒。使用 PG 活动数据确认长读已执行至少 50ms 后触发取消，复跑仍出现超时。在独立短连接补充断连感知和套接字截止，保留原释放时限。回归三次通过，验证同表 BUSY、同人 429、断连恢复、重复确认仅一行、无残锁。单次短测仅检验夹具可运行，不代替完整三轮。
- 独立模块执行 `python3 scripts/pressure.py <全新临时目录>`。脚本构建一个测试二进制，三只仅映射回环端口的专用 PG16 容器，每只 1 CPU、1 GiB、80 连接。固定 10001 行、20 ms 一个业务请求、每八次一次更新，其余按区间聚合。控制台每秒一次整批 500 行查询，或一次单行预览加确认。三组轮换实例，每轮 120 秒预热、600 秒测量。锁计时为发起取锁至事务完成的保守上界，等待采样间隔 50 ms，短于间隔的等待可能漏采。峰值内存包含 PG 容器文件缓存。

### 首次实测与修复

- 15:10 启动的开发版对照使用修复读角色撤权、主库代次及残留事务检测之前的代码。第一轮短写 p95 增加 2.34%，最高持锁上界 276.97 ms。新候选启动后这组旧测仍在运行。发现干扰风险后中断旧版第二轮并让夹具清理，旧数据不参与判定。
- 15:14 启动的 `97fb56a` 对照在首轮停止。关闭、只读、短写的业务 p95 分别为 23.293、23.350、24.084 ms，业务失败均 0。短写 600 次含 592 次提交、7 次 BUSY、1 次控制台错误，回执差异和残留事务均 0。持锁上界 597.146 ms，大于 500 ms。此次首轮失败，不按通过处理。并行开发测量和回归产生了额外资源负载，未能单独确定超限原因。
- 定向执行 `go test -count=1 -v -run '^Test(LockReserve|ConfirmHundred)$' ./internal/console`。临时库专用固定锁函数持锁后延迟 380 ms，TestLockReserve 初测期望 504 却得到已提交的 200。改为语句 250 ms、锁内工作总时限 300 ms，给取消、回滚和断连留 200 ms。保守计时移到尝试取锁前，含锁函数未成功返回的时间。复测超时得到 504，原值未变、成功回执 0、状态 NOT_COMMITTED，正常 100 行更新一次写入 100 行。
- `4e53a1a` 复核后独立执行 `python3 -B scripts/pressure.py /private/tmp/ql-sql-pressure-1228-reserve`。上次临时容器均已释放。预热期间复跑 `scripts/check_local.py --frontend` 与 `deploy/production/sql-console/isolated.py`，在首个观测窗口前退出 0，含最新竞态测试、浏览器与 PG16 联调 3.64 秒和网关整栈。最新独立 Linux 开发镜像 `sha256:4178c88e6d37a346cd59d59ae02bdd716567a6b5f142ca6b9017d606807b78e4`。不涉及发布。

- `4e53a1a` 的宿主机复测首轮 600 秒内，业务错误与控制台错误均 0，关闭、只读、短写 p95 为 16.129、15.877、16.484 ms。短写 598 次提交、2 次锁忙，最长持锁上界 311.814 ms，回执差异与残留事务均 0。预热期 120 次短写有 118 次提交、1 次锁忙、**1 次控制台错误**，因此整轮失败并停止，不能用观测期数据覆盖预热失败。该夹具没有记录错误细类，无法据此确定根因。
- 前两次使用 macOS 客户端，经 Docker Desktop 端口转发。第二次在预热期还运行了回归。为单独验证 Linux 服务环境，新增默认 Linux 夹具，保留原方式为 `--host-client`。只改测试容器、启动方式和说明，保持相同服务代码、数据、频率、预热与计时长度、失败及 5% 门槛。三个 PG 实例各自禁用外网，每个测试进程与一只 PG 共享私有回环网络，不发端口，独立限制 1 CPU 和 256 MiB。构建沿用受限 Go 工具链。短测先验证三个实例、5 次读与 5 次写和自动清理。边界断言验证恰好 5% 可接受，超 5% 或测试非零退出则拒绝。
- 15:42 单独启动 `python3 -B scripts/pressure.py /private/tmp/ql-sql-linux-1228`，对应 `f93d07d`。Linux 结果仅说明该隔离环境，不能推断宿主机转发故障已消失。

### Linux 复测结果

候选后端 `f93d07d1af2a196eefd3b302311163255f4aa838`，2026-12-28 15:42 至 16:18。脚本退出 0。下表各轮以同轮关闭组为对照，正数表示延迟增加或吞吐下降。锁和等待为毫秒，内存为 MiB。PG 为容器 cgroup 峰值，Go 为测试进程堆采样峰值。

|轮|模式|业务笔数|业务 p95 ms|p95 增幅|TPS|TPS 降幅|提交 / 忙|持锁上界|等待采样最大值|连接目标 / 控制|PG / Go 内存|
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
|1|关闭|29926|2.937|+0.00%|49.876|+0.000%|0 / 0|0.000|0.000|0 / 1|139.42 / 3.51|
|1|只读|29922|2.586|-11.95%|49.870|+0.012%|0 / 0|0.000|0.000|1 / 1|142.61 / 4.55|
|1|短写|29904|3.055|+4.03%|49.840|+0.073%|598 / 2|46.971|0.881|1 / 1|144.28 / 4.05|
|2|关闭|29989|3.112|+0.00%|49.982|+0.000%|0 / 0|0.000|0.000|0 / 1|140.30 / 3.50|
|2|只读|29982|2.996|-3.74%|49.970|+0.023%|0 / 0|0.000|0.000|1 / 1|142.77 / 4.48|
|2|短写|29981|2.985|-4.09%|49.968|+0.027%|600 / 0|196.232|150.910|1 / 1|145.14 / 4.08|
|3|关闭|29927|2.962|+0.00%|49.878|+0.000%|0 / 0|0.000|0.000|0 / 1|141.31 / 3.48|
|3|只读|29929|2.582|-12.81%|49.882|-0.007%|0 / 0|0.000|0.000|1 / 1|143.82 / 4.43|
|3|短写|29927|2.783|-6.05%|49.878|-0.000%|600 / 0|37.603|2.125|1 / 1|145.70 / 4.00|

九组共 269487 笔业务请求。每组业务错误、控制台错误、回执差异和残留事务均为 0。1800 次只读和 1800 次短写。短写 1798 次提交，另 2 次锁忙快速拒绝，不计为提交。最大业务 p95 增幅 4.03%，最大 TPS 降幅小于 0.08%，最长持锁上界 196.232 ms。原门槛全部满足。

已逐项比对九份原始输出、分组 JSON 和 cgroup 内存采样，三种模式均轮换到三个实例。[Linux 三轮报告](pressure-linux.json) 的 SHA-256 为 `498f8086aaf5b8bec9f34a997755f9dcbae67572d8d205b6860929e42de5cd0d`。另附[首次超限](pressure-host-initial.json)、[回滚预留后预热失败](pressure-host-reserve.json)及[预热失败明细](pressure-host-warmup.txt)。宿主机两轮没有通过。不能外推生产指标，也没有改变生产开关。

## 2026-12-28 原候选正式测试回归修复

- 3.1、3.3 · AC-07。正式导出 3 的独立验收用例在控制库断开时得 503，恢复后旧确认却写入 1 行。回到第一代后端工作树，用临时 PG16 执行 `GOWORK=off go test -v -count=1 -run '^TestAuditRecoveryNeedsNewPreview$' ./internal/console`。连接恢复与进程重启子用例均复现 HTTP 200、APPLIED=1。详见正式证据 audit-red.log。
- 单实例按已授权操作者维护仅内存的确认代次。审计中断时先废弃该操作者预览资格再释放在途配额。服务重启不复用旧预览的资格。只对尚未受理的确认生效，已受理意图仍按编号、状态和回执核实。重跑新增断言及 TestLostCommitReply、TestRace、TestInterrupted、TestSingleUse、TestAudit 通过，两种恢复均拒绝旧凭证，原值未变、无成功回执，新预览可写。未改外部契约。
- 5.2 · AC-03、06、07。首次 pg 覆盖测试中 TestPressureRecovery 的最终表锁断言失败。保留原断言。附加 15 次观察及 24 次按取消请求的实际 PG 后端 PID 采样未重现持续占锁，首次锁的归属不明。固化 TestCancelledReaderReleasesTable，要求 2 秒内客户端释放、按 PID 实查已无该表锁。重跑 `go test -count=12 -run '^Test(PressureRecovery|CancelledReaderReleasesTable)$' ./internal/console` 共 24 次通过。原故障未归因，长压测需正式复验。
- 重构回归 `go vet -tags browser ./...`、`go test -race -count=1 ./...` 通过。当前后端提交 09e5763a546d6229f6bc095b0da680f8cfabeb11，原版证据和原候选提交保留。前端未变。

### Test 第二轮响应体边界修复

- 任务 2.2 和 2.3。测试 4 的 D8 补测显示 2 MiB 附近的合法查询和预览也会提前报错。回到绑定工作树，用全新临时 PG16 运行 `GOWORK=off go test -count=1 -run '^TestResponseByteLimit$' ./internal/console`，先得到查询约 2097136 字节及含转义文本的预览 2097151、2097152 字节均为 413 的失败，预览意图只有 1 条，期望 3 条。见 bytes-red.log。
- 查询按实际成功外层 JSON 编码，预览在确定实际到期时间之后、持久化之前按相同规则检查。保留编码器最终 2 MiB 上限。新增断言同时检查超限返回 413 且无额外意图。重跑 TestResponseByteLimit、TestPreview、TestRead 和 TestAuditRecoveryNeedsNewPreview 均通过。见 bytes-green.log。
- `go vet -tags browser ./...` 和 `go test -race -count=1 ./...` 通过。见 bytes-regression.log。候选 a4b37363ee90a7d32d131b4848c95bb69db61c65，测试与构建须重新导出。

### Test 三轮性能回归 · 5.2 重开

- 2026-12-28，后端 a4b3736 导出 6。正式运行 `python3 -B scripts/pressure.py "$QA/linux-a4b3736"` 退出 1。短写第一、二轮业务 p95 分别上升 16.76% 和 20.16%，只读第二轮上升 6.66%，均超过 5%。第三轮通过不能抵消失败。原先开发通过记录只属于当时的候选与运行。
- 新增[离线断言](test-evidence/verify-pressure.py)，校核 9 个测量文件、PG 内存样本、客户端原始日志和控制组。运行 `python3 -B test-evidence/verify-pressure.py` 稳定返回 1，列出相同 3 组超限，见[报告](test-report-a4b3736.md)。本项处于失败复现状态，未将性能问题记为修复。
- 单操作者、同等配额下，短写和只读均曾超限。下一步分开采集业务请求调度延迟、执行耗时和控制台连接成本，再决定是否需要限流或其他调整。不放宽 D8 判据。任何新候选均需重新复核、导出及完整复验。

### 5.2 性能回归和取消清理修复 · 2026-12-28

实现版本为后端 e0f573f997140cdf8bcd7644b3424e1f97f9d486，原工作树内仅 app/sqlconsole。前端 c1922bc 不变。[开发日志](test-5.2/development.txt) 含命令、实测和失败。临时 PG16，GOWORK=off、CGO_ENABLED=1。每轮 Go 集成由 qa_lab.py 新建实例。

- **AC-03、06、07，元数据与建连**。TestCatalogWorkQueries 和 TestCatalogWorkWrite 首次失败，单表、自联、预览和已提交回读额外扫描其他 3 表。改为按已解析关系从授权配置取候选，请求内按实际表去重，保留锁后检查、同名歧义、关联撤权与历史全部依赖。TestTargetCheckout 先证实每次换 PID。增加按角色隔离的短时有界连接池，空闲计入全局与单库配额，满额优先回收闲置，否则拒绝。TestReadPlansOnlyForFixedCatalog 先观测 0 条计划，改为只在只读物理连接上复用三条固定目录语句，每次重新检查数据和权限。三组断言及相邻回归通过。
- **AC-01、06，角色撤权**。TestReaderLoginRevokedBeforeConfirm 在禁登录、到期与撤销 CONNECT 时都曾返回 403 但业务已改变且 APPLIED 为 1。写锁内复检读角色。三种情形回归均未变更且成功回执为零。保留写角色对已受理操作的独立回执核实。
- **AC-03、06，读锁**。TestDelayedCancelReleasesReader 人为延后回环取消信号 300 ms，原 100 ms 本地截止导致请求约 102 ms 返回、约 320 ms 才观察到解锁，返回后仍有 13 次持锁样本。改为每个事务单独绑定截止并丢弃异常连接。首版只延长读取消等待仍在强断言下失败一次，1.273 秒返回，1.322 秒观察到释放。最终读取消留 700 ms 接收 PG 应答，再以目标库自身连接按 PID 核验，另限 800 ms。探测仍受物理配额限制，断网不能证明远端已清理。没有新增授权或放宽写锁时限。TestReaderDrain 与原整表断言均保留。6 项回收及配额测试各 12 次，共 72 次通过，24 次按 PID 查锁在返回后均无正样本。见 checkout-red、development-recovery、reader-green、coding-recovery。
- **耗时定位**。同一开发探针每阶段 25 个样本，宿主回环中位数从建连及开启事务 4.531 ms、500 行查询 35.108 ms、预览 39.985 ms、确认 47.169 ms 降至 0.220、9.815、11.608、20.548 ms。该诊断未折算为 D8 成绩。
- **D8，AC-03、06、07**。TestPressurePhaseBreakdown 先失败，补调度与准备、数据库往返、操作耗时。首次修复后 [原起跑方式三轮](test-5.2/dev-initial/pressure-linux.json) 仍有三组超限，最高 25.71%。三组全部关闭控制台，预热 20 秒观测 100 秒，业务 p95 3.885、3.174、3.393 ms，差距 22.39%。同样业务在组间独立起跑会观察到不同调度延迟，不能只归因于写锁。
- `python3 -B -m unittest scripts.test_pressure -v` 先复现缺失或错开时间未拦截。三组共享计划起点，20 ms 周期按同一绝对时间表执行，保留错过整周期跳过、迟到计入延迟和原 TPS 公式。只增加起跑检查，不改变资源、业务混合、操作数、时间、阈值或轮换规则。三项通过。相同全关闭诊断为 4.529、4.591、4.548 ms，差距 1.37%。同刻发起也改变绝对时延，故仅在同轮作比较。保留旧指标。
- `go vet -tags browser ./...`、`go test -race -count=1 ./...` 和 `python3 -B scripts/pressure.py "$QA/dev-synced"` 通过。开发 [三轮新结果](test-5.2/dev-synced/pressure-linux.json) 独立复算 9 组，最大 p95 增幅 2.49%，TPS 降幅 0.091%，最长写锁 327.193 ms。1791 次提交，9 次锁忙，零业务错误、回执差异、残留事务。正式复验须重新导出。

## 2026-12-28 发布基线整合 · 任务 4.1、5.1、5.2

- 保留首代验收结果。用 [compare.py](test-integration/compare.py) 从共同祖先、两个 dev、已交付监控和已验收 SQL 构造预期。依次以 base、server、web 和相应提交号为参数在对应仓执行。对文件内容、路径、模式、祖先关系做断言，重合文件由两个独立编辑集按原始行重组。
- **首次失败**　[后端 dev](test-integration/base-before.txt) 缺 31 个监控路径的改动。[旧后端](test-integration/server-before.txt) 与完整组合有 2,866 处差异，含回测归档。[旧前端](test-integration/web-before.txt) 缺 5 处监控变化。均为实际内容不符。
- **整合**　按第一代与交付回执核对来源，以 git cherry-pick -x 逐项重放。后端第二代在 498467d 上纳入监控 4 个提交得到 bfb589d，第三代仅重放 SQL 6 个提交至 15dff84。前端第二代从包含最新 dev 的 ba9bc15 重放 SQL 2 个提交至 71dcf72。唯一重合文件 scripts/ops.browser.mjs 保留基线第 53 行的权限区分和第 73、116 行之后的监控模拟及断言。无其他业务改写，无契约调整。
- **回归**　同一脚本对[后端组合基线](test-integration/base-after.txt)、[整合后端](test-integration/server-after.txt)和[整合前端](test-integration/web-after.txt)均为 0 差异。git diff --check、[监控](test-integration/base-range.txt)、[后端](test-integration/server-range.txt)、[前端](test-integration/web-range.txt)逐提交对比完成。独立候选导出及全流程复验另记。

### 基线整合后首次异常调查

- 两个 SQL 源码子树与上一候选相符。初次普通模式通过，竞态模式中 TestLostCommitReply/report-commit 出现状态差异。首轮用例在比对状态处即结束，未采集独立行数。该用例丢弃的是控制库完成报告的应答，本身没有约束目标库一定赶在事务时限内成功。回到 Coding 核对目标库 300 ms 窗口、实际持久化与恢复语义。保留原六个必须通过的子例，补充外部断言，实测目标库已提交和目标库超时两条路径，在上报响应丢失时各自确认业务行、回执、重启后状态、重复确认、终态事件。测试不修改执行器。
- MCP 的 250 ms 竞争窗口、运维的单查询截止和 Vite 导航 3.5 秒均不调大。保留原失败，各用全新隔离夹具串行复测，补跑跨进程、重放及授权断言。首轮失败不能单凭并行推断原因。若隔离后仍存在差异，继续排查。原始业务代码、配置及锁文件不变。

## 2026-12-28 整合后 5.2 回退修复

- 首代验收范围与整合过程见 [交接](review.md)。15dff84 + 71dcf72 串行功能验证后，完整压力脚本第二轮写组失败。见[原始复算](test-integration/failed/verification.txt)。不延用先前达标结论。
- 失败断言　真实临时 PG16 上先让外部修改使预览过期，在实际回滚后用管道延迟应答 800 ms。TestRollbackReplyDeadline 在原实现等待 824.85325 ms，得到 EOF 且异常连接仍在池中。retry-rollback-red.log 只选取全部实现文件和用例依赖，绕开同时编辑的另一测试。两次编译失败和一次种子数据缺失均不作红测。修正测试数据后，retry-split-red2.log 确认原输出缺少业务、观测错误分项及峰值调度、最大锁区间结束时刻。
- 实现　先前 defer timer.Stop() 后注册先运行，导致显式回滚尚未返回即解除写入保护。将停止时机移至 defer tx.Rollback() 执行后，保留原 300 ms 计时、100 ms 驱动取消余量和 500 ms 判据。区分错误来源且依旧按总数判零，锁区间仍从尝试加锁开始。使用与正式压力一致的一万行准备逻辑，补独立计数和序列化断言。
- 回归　4dda0fb，go vet -tags browser ./...、压力工具 3 项单测、真实临时 PG 上 6 项定向各 5 遍及全模块 -race -count=1 通过。检查 409、异常连接剔除、无数据变化、零回执及后续查询和新确认成功。见 [retry- 前缀日志](test-integration/server.txt) 和 [3 文件复核](test-integration/server-fix.txt)。
- 边界　该测试确认延迟应答缺口，未证明其造成原压测异常。MaxLockMS 是客户端从尝试获取锁至显式提交或回滚返回的区间。取消抢先触发后台回滚时，不能单独据此判断数据库真实释锁时刻。读锁按真实 PID 另查，压测保留 pg_locks 采样及残留检查。

## 2026-12-28 直连 SQL 模式 · 6.1 与 6.2

后端 4dda0fb 到 4f11fc8，前端复用 71dcf72 原包。使用专属工作树、仅本机随机端口的 PG16.16 合成库。Go 模块设 `GOWORK=off GOPROXY=off`，隔离库由 `QL_SQL_TEST_DSN` 指向。环境权限异常未作为红测。

- 6.1　`go test -count=1 -v -run '^TestDirect' ./internal/console` 首次[拒绝无表配置](direct-sql-1228/directRed.txt)，另用 `python3 -B deploy/production/sql-console/test_deployment.py -v DeploymentTest.test_invalid_deployment_not_enabled` 观察新配置 5 处 2 != 0。增加 directSql 开关和仅 ID 1 校验，角色实时查普通表与可用列，锁内重查。查询及撤权[转绿](direct-sql-1228/redWrite.txt)。部署脚本 4 项通过。旧目标保持原校验。
- 6.2　同命令下 [TestDirectNativeWrites](direct-sql-1228/redWrite.txt) 预览应为 200 实际 403。引擎 `go test -count=1 -v -run '^TestExplicitInsertDefaults$' ./internal/engine` 先观察漏填普通默认列被误接受。按动作核对 PG 权限，普通默认列要求显式提供，保留生成键处理，结构摘要加入预览和提交比较。[绿测](direct-sql-1228/greenWrite.txt)及[结构漂移对照](direct-sql-1228/catalogGreen.txt)通过。
- 回归　`go vet -tags browser ./...`、`go test -count=1 -tags browser -v -run '^Test(Direct|Browser|ExplicitInsert|SingleUse|ReaderRevoked|Access|Catalog|PressureRecovery|PressureBudget)' ./...` 和 `git diff --check` 通过。[实际日志](direct-sql-1228/devEnd2.txt)含两个库、77 表、真浏览器、撤权、默认值、取消确认与锁恢复。压力夹具切换为同一直接模式，性能判据及测量代码不变。

### 2026-12-28 23:59 CST · 读锁释放及百行确认修复

- 5.2、6.2　[正式回归](direct-sql-1228/failed-4f11fc8/fix-pg.log)失败后，单独执行 `go test -count=1 -v -run '^Test(ReaderDrainAfterSlowCancel|DelayedCancelReleasesReader|ConfirmHundred)$' ./internal/console`，在新隔离 PG16 仍[复现](direct-sql-1228/drainRed.txt) 800 ms 探测在 1.15 秒锁释放前结束及 100 行确认 504。未把并行构建归为唯一原因。
- 对取消的读取并行启动受配额限制的探测连接，在回滚完成后采样。沿用 2 秒上限，从取消起给探测 1750 ms，失败重查且只核实相应 PID。[三轮](direct-sql-1228/drainGreen.txt)通过。新增[同 PID 复用红测](direct-sql-1228/reuseRed.txt)后排除观察连接自己的锁。
- `go test -count=1 -v -run '^TestPGBatch' ./internal/engine` 先测得 100 行改、删各发 100 条，期望各 1 条。改用完整主键参数元组，RETURNING 不依赖行序，按主键和每列值逐笔核对，缺、重、错键或值不一致均拒绝。新增保留逐行生成键对应关系。锁预算和行数阈值未放宽。
- 两轮[联合回归](direct-sql-1228/fixesGreen.txt)通过。执行 `go vet -tags browser ./...`、`go test -v -count=2 -run '^Test(ReaderDrain.*|DelayedCancelReleasesReader|CancelledReaderReleasesTable|Direct.*|PGBatch.*|PGApply|PGComposite|ConfirmHundred|LockReserve|RollbackReplyDeadline|ApplyAtomic|PressureRecovery)$' ./internal/console ./internal/engine` 和 `git diff --check`。随后独立导出正式复测。

## 2026-12-29 直连操作和授权复核（6.1、6.2）

- 后端 d4f9c9fb04e15a0bacb4db539bf1b6b84544830f，前端 71dcf72。TestDirectScopeAcrossRestart 初测省略 tables 后再用空数组重启，历史应为 1 实为 0，状态应为 202 实为 403。直连采用独立的授权摘要，保留按实际操作重核权限及旧清单摘要。TestDirectProtectedEntitlements 初测两张权限表可见且查询与预览得到 200，补充保护 mcp.compute_limits 和 public.backtest_evidence_access，保留普通同名表的识别。两用例及关联的 8 项回归通过。
- [跨库故障首测](direct-sql-1228/statusRed.txt)在第二库离线时查看第一库已提交结果得到 503。先以当前操作者与审计记录定位数据库，重查该库权限，撤权后仍返回 403。两个独立库同名同键逐一验证增删改预览、取消、错库拒绝、写回与回执。
- 原配置浏览器首次确认失败没有可证明的根因。补充不含 SQL、令牌及数据的状态码、步骤和持锁时长，[两种模式各 4 轮通过](direct-sql-1228/browserDiag.txt)。未放宽断言。
- [跨库修复后联跑](direct-sql-1228/statusGreen.txt)跨库通过，TestPressureRecovery 有一次全表锁残留。将进程、锁类型及连接状态与原全表检查一并采集，保留原时限、范围和返回即无锁断言。[单项重复 14 次](direct-sql-1228/lockDiag.txt)通过，未能确定该次持锁来源。[定向联合回归](direct-sql-1228/lastResult.txt)共 22 项通过。执行 `go vet -tags browser ./... && go test -v -count=1 -run '^Test(Direct.*|ReaderDrain.*|DelayedCancelReleasesReader|CancelledReaderReleasesTable|ConfirmHundred|PressureRecovery|HistoryOrdering|Revoked.*|DriftAndEpoch|Interrupted|Audit)$' ./internal/console && git diff --check`。独立正式测试仍需验证。

### 2026-12-30 · 已上线核心站点整合

原分支保留不动，后端第 4 代与前端第 3 代均在持久目录。按原顺序 -x 重放，整棵 Git 树分别等于试合 fdd87e01 和 3251b009。来源关联、文件清单与执行权限核对通过，两仓 diff --check 无误。前端 App.tsx 保留当前路由选项，AppLayout.tsx 在原管理员及运维权限之外增加 SQL 入口条件。整合结果未含在先且尚未上线的股票目录。

[候选记录](deploy-1230/core-candidates.json) · [逐提交对照](deploy-1230/core-diff.txt) · [试合记录](deploy-1230/trial.json)。本轮只迁入已验收范围的既有实现，未增加新业务行为。原任务失败、修复与回归证据保留，禁止用旧版通过结论替代本轮复测。
