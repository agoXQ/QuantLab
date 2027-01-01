# 管理员重置密码链接 · Coding 交接

## 实现版本与范围

2027-01-01，按 [TD v1](design.md) 与 [任务清单](tasks.md) 开发。审批摘要见 [review.md](review.md)。保留原先独立的自助找回需求。本次未接入邮件、查询工具写权限或线上数据。

- 站点管理员 ID 1 经会话、权限清单、核验声明与管理员口令复核，可为符合资格的普通账号签发或撤销链接。原始令牌仅从本次成功响应交给当前弹窗，复制后清除，已复制的外部副本须靠撤销、补发、到期或使用失效。
- 设密页先清 URL 片段，预览不消费。成功事务更新凭据及会话版本、消费链接并写入审计。旧访问与刷新凭据失效。响应丢失需先查状态或尝试登录。
- 配置保持关闭。部署前须复核权限来源、运行身份、同机 socket、HTTPS 终止层和日志配置，执行数据库授权与旧实例排空检查。关闭重置后仍需保留会话校验。见后端 deploy/production/PASSWORD_RESET.md。未执行生产操作。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

每行对应任务号和 AC-16 子项，详细场景以 [规格](specs/admin-password-reset-link/spec.md) 为准。部分最初的集成失败停在共享的第一个 HTTP 请求，后续断言在接通入口后才执行。下表记录真实首次失败点以及后来发现的具体回归。工具链缺失、隔离库配置、前端拦截范围和 Playwright 上下文设置错误已修正，不计为行为失败。

