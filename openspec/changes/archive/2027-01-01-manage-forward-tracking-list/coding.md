# 模拟盘跟踪与赛事排期 · Coding v1

## 实现版本与范围

2027-01-01 按 [PRD v4](prd.md)、[TD v1](design.md) 和 [任务](tasks.md) 在前后端独立工作树开发。实现范围含跟踪列表、名额、个人移除、月赛、人工赛、报名与收官。无生产数据操作，无主干合并或发布。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

| 任务 | 验收 | 测试入口 | 首次行为失败 | 实现及回归 |
| --- | --- | --- | --- | --- |
| 1.1 兼容升级与约束 | AC-10、AC-13、AC-15、AC-17、AC-19 | B · TestTrackingMigration | 保留 11 户与安装名额锁的联合断言失败 | 迁移可重复执行，活跃户不能隐藏。L 再验证旧库和空库升级。 |
| 1.2 分组查询与结算投影 | AC-10、AC-11 | B · TestTrackingSummary | 请求一条跟踪记录得到三条，包含停止账户 | 同组游标、未结算与零、补数及同日详情对账通过。 |
| 1.3 并发开户与报名验额 | AC-13、AC-18 | B · TestTrackingLastSlot | 修正测试源指针接收者后，两笔均成功，预期仅一笔 | 用户行锁与独立计数串行保护最后一位，重放、超额和无残留断言通过。R 复跑并发。 |
| 1.4 终止与个人移除 | AC-12、AC-14、AC-15 | B · TestTrackingRemove、TestTrackingPublicProjection | 本人活跃和他人移除均只报输入无效，终态不能移除 | 终态写入一次，私有读、旧命令回放拒绝，榜单不变。回归 TestStop、TestStoppedLease。 |
| 1.5 跟踪接口贯通 | AC-10、AC-12、AC-13、AC-15 | H · TestForwardHTTP | 分组请求没有 quota，移除路由 404 | 网关签名转发、状态冲突、跨用户、移除后旧链接与非法分页通过。 |
| 2.1 整段日历与边界计算 | AC-17、AC-19 | B · TestAdminSeason、TestMonthlyScheduling | 旧服务缺少区间能力，无法证明未来日期 | 区间按自然日逐个校验，47 小时 59 分、48 小时与跨年断言通过。H 中 TestForwardCalendarTail 验证跨年计划与历史缺洞。 |
| 2.2 启动排期与按月恢复 | AC-17 | B · TestMonthlyScheduling | 无自动排期执行入口 | 首次两场、缺日历恢复、多实例并发不重建与下一月接续通过。 |
| 2.3 独立收官与共同日榜单 | AC-14、AC-15、AC-18 | B · TestSeasonClosure | 无人和全退时 waiting=true，未关闭 | 分场落库收官原因及冻结，补齐最终日和移除后榜单一致。回归 TestRanks。 |
| 2.4 公开赛程和指定场次报名 | AC-18 | B · TestTrackingPublicProjection、TestSeasonClosure | 预览缺少比赛名称、末日未齐仍只有 active | 返回场次和阶段，H、E 验证截止、重复、不同场次独立报名和公开投影。 |
| 2.5 人工赛发布事务 | AC-19 | B · TestAdminSeason | 管理查询无法区分无权与无效命令 | 拒绝越权与撤权、预览只读、入参校验、月份共存、原键重试及核实通过。 |
| 2.6 管理接口授权与错误投影 | AC-19 | H · TestForwardRoutes、TestForwardHTTP | 管理列表和结果核对匿名请求 404，预期 401 | 固定路由和签名方法，非授权人查询、创建、结果核对均 403，E 验证有权者发布记录。 |
| 3.1 个人列表数据与状态 | AC-10、AC-11 | W · 3.1 | 旧页自动打开第一个账户，无行和未结算标记 | 分组查询、收益格式、错误重试、空列表通过。 |
| 3.2 一户一行和响应式列 | AC-10、AC-16 | W · 3.2 | 旧页找不到列表行，无法展开 | 14 档容器检查 540、800、945 列变化，展开停止可达、无行溢出。另看实际桌面和手机截图。 |
| 3.3 详情直达与返回 | AC-12 | W · 3.3 | 旧详情没有返回列表链接 | 直达、不可用、历史成交与 E 中按组回退通过。 |
| 3.4 管理确认与请求恢复 | AC-14、AC-15、AC-16 | W · 3.4 | 旧版没有已停止分组入口 | 按编号操作，修正两字按钮可访问名，验证窄屏确认、取消零请求、断网核对与原键重试。 |
| 3.5 所有开户入口共用名额反馈 | AC-13、AC-18 | W · 3.5 | 满额表单无管理入口 | 开启入口统一在表单检查名额，满额禁用并保留草稿，E 验证 10/10，B 验证服务端硬限制。 |
| 4.1 竞技场分区与显式报名 | AC-16、AC-18 | W · 4.1 | 只对一个赛季提供入口。追加异常用例发现读失败会同时显示空赛季 | 可报升序、准确绑定、失败分离通过。原公开榜单与访客重定向回归通过。 |
| 4.2 后台赛事管理 | AC-16、AC-19 | W · 4.2 | 旧后台无赛事名称输入和发布入口 | 权限路由、预览取消、丢回包核对不重复发布及 E 有权创建通过。 |
| 5.1 升级、恢复与负载验证 | AC-10、AC-11、AC-12、AC-13、AC-15、AC-17、AC-18、AC-19 | L · TestTrackingRecovery、TestTrackingUpgradeLoad、TestTrackingAdmissionRace | 排期后日历被修订，缺日期的下一期依然 can_register=true | 复核未来比赛并在补齐后恢复。重复升级保留 11 个跟踪中账户和万条历史，16 个并发请求不越额，R 和 S 复核。 |
| 5.2 跨仓用户旅程 | AC-10、AC-12、AC-13、AC-15、AC-16、AC-17、AC-18、AC-19 | E · TestForwardHTTP 联调 | 原集成服务空库无任何可报名链接，浏览器在首次月赛入口失败 | 向隔离服务注入连续日历和测试账号授权，调用真实调度。首期和下一期可报，发布同日人工赛，跨场报名满 10，退赛降至 9，移除后报名行仍在，访客能打开该场榜单，成功审计恰一条。 |

