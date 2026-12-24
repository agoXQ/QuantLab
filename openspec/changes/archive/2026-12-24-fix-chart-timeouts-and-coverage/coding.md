## 实现版本与范围

2026-12-24。QuantLab 6785efc 与 QuantLab-FE 5df1e93，均在已确认 dev 基线的第 1 代独立工作树完成。只涉及副图、上游四类数据集和隔离夹具。生产补数、发布和市场宽度不属于本次编码结果。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

|任务|失败断言与入口|最小改动及回归|
|---|---|---|
|1.1 AC-20|market_ingest/chart_test.go TestChartProjection 最初报 chips reads money_flow 等 11 条|chartQuery 按白名单合并依赖，元数据和明细分离。TestChartRevision 覆盖事件、混合与撤回。|
|1.2 AC-20|TestMarketFlowBound 报 market flow scans outside window|限定市场资金日期，行业成员使用完整主键。TestCombinedChartWindow 检查 240/249/250/251 日。TestChartWindowHTTP 通过本地 RPC 核对沪深北 30 次，最大 109.83ms。生产等规模冷读由 Test 单列。|
|2.1 AC-21|cmd/market-backfill/chart_coverage_test.go TestChartPartial 沪市 2019 行返回 complete、新增修订 1|syncDays 提交前查交易市场，回归显示 partial 缺 BJ、SZ 且修订不变。|
|2.2 AC-21|同测试另三类缺片均为 complete。TestPublishedChartValues 报 null buying value counted as valid|按当日行情与 ETF 资料核对代码及字段，保留零值，TestChartMarketRules 检查单市场、无参照及事件豁免。|
|3.1 AC-22|TestRepairChartDay 报 complete checkpoint masked missing markets|AuditChartDay 忽略旧完成标记，定向重取并复查。TestAuditSessions 在模拟 12 月 18 日完成修复，TestPublishedChartValues 在 24 日复查接口单位。|
|3.2 AC-22|TestRepairChartDay 报 stale evidence accepted、budget failure lost、dropped previously valid same-day code。TestAuditSessions 报休市仍发请求|锁内检查日期与修订，复用 Save、RecordPending。拒绝过期和休市，预算失败可续跑、已完整跳过，保护同日旧值。|
|4.1 AC-23|scripts/chart-status.browser.mjs 在实际组件和 HTTP 模拟下 timeout 为 false|ApiError 保留传输码，hook 隔离请求。验证网关与客户端超时、断网、403 和 409 重取历史。|
|4.2 AC-23|同脚本 empty 为 false|ChartWorkspace 按副图缓存空态，零值不判空，保留重试。浏览器混合组恢复及七种视口回归通过。|

复验命令为 go test -count=1 -v ./app/market/infrastructure/postgres/market_ingest ./cmd/market-backfill ./app/market/internal/server ./app/gateway/interfaces/handler ./app/training/internal/server 和 go vet 对前两包。PostgreSQL 16 使用各自独立测试库。单独启用 CHART_WINDOW_HTTP 和本地服务夹具。前端执行 node --test scripts/chart.test.mjs、node scripts/chart-status.browser.mjs、node scripts/chart.browser.mjs、tsc --noEmit 及变动文件 ESLint。未启用的非目标集成用例不计为通过。

### 操作边界

market-backfill 使用原有 incremental、显式 start/end、单数据集。仅 CHART_AUDIT_ONLY=1 时经 OpenExisting 持采集锁，按已有日历逐日只读输出 JSON，Gap 非空需人工核对来源和发布时间。单日修复通道要求 CHART_REPAIR_REVISION 与已核查清单一致，缺失修订为 0。审计与修复开关互斥，禁止设置在常规定时服务。仅在生产审批后执行实补。两融以当日交易市场及同日既有代码为参照，无法单凭日线证明交易所内首次返回的每个融资标的都齐全。ETF 使用当日基金行情和已收录 ETF 的上市日交集。

## 1.2 冷读回归失败后的修正

2026-12-24。6785efc 在三地资金流和组合共 6 次冷查均返回 504。TestChartFlowMemberWindow 在两组均报 flow probes each industry。75eb933 先按代码和日期选取成员，再按日期选唯一行业，新增同日多行业断言。五包回归、go vet 和前端 npm run lint 通过。隔离冷测 30/30 成功，生产只读 SQL 仍超预算。1.2 保持未完成，后续修正未作为发布候选。

## 第二版开发复测 · 2026-12-24

后端 51a8b11，前端 5df1e93。第一次失败保留在 cold-read.md。隔离 PostgreSQL 16 与本地 HTTP 夹具，未写生产。

- 任务 1.3 TestMonthPublishing 首次报 missing monthly publication storage。增加显式 month.sql、月批归并与事务清单。回归小数、零、唯一行业、重跑、读写权限。
- 任务 1.4 TestMonthUnproven 首次报 published without daily revision。增加日线修订覆盖、最新可见全量向量、月锁、条件切换及独立命令与采集退出钩子。TestMonthInterruption 模拟发布期间变更、互斥与回滚续跑，TestMonthRead 验证撤回、部分修订、失效及坏摘要。采集 saveDaily 在同一事务删除重写各投影、发布修订及批次状态，原始筹码和两融取最新可见未撤回修订。刷新失败独立重试。
- 任务 1.5 隔离库隐藏原投影后，已发布月份仍查询原表触发 42P01。新增开关、只读角色、同快照整页回退。逐字节对照跨月 240、249、250、251 点、行业歧义和事件。复测版本冲突、训练遮罩和 3 个跨市场 240 日全组样本。
- 任务 1.6 和 1.2 原版六次 504，第一次修正生产只读 6928 ms。第二版开发阶段 90086360 条修订明细、36553984 条成员。初次未 ANALYZE 的计划读 7693 页，初始化增加 ANALYZE 后每组约 142 页，13 月存储 66576384 B，初建 WAL 增量约 71 MiB、累计临时写入约 2.76 GiB，逐月串行约 5 至 9 秒。stage.log 在请求时限内额外等待 1650 ms 模拟磁盘开销，15 次首查最长 1849.22 ms，复查均通过。开关关闭验证旧读，前端基线与上一轮一致。真实环境仍需切换前影子核验。五包测试见 /tmp/ql-chart-tests-v2b.log，训练与原回归通过，非目标跳过项不作通过依据。

## 2026-12-24 上线后回归 2.1 和 2.2

生产 ETF 参考目录实际混有 LOF，深市 16、沪市 50 系列在历史份额表中零行，2026-12-23 恰好误报 342 只。TestChartETFUniverse 首次实测误拦四只，修正按代码段并保留明确 ETF 名称，回归新系列缺失仍阻断。历史两融 255 个缺 BJ 日恰好截止 2023-02-10。依据 [北交所启动公告](https://www.bse.cn/important_news/200015060.html)，TestChartMarginOpening 先复现 2023-02-10 报 missing 1 BJ，再限制起算日并覆盖 2 月 13 日。五包及 vet 复测通过，证据 /tmp/ql-chart-tests-etf2.log。仅采集修正，不更改已上线服务。

任务 2.2 追加验证。d13bb3f 的独立测试与构建运行 5、6 通过后，真实数据出现相同成交量额的 158008.OF 和 158008.SZ 两个代码。份额只按沪深交易所代码发布。增加别名先复现 missing 1: 158008.OF，再限制 ETF 适用交易所，五包及 vet 通过，见 /tmp/ql-chart-tests-etf4.log。旧导出不作新候选通过依据。