| 任务 | AC | Red 实际失败 | Green 最小实现及重构回归 |
| --- | --- | --- | --- |
| 1.1 | 16.1 / 16.3 | TestResetMigration 期望两列，旧库读到 0。TestPolicyDrift 初次允许漏掉 90，受限角色缺行锁列。 | 增加版本、触发器、策略代次、清单与最小授权。TestResetMigration 重复迁移、TestResetDrift、TestResetRestrictedRole、TestResetManifestCAS 和清单测试通过。 |
| 1.2 | 16.1 | TestResetBoundary/lookup 未认证期望 401 实得 404。TestResetFlows/lookup 首次查询期望 200 实得 404。 | 按邮箱精确匹配，按资格脱敏并签查询凭据。复测大小写、空结果、受保护账号、普通账号越权及审计不可用。 |
| 1.3 | 16.4 | TestStaleProfile 用旧资料快照更新恢复了旧密码。 | 拆分两套仓储字段写入，用资格版本约束晚到的登录、普通改密与状态更新。TestStaleProfile、TestResetTwoDevices 及 User 原有回归通过。 |
| 1.4 | 16.5 | TestResetFlows/audit_down 首次期望 503 得 404，audit 的业务前置请求同样失败。 | 独立记录受理、失败和限流占位，成功审计与业务一起提交。复测审计异常、90 天清理、未决保留、限额和左开窗口，TestResetAuditRetention、TestResetRemaining、TestResetLimitWindow 通过。 |
| 2.1 | 16.1 / 16.2 | TestResetFlows/reauth 未能取得目标，200 得 404。TestResetBoundary/issue 要求 401 得 404。 | 加入身份、核验声明、复核口令、目标重验、独立随机凭据及摘要。复测篡改、缺声明、连续五次失败和限流，正常签发仅首次返回链接。 |
| 2.2 | 16.2 | TestResetFlows/replace 和 revoke 的首次查询为 404，缺少撤销入口。 | 同一目标串行化，按编号撤销，补发原子覆盖。TestResetResendRaces、TestResetConcurrentClose 复测 59/60 秒、失败保留旧链接、双发、与消费竞争及撤销旧编号。 |
| 2.3 | 16.3 | TestResetFlows/preview 原先无法取得链接，inspect 期望 410 得 404。TestResetUTC 在非 UTC 库返回当地偏移。 | 预览不消费，锁内取库时钟并统一 UTC。TestBoundaries、TestResetBadInputs、TestResetUTC、TestResetIssuerDisabled、TestResetDrift 覆盖 899/900/901 秒、口令字节与确认、账号资格恢复。 |
| 2.4 | 16.3 / 16.4 / 16.5 | TestResetFlows/race 起初查询得 404。TestResetHashFailure 损坏的旧哈希仍返回 200，期望 503。 | 区分校验异常和密码不匹配，事务写入密码、版本、消费和审计。双提交只有 200 与 410。TestResetConsumptionFailure、TestResetOutage 及 audit 验证回滚和重试前预览。 |
| 3.2 | 16.4 | TestPairVersions 两枚令牌均缺 sv。收紧通用校验时既有 SQL 和身份测试暴露兼容回归。 | 登录、签发、刷新绑定同一版本，旧令牌缺声明按 0，非法值拒绝。保留原 Verify 契约与严格身份提取分工。CheckSession 生成代码编译，TestPairVersions、TestResetTwoDevices 及原有鉴权用例通过。 |
| 3.1 | 16.1 / 16.5 | TestResetBoundary 六个分支均 404，期望 401、410 或 403。TestResetProxyInput 空查询串得 200，期望 403。 | 外层分派、同源、固定字段、大小上限、独立请求号和 Unix socket。复测六操作、错误不回显、拒绝外来身份和无效正文，回归通用入口及 SQL。 |
| 3.3 | 16.4 | TestResetSessionUnavailable 得 500 而非 503。TestRevokedBearerCannotFallBack 仍到达 gRPC 业务处理器。 | 接入主库版本判定，禁止显式失效凭据回退。TestResetSessionQueryBudget 断言匿名 0、登录 1 次校验，TestResetSQLRevoked、Gin 和 gRPC 中间件回归通过。 |
| 4.1 | 16.1 / 16.2 | 旧前端等待注册邮箱输入框超时。普通用户直达页测试曾仍发权限请求。 | 独立入口、授权加载、目标与确认状态隔离。复测编辑清理、普通用户、无结果与服务失败、缺核验禁用。 |
| 4.2 | 16.2 / 16.5 | 旧前端复制用例无法找到注册邮箱，无法进入交付步骤。 | 链接限弹窗内存，复制成功清理。复测失败再试、关闭不可取回、取消撤销、签发未知不重发，联调验证撤销成功。 |
| 4.3 | 16.3 / 16.4 / 16.5 | 旧前端手机视口等待新密码超时。双标签切换后重开，第二次请求仍用旧身份。 | 独立页面先清片段，重开、提交及登出前核对当前持久会话。复测双标签、异账号、纠错、响应丢失、窄屏和无自动重放。 |
| 5.1 | 16.2 / 16.4 / 16.5 | TestResetProxy 缺少五项代理保护。TestResetBrowser 的成功与丢包路径在同页再开链接时等待无效提示超时。 | 补齐代理配置、hashchange 与旧页面清理。三条浏览器联调通过，TestResetTwoDevices 检查应用日志与审计无秘密标记，代理语法及配置断言通过。 |
| 5.2 | 16.4 | TestResetRollbackSwitch、TestResetFailClosed 关闭再恢复或权限回切后，原链接仍 200，期望 410。 | 策略更新事务使受影响链接永久失效，关闭期拒绝处理。复测受限授权、迁移、双设备旧令牌、关闭版登录、清单不一致及恢复回读。D8 数据及限制见下。 |

### 测试入口与执行结果

使用两仓第 1 代独立工作树、Docker PostgreSQL 16 临时库、虚构账号、Chromium、测试用本机 HTTP 与 Unix socket。未连接生产。DSN 通过环境注入，严禁把会截断夹具的测试指向业务库。命令在对应工作树执行。