### 复核命令与结果

以下命令在对应工作树运行。FORWARD_TEST_DSN 为临时容器 PostgreSQL 16 的回环地址，按测试创建独立 schema 或数据库。前端离线 npm ci，VITE_FORWARD_ENABLED=true 的 Vite 监听 127.0.0.1:5284，QUANTLAB_BROWSER_URL 指向该实例。所有日期、策略和资金均为隔离测试样本。

- B　`go test -count=1 ./app/backtest/application/forward` 通过。最初用 `-run TestTracking` 和 `-run 'Test(MarkLoad|AdminSeason|MonthlyScheduling|SeasonClosure|Tracking)'` 记录红灯。既有 TestMarkLoad 过去在单个用户下新建 32 户，与配额冲突。改用四位作者各八户，保留 32 户结算和无重复事件断言。
- H　`go test -count=1 ./app/backtest/internal/svc ./app/gateway/interfaces/handler -run '^TestForward' -skip '^TestForwardHistoryMarketScale$'` 通过。大规模样本单独按 S 执行。新增管理端、移除、分组路由和日历适配器测试。
- R　`go test -race -count=2 ./app/backtest/application/forward -run 'Test(Tracking|Monthly|AdminSeason|SeasonClosure)'` 通过。后端上述包与 forwardrpc、migrations、pkg/forwardissue 的 go vet 通过。
- L　`go test -count=1 ./app/backtest/application/forward -run 'TestTracking(Upgrade|AdmissionRace|Recovery)' -v` 通过。万条历史、30033 条日结，分页 20 条，隔离库一次 25 次调用样本 p50 2.80 ms、p95 3.82 ms。此为开发采样，未完成整版三轮五分钟的对照测量。
- S　`FORWARD_SCALE_DSN="$FORWARD_TEST_DSN" GOMEMLIMIT=2500MiB go test -count=1 ./app/backtest/internal/svc -run '^TestForwardHistoryMarketScale$' -v` 通过。5577 只证券，250 根日线计算约 2.69 秒。较宽范围 go test 在 forward、internal/svc、forwardrpc、handler、migrations 和 forwardissue 无失败，最初 80 个具体用例按环境条件跳过，其中 1 个规模用例已补跑。其余 79 个涉及其他独立行情副本、文档和专用数据库，未计为通过。
- W　`node --test scripts/forward{,-tracking}.browser.mjs` 共 16 个通过。修改文件 ESLint 通过。前端 `VITE_FORWARD_ENABLED=true npm run build` 含 TypeScript 和 5 个 dist 浏览器用例通过。`node --test scripts/forward-config.test.mjs scripts/forward-history.test.mjs scripts/forward-web.test.mjs` 共 9 个通过。
- E　从后端工作树设置 FORWARD_BROWSER_TEST 为前端工作树下 scripts/forward-live.browser.mjs 绝对路径，执行 `go test -count=1 ./app/gateway/interfaces/handler -run TestForwardHTTP -v` 通过。使用浏览器、真实 HTTP、签名 gRPC 与 PostgreSQL，模拟用户、策略、日历上游，不依赖生产环境。

**运行条件**　升级须应用 0009_forward_tracking.sql，确认 SSE 交易日历覆盖，backtest 侧开启已有模拟盘与 worker 开关并显式启用 FORWARD_MONTHLY_ENABLED，赛事管理员由受控授权表 forward_contest_admins 管理，默认无授权。当前仅写入配置样例。切换与回滚按设计执行，个人移除后禁止退回会暴露历史的旧版本。

## 开发来源与冲突处理

两仓均使用 codex/manage-forward-tracking-list-1，第 1 代，保留安装 retained-v2。开发起点由 git ls-remote 核对 dev。主工作树既有未提交改动未带入。

| 仓库 | 开发起点 | 本地提交 | 来源 |
| --- | --- | --- | --- |
| QuantLab | d31ecca24af1397c0425de6a2261efa48165fc79 | 3a38943ed5d4612360c683fb9d0d4b5c5a3c5851 | 23 文件，含 0009、前向服务、网关、配置样例与测试 |
| QuantLab-FE | 7259c8c1469c9649bce7efe3b765df0f7748489b | 35279d8552c447a24ee7ea234f5dcdbbe405e79d | 11 文件，含前端功能、后台入口和浏览器测试 |

两仓 candidate inspect 各一个提交，完整差异分别与 git diff --full-index --binary 一致，逐仓对照变更文件清单。系统 protoc 因动态库缺失无法启动，使用已有独立 libprotoc 33.2 和已安装的 Go 插件从本次 proto 生成两个文件。编译、工具环境问题未作为行为失败证据。未推送、试合或自动迁移旧框架。
