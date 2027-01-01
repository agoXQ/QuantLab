# PRD v2.7 · TD v1.7 日线回测验收

**本次确认范围内的技术验收通过，待用户验收。** 未部署。

## 环境与版本

2026-12-29，macOS arm64、Go 1.25.0、PostgreSQL 16、Node 24.11.1、npm 11.6.2、Chrome。以本次确认的交付范围验收。旧版[首次失败](test-report-v16.md)及[历史 168 项逐项结果](acceptance-v15-168.md)保留。此次使用专库、模拟身份、交易日和行情，未操作生产。研究模式标识取自服务端签名预检的样本配置，客户端不能通过直接创建自行注入。

|仓库|提交|测试 / 构建运行号|两次导出相同的 Git tree|
|---|---|---|---|
|QuantLab|1998226|5 / 6|1669d2d3880d86d814017b5cb7ad2b184dcbb33c|
|QuantLab-FE|274a60f|3 / 4|ed782ee66b68501c612877532b9271b52ab10044|

完整提交和导出路径见 [isolation.json](isolation.json)，依赖和制品摘要见 [gates.json](gates.json)。后端锁摘要沿用 go.work、go.work.sum、app 下按路径排序的 go.sum、根 go.sum 拼接。前端依赖按 package-lock.json，制品为 dist 内按路径排序的逐文件 shasum -a 256 输出再取 SHA-256。候选只作本机验收。

## AC、场景、命令、预期、实测、结论与证据

### 缺陷与复验范围

- 原 TestRetirementFeedback 确认缺开盘和已知退市均报 EXECUTION_FAILED。TestDelistingModes 另发现无挂单可能继续计价、挂单可能先触发缺价。TestFrozenDelistingDate 还发现证券主档的退市日虽已参与覆盖计算，却未进入快照。后端 09b9238 和前端 274a60f 修正。
- 后端 run 3 常规回归和退市联验通过。扩展 TestResearchRun 首次因 price-test 无原始限价返回 OPENING_EVIDENCE_MISSING，未放宽校验。夹具增加完整修订、原价与交易所。中途缺 revision_scope 属测试环境问题。1998226 只修正集成测试，分别验证缺绑定、提交前撤回和交易服务接受后的行情变化。

### 判定口径

下表的通过只指 D14、D15 保留的验收场景。AC-13、14、20–22 本轮只验缺证保护和既有读取路径，新增来源和全市场补齐延期。旧样本 114 个交易专项通过、14 个退市中断、40 个调用受限，未将 14 项重新计为交易成功。分段指标和固定测试账户的历史局限仍见[原始证据](acceptance-v15.md)。

|验收项|本次验证|通过用例示例|结果|
|---|---|---|---|
|AC-01|目录名称及受限集合与 168 项表一致|TestAdmissionMatrix、TestPhaseOneCatalogue|通过|
|AC-02|目录、MCP 和用途标识一致|TestCatalogueAdmission、TestPhaseOneMCPPreview、TestContextPurposes|通过|
|AC-03|基础表达式与分支隔离|TestPhaseOneReplay、TestPhaseOneRules|通过|
|AC-04|滚动窗口和临界周期|TestPhaseOneWindows、TestPhaseOneBoundaries|通过|
|AC-05|状态历史不足不得当成可执行|TestStrategyPreviewShowsStateWithoutSaving、TestPhaseTwoContinuation|通过|
|AC-06|当日横截面及引用边界|TestPhaseOneSection、TestFrozenSectionEvidence|通过|
|AC-07|截止时间、生效日和可见性隔离|TestUnifiedTime、TestAdmissionEndOfDay|通过|
|AC-08|授权范围、账户与其他用户隔离|TestFreshGrant、TestBacktestPinsAccountSnapshotForCallerAndProfile|通过|
|AC-09|嵌套限制和整份规则检查|TestRestrictedAdmission、TestResearchRuleReadiness|通过|
|AC-10|原版重试及版本变更|TestOriginalVersionRetry、TestPhaseOneRollback|通过|
|AC-11|逐调用证明，拒绝项不计交易成功|TestAdmissionMatrix、TestDirectDeferred|通过|
|AC-12|冻结输入复用及窗口间隔离|TestFrozenReuse、TestReplayPricesDoNotLeakAcrossDaysOrWindows|通过|
|AC-13|身份不明时拒绝，区间内退市日进入冻结输入|TestFrozenIdentityFailsClosed、TestFrozenDelistingDate|通过|
|AC-14|可信时间与冲突、并发重导、撤回|TestPublicationGuard、TestEvidenceBatch、TestConcurrentDistributionBatch|通过|
|AC-15|三日预热缺口和撤回复验|TestThreeDayWithdrawal、TestWithdrawnPreview|通过|
|AC-16|含费用整手预算和现金边界|TestBudget、TestCashOrder、TestCashOpen|通过|
|AC-17|持仓与成交约束、卖出和重复执行|TestCashFence、TestDecisionMatch、TestDecisionRetryIsolation|通过|
|AC-18|退市、持仓与普通错误分离，旧版本回放|TestDelistingModes、TestRetirementFeedback、TestOriginalVersionRetry、TestSafeFailure|通过|
|AC-19|按参数拒绝、旧策略兼容与预检不生成任务|TestRestrictedAdmission、TestDeferredBeforeFreeze、TestDirectDeferred、TestWithdrawnPreview|通过|
|AC-20|板块来源、更名、名称冲突与股本精度|TestIndependentSector、TestSectorRename、TestDatedName、TestShareHistoryExact|通过|
|AC-21|权益重复和未绑定原版受限|TestEntitlementOrder、TestUnboundReport|通过|
|AC-22|指数收盘独立、证据冲突和缺字段拒绝|TestCloseProjectionRejectsUnverifiedFields、TestConflictingArchive、TestV15History|通过|