| 范围 | 入口与实际结果 |
| --- | --- |
| 1、2、3、5 | app/user/tests/reset_test.go、app/user/domain/passwordreset/reset_test.go、app/user/tests/middleware_test.go、app/gateway/reset*_test.go、pkg/resetwire/reset_test.go。设置 USER_TEST_DSN、USER_STATS_TEST_DSN 与 RESET_TEST_DSN，后者独占 reset_flows。初期运行 `go test -count=1 ./app/gateway -run '^TestReset'` 及 User 定向测试。最终 `go test -count=1 -v ./app/user/... ./app/gateway/... ./pkg/resetwire` 通过，179 条 PASS（含子测试），8 条既有可选用例跳过，见下。 |
| 竞态 | `go test -count=1 -race -json ./app/gateway ./app/user/tests ./app/user/domain/passwordreset ./pkg/resetwire -run 'Test(Reset\|Revoked\|StaleProfile\|PairVersions\|Boundaries\|PolicyDrift)'` 有 51 个通过记录，含子测试，无跳过。另对 ConcurrentClose、ConsumptionFailure、SessionQueryBudget 连跑 3 次通过。 |
| 编译和静态检查 | `go vet ./app/user/... ./app/gateway/... ./pkg/resetwire` 及 `go build ./app/user/... ./app/gateway/...` 成功。backtest/internal/svc、mcp/interfaces/transport、portfolio 和 training 用 go test -run '^$' 只验证编译。 |
| SQL、配置 | 在 app/sqlconsole 独立隔离库设置 QL_SQL_TEST_DSN 运行 `GOWORK=off go test -count=1 ./...` 通过。deploy/production 下 `python3 -B -m unittest test_reset_policy` 2 项通过。将 nginx.conf 作为默认站点用 nginx:1.28-alpine 离线运行 nginx -t 成功。迁移回读另将 reset_flows 的 pg_dump -Fc 流送至空库 reset_restore，账号行数、会话与资格版本总和、审计行数、策略代次两侧均为 4 / 0 / 0 / 62 / 47。 |
| 4 | 前端旧基线独立导出复验，纠正 API 拦截范围后 3 项仍失败。最终 `node scripts/password-reset.browser.mjs` 9 项通过。变更入口、页面、重置模块和测试脚本的 ESLint 通过，`VITE_FORWARD_ENABLED=true npm run build` 成功，含 5 个已有浏览器回归。 |
| 5.1 | 构建前端后，设置 RESET_BROWSER_TEST 为前端 scripts/password-reset-live.browser.mjs 绝对路径，在后端执行 `go test -count=1 -tags resetbrowser ./app/gateway -run TestResetBrowser -v`。正常、提交成功后丢包、撤销 3 项通过。Chromium 用独立管理员和手机视口用户上下文，拦截合成域名请求，重置接口走真实 Gateway、User 处理器和 PG。非重置 API、管理员初始登录、剪贴板与站点域名为夹具，未覆盖线上 TLS、真实投递或外部日志采集。 |

8 个无关的既有跳过项不计入通过。BreadthBrowser、CommunityReactionsBrowser、FundRankingsBrowser 和 PatternHTTPFixture 需额外浏览器或手动环境，ChartWindowHTTP 需行情 RPC，CommunityReactionsHTTP、ForwardHTTP、SidebarDirectoryIntegration 需各自专库。此次重置相关定向测试均已注入所需隔离环境，带标签的联调和负载单独运行。

### D8 开发环境对照

[逐轮读数](coding-load.csv) 含预热轮 0。使用 `go test -count=1 -tags resetload -timeout 25m ./app/user/internal/server -run TestSessionLoad -v` 对照。RESET_LOAD_DSN 指向单独的 reset_load，虚构用户 42。旧版从后端起点导出，使用同一测试文件，删去 BEGIN VERSION CHECK 至 END VERSION CHECK 的新协议回调。新版在开发期间启动，之后的修改涉及重置时间格式、网关限流、测试和格式，未改动所测普通读取路径。此为开发对照，整版候选需在 Test 独立导出后复核。

两版同机、每组池上限 8，各档同时运行。预热 60 秒，三轮各 300 秒，每客户端每秒两次混合读取，匿名占 25%，登录占 75%，每组每 10 秒另做一次刷新。经过 Gateway 鉴权中间件、本机 gRPC、User 和 PG。两版各 73,800 次正式读，非 200 与 5xx 均为 0。下表各列为三轮中位数，延迟为毫秒。池等待为每轮连接等待事件数，包括刷新。