### 候选命令与实测

- QuantLab 运行 5，GOMAXPROCS=4。QL41_PG、QL_TEST_PG 指向空库。执行 `go test -json -p 1 -count=1 -timeout 10m ./app/backtest/... ./app/formula/... ./app/gateway/interfaces/handler ./app/mcp/interfaces/transport ./app/market/infrastructure/postgres ./cmd/market-backfill`。35 包通过，1,433 条通过、136 条跳过，另 57 个包级 skip。计数含子测试。TestAdmissionMatrix 实际输出 94 静态就绪、28 需状态历史、6 需快照、40 拒绝，合计 168。
- MARKET_INGEST_TEST_DSN 指向另一专库。执行 `go test -json -count=1 ./app/market/infrastructure/postgres/market_ingest -run 'TestConcurrentDistributionBatch|TestDatedName|TestAdmission|TestV15History|TestUnboundReport|TestEvidenceBatch|TestPublicationGuard|TestConflictingArchive|TestCloseProjection'`。13 条通过，无跳过。
- MCP_TEST_DSN 使用独立空库，QL_REPORT_BROWSER 指向前端运行 3，设置本机 Playwright 模块、Chrome 通道、Vite 地址。执行 `go test -tags integration -p 2 -count=1 ./app/backtest/tests -run '^Test(DelistingHTTP|ResearchRun|ResearchContracts)$' -v`。三项全部通过，合计 72.503 秒。模拟身份和交易行情，真实使用本地 SQL、内存队列、gRPC、HTTP 读取网关。普通模式失败状态和安全原因经网关到桌面及手机视口，原条件不可重试。研究模式从库回读 5 个日终截面、2 个委托、1 笔买入，退市卖单取消，剩余资产等于前一日现金。策略授权、预检、确认、提交、遗漏回执协调、重复投递、撤权和旧版本回放复验通过，两个私有版本对应两个完成任务，原版本保留，无待处理操作。
- QuantLab-FE 运行 3、4 分别执行 `npm ci --offline --no-audit --no-fund`。运行 3 执行 `npm run test:formula` 通过 5 项。Vite 配合 `node --test scripts/settlement.browser.mjs` 通过 3 项模拟接口测试。上述真实网关专项额外调用 settlement.live.mjs，视口 1440 和 390 像素。
- 后端运行 6 执行 `go build -p 2 -o dist/ ./app/backtest ./app/formula ./app/gateway ./app/mcp ./cmd/market-backfill`，前端运行 4 执行 `npm run build`，均成功。临时测试库、随机凭据及开发探测日志已清理。

## 遗留风险及复验

仅对有可信退市日期的持仓执行退市分流，普通缺行情仍按缺证处理。研究假设不等于退市真实回收金额。旧报告不重算。跳过项不计入通过。未复跑生产全市场多年样本、未恢复 40 个受限调用、未重测并发或部署生产。再次开放或扩大样本范围需单独验证。