| 并发 | 版本 | 读请求/秒 | P50 | P95 | P99 | 池等待 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | old | 2 | 2.750 | 6.756 | 16.619 | 0 |
| 1 | new | 2 | 3.997 | 10.216 | 30.015 | 0 |
| 10 | old | 20 | 2.915 | 8.441 | 16.012 | 1194 |
| 10 | new | 20 | 4.247 | 11.415 | 30.696 | 1879 |
| 30 | old | 60 | 4.618 | 13.487 | 28.751 | 13196 |
| 30 | new | 60 | 7.849 | 22.450 | 57.106 | 25781 |

30 并发时 P95 增加 8.963 ms，池等待接近翻倍。独立测试断言普通请求版本查询匿名 0、已验签 1，双设备重置后旧令牌放行 0。压测期间另在同一 PG 实例的 reset_flows 执行重置及并发用例，重置不计入普通读取分位数。测试按固定速率发请求，同机有构建与回归干扰。当前 bcrypt 为同步调用，隔离功能夹具用低成本参数，没有单独的排队指标。该对照不能推断最大吞吐、真实 bcrypt 成本下的容量余量或生产达标。Test 需结合真实成本和目标预算复核池等待和高分位，不能关闭版本检查以降低耗时。

## 开发来源与冲突处理（适用时）

两仓均为 retained-v2 第 1 代，分支 codex/add-admin-password-reset-link-1。独立启动器 candidate inspect 对照提交清单和完整差异，git diff --check 通过。没有带入共享工作区未提交内容、未发布第三方提交或合并提交。

| 仓库 | 起点 | 来源提交（先后顺序） | 范围 |
| --- | --- | --- | --- |
| QuantLab | 5a7f284e221a84f7d550ac9eaad7042bc234badd | b5bc7adc6c21241e88352da4f9c04daae8d21b5c | 48 个文件。核对协议和生成文件、应用与仓储、鉴权与路由、部署 SQL 和代理、测试。 |
| QuantLab-FE | 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd | 80c2bda97eb46412a8fe0c2ac0e54998fae82e93、a2dfe8e9da1cfe406882021ed9c649252891792c | 11 个文件。核对入口拆分、管理页、公开页、切换账号修复、样式和浏览器用例。 |

后端 protobuf 生成使用与仓库匹配的 protoc 33.2，未变更依赖清单。前端构建产生的 tsconfig.tsbuildinfo 已还原，忽略项 dist 与 node_modules 属于本地构建和依赖，不纳入候选。完整摘要见 [交接](review.md)。无试合冲突处理或版本验收记录。本阶段未试合主干、推送、部署或开放功能。

## Test 回流 · 5.1 · AC-16.5

2027-01-01。原端到端脚本没有启动真实 RPC 统计拦截器。首轮 TLS 夹具在本机启动 Linux 二进制、Nginx 和 PG16，运行 [tls_accept.py](evidence/test-01/tls_accept.py)。[首次失败](evidence/test-01/tls_accept-01.log) 预期各层均 0，实际应用层 36 个标记命中 15 个。检查确认 go-zero 默认服务端统计写入登录、注册与刷新请求正文。客户端异常与慢调用也可能包含正文。

后端提交 5cd8575d0c732c4527418aacf3564579655da6dd 对注册、登录、刷新及普通改密方法配置服务端 IgnoreContentMethods 与客户端 DontLogClientContentForMethod，保留原有排除项与耗时统计。未改协议或权限。新增 TestCredentialRPCLogPolicy 检查四类凭据及配置保留。编译开发修复并重建空隔离环境，[同脚本复验](evidence/test-01/fix-accept.log) 各层 36 个标记均零命中，31 个请求审计闭合。go vet 和 [Go 回归](evidence/test-01/fix-go.log) 覆盖 ./app/user/... ./app/gateway/... ./pkg/resetwire。原候选不可交付，以重新冻结的 Test 报告为准。
