# 实现版本与范围

两仓第一代，详见 isolation.json，TD v1 / P0、P1。未执行生产写入。

## 预期断言

  - 集成测试用指数与跨股混合引用、字段快照、版本修订，断言同一有效版本两端都能准备且引用一致。拆解三处冲突，统一依赖描述与冻结读取。回归六个重叠文件对应的时间截点、上市身份、排名、持仓和缺数保护。
  - 契约测试输入无计划、旧计划、未知版本及相同参数的新建和重试，断言旧摘要不变、新口径可辨、未知版本拒绝、同键结果唯一。新增可选口径字段并绑定冻结版本与起点。回归批量、实验、赛季及旧客户端。
  - 单元和数据库测试给 FILTER 中的 MA250 恰好 250 个合格样本，删除上市日仍可运行。再移除必需窗口样本、引用或独立状态指标前史，断言准确拒绝且没有投递。分离本节点和 X 的历史要求，回归旧版、动态股票池、公式目录和提交重验。
  - 表驱动测试对 N=0、1、2、负数和非整数比较逐日输出与错误，首笔拒单也不得重触发。提取可复用的单步转移。回归旧 tdxFilter、独立选股、TFILTER、TTFILTER 及图表。
  - 单元及竞态测试交换 REF 与 FILTER，断言首日不同、次日能取昨日输出。插入休市、全天停牌和复牌，验证冷却保持。稳定区分证券、调用、规则和运行，按有效样本计算并保留外层需要的结果。回归重复变量、排名多遍、同日读取及预热未知值。
  - 集成测试 D1 前触发、D1 起连续七次为真，N=2 应得 1001001。独立 D2 首日输出 1，原运行分块至 D2 仍为 0。按交易日驱动，维护运行状态与冻结恢复。回归非调仓日、未成交、任务中断和重复投递不重复扣额。
  - PostgreSQL 测试注入预约、收盘后创建、D2 重启、D3 缺数、双 worker、过期租约、提交响应丢失，断言 N=2 的 D4 再触发，补数前无推进。扩充版本化检查点并同事务提交。回归停止、报名、仅下一开盘成交和历史账户。
  - 浏览器及接口测试对照旧报告、重新发起、旧预览、恢复任务、MCP 与批量子项，断言运行起点和口径一致，旧快照不会按新规则计算。接入可选说明，回归字段缺省、研究标签、个人研究入口及图表提示。
  - 服务端并发与浏览器测试注入归档分页、过期缓存、预览后删除、他人私有版本及 46001 至 46013，断言不误建、保留有效输入、重试不重复。复用用途查询、事务屏障和逐码恢复。回归空列表、旧链接、无权访问及原有账户删除保护。
  - 采集与数据库测试提供年末、元旦闭市、下一年度已公布连续日历、缺行及冲突响应，断言不把漏行当休市、不污染历史批次。增加独立计划日历、按段校验、幂等更新和覆盖告警。回归相同版本重入、失败保留旧版本与限流。
  - 接口与浏览器测试年末收盘后下个开盘跨年、预览后改日、缺日补齐，断言日期正确、46005 或 46010 可恢复、无伪成交。改用可核实的连续日期，移除写死年份。回归休市、预约、赛季末日与实际结算数据门槛。
  - 隔离库复制完整 suspend_d 批次，加入同日其他股票、同值异日、漂移及重复提交，断言只有 688005.SH 的 2026-01-16 一条变化，旧指纹可查。增加默认只读差异预览和限定单日的事务修订。回归错误前置条件零写入、撤回保护及重采不覆盖。
  - PostgreSQL 对照修订前后固定版本，断言 250 日窗口指定缺口消失、停牌前收估值、无成交且冷却不前进、复牌能恢复。统一修订后读取及缓存失效。回归旧快照、部分停牌和无证据缺日，留存隔离修订及恢复核对清单。
  - 先复现原 T02 指数预览受阻和组合 FILTER 的首日差异。以隔离样例对照版本 92、宽度分仓、混合引用、排名、持仓和费用，逐日比较信号、订单、成交、净值及缺数恢复。补齐两端计划适配差异，回归公式目录准入、退市、资金不足与无历史任务直接开户。不得改动用户账户。
  - 用 1 GiB 隔离负载及旧版消费者模拟重启与回退，断言新状态不会被旧程序覆盖、无重复订单和 OOM、处理在既有 150 秒预算内。补充读写版本保护及演练脚本，复核重放结果、检查点大小、旧报告、关停与恢复。生产发布另走授权。

## 逐任务证据

| 任务 | 先验失败或旧候选复现 | 实现和回归证据 |
|---|---|---|
| 1.1 | red11 的 TestRunFilterPlan 拒绝指数与跨股混合，first 中 TestForwardReferenceExchange 仍失败 | 合并依赖加载、版本及上市身份校验。TestForwardReferenceExchange、TestRunParity、TestVerifiedHistorySQL 通过。|
| 1.2 | red2 无法恢复新计划，redlate 的 TestRunFilterProof 无法区分起点，直建可绕过预检 | 绑定模式、日期、保留长度与冻结证明，直建在同一读视图验证并原子关联任务。TestPlanCompatibility、TestFrozenFilterFormats、TestDirectAdmissionRequiresEvidence、TestDirectFrozenFilter 通过。|
| 1.3 | red11 的 MA250 拒绝且退到 60，REF 也未正确推导 | 单独移除 FILTER 的历史要求。TestFilterWindow 验证 249 加当日，删除窗口内数据拒绝，独立 EMA 仍需历史。TestRunFilterPlan、TestFilterResultWindows 及目录测试通过。|
| 1.4 | red2 在 N=1、0 均输出全零，red11 不能正确校验参数 | FilterStep 与下单分开。TestRunFilterSignals 验证 1010101、1000000、1001001，TestRunFilterPlan 校验负数、非整数和其他规则。保留独立公式执行模式。|
| 1.5 | red2 的外层 REF 全零，redlate 复牌取不到上次有效结果 | 按运行、标的与表达式隔离状态，同日只读一次转移。TestFilterHaltAndResume、TestParallelFilter、TestForwardBatchRank 和嵌套用例通过竞态检查。|
| 2.1 | red2 首笔和七日序列错误，起点前的真值影响当日 | 每个有效收盘推进，调仓与成交独立。TestRunFilterSignals、TestRunParity 对照更改起点、分段和重复求值。|
| 2.2 | red2 的 TestForwardHistoryExchange 与新冻结恢复失败 | 计划与检查点校验，交易和状态同事务。TestForwardFilterResume 重复创建、缺批次时 revision 保持 2，补齐后含停牌的剩余数为 2、1、1、0、2。TestRestart、TestPostCloseAtomic、TestStoppedLease、TestConcurrentCommandAndRollback 通过。|
| 2.3 | redfe 的锁定版本页面等不到 FILTER 和 2026-12-18 | 预览、详情与任务回执携带可选字段。前端锁定版本、历史入口、结算和重试用例，后端网关及 MCP 回归通过。|
| 2.4 | 复用 align-forward-backtest-execution/coding.md 2.1、2.2、3.2、3.3 的未过滤分页、预览后删除仍能开户及旧 409 覆盖场景 | 复用用途筛选、事务锁和按错误码恢复。重新运行 TestForwardReservation、TestForwardReasons、TestForwardBarrier、TestCachedOwnershipAndCalendar 和分页、删除、保留金额、重试浏览器用例。|
| 3.1 | red3 的 TestForwardCalendarAndCorrection 找不到独立计划存储 | 分月校验连续日历，写入独立表，定时任务报告缺口。TestPlanningCalendar、TestForwardCalendarAndCorrection 验证漏行、冲突、修订与幂等。|
| 3.2 | all1 的 TestForwardCalendarTail 无法跨年 | 仅使用可验证的连续日期，创建和执行前复核。TestForwardCalendarTail、TestCalendarCorrectionBeforeProcessing、TestCachedOwnershipAndCalendar、公开赛浏览器用例通过。|
| 3.3 | red3 在目标日识别到的全天停牌数为 0 | 限定证券、日期、前后行情和旧版本，默认预览。TestForwardCalendarAndCorrection 验证完整隔离批次、漂移拒绝、同日其他证券、旧修订、重采与重复提交。|
| 3.4 | redlate 复牌边界失败，haltred 实得 249，含三次全天停牌应读 252 个前序开市日 | 有限窗口补足停牌日，覆盖仍逐项验证。TestCorrectedHalt 在截至 12 月 25 日的合成样本检验新修订加新证据才恢复，前收 37.35，撤回后拒绝。另跑 TestSupplement、TestFilterHaltAndResume 和模拟盘停牌重启。|
| 4.1 | first 中 INDEX_CLOSE 仍暂缓，red2 首日无信号 | 按用户决定仅对该指数函数按实际日期校验。TestRunParity 五组各七日，含 T02 v92、宽度分仓 v130、组合和混合引用，逐日对照信号、持仓、订单、成交、费用、现金与权益。TestDirectFrozenFilter 撤回后旧任务可复现，新任务拒绝并定位指数与日期。|
| 4.2 | scale 的排名数为 0，rollbackred 证明基线只验 Engine，仍能读入新计划 | 统一交易日期，使用 daily-filter-v2 隔离新快照，保留无计划和 v1。TestFrozenFilterFormats、TestForwardFilterResume、TestRunFilterProof、重启及 1 GiB 负载通过。|

## 隔离回归记录 · 2026-12-31

QuantLab 682e50d3，QuantLab-FE a77caa3。复核依据与完整摘要见 review.md。以上 red11、red2、red3、first、redlate、haltred、redfe、all1、scale、rollbackred 是本机 /private/tmp/ql-run-filter-1230 的开发日志名。以表中的断言和提交内的测试为持久证据。未将私人规则、数据库连接或构建缓存写入候选。

- 在后端独立目录执行 `go test -count=1 -p 4 ./pkg/replaydata ./app/backtest/... ./app/formula/... ./app/strategy/... ./app/gateway/... ./app/market/... ./app/mcp/... ./cmd/{market-backfill,correct-suspension}/...`，56 个有测试的包通过，其余无用例。同范围 go vet 通过。使用 PostgreSQL 16 隔离实例，设置 FORWARD_TEST_DSN、QL41_PG。非本轮外部服务和生产数据测试不计通过。
- 分别使用新隔离库为 REPLAY_TEST_DSN 执行 `go test -count=1 ./app/backtest/internal/svc -run TestVerifiedHistorySQL` 和 TestSupplement。FILTER_TEST_DSN 隔离库执行 `go test -count=1 ./app/market/infrastructure/postgres/market_ingest -run TestForwardCalendarAndCorrection`。另设 COVERAGE_SCAN_TEST_DSN 执行 `go test -count=1 ./app/backtest/infrastructure/frozen -run 'Prepared|RunFilterProof'`。均通过。
- `scripts/check-filter-resume.sh` 在本地空实例执行，4 个包的选定竞态回归通过。用户版本仅以临时 QL_RUN_FIXTURE 输入，行情为合成样本。三个版本组合各 2 单 2 成交，连续真值 N=2 样例 1001001。未重放线上账户。
- 用 CGO_ENABLED=0 GOOS=linux GOARCH=arm64 的 go test -c 编译 svc，在内存及内存加交换均限 1 GiB、GOMEMLIMIT=740MiB、GOMAXPROCS=4 的容器运行 TestForwardHistoryMarketScale。5,577 个标的，单日 44.82 ms，MA250 加排名 1.786 秒，检查点 1,015,089 字节，含历史对照共 13.74 秒，小于 150 秒。退出 0，OOMKilled=false。仅作开发回归。
- 前端 npm ci --offline，npm run build 通过含 5 项模拟盘浏览器测试。node --test scripts/{diagnostics,formula-availability,settlement}.test.mjs 通过 16 项。Vite 本地预览运行 scripts/settlement.browser.mjs 通过 3 项桌面和移动场景。两仓 git diff --check 通过。

## 数据和恢复核对清单

- 上线前复核供应方连续日历、所需指数逐日行情及可见版本。日历不全则保留验证过的区间，暂停依赖缺日的执行。缺价时按证券与日期补证，不以 0 代替。
- 容百科技仅作隔离演练。真实环境需单独授权，先核对默认只读差异、原始批次和修订、投影、相邻交易与同日其他记录，备份后按核准版本提交。再重建受影响 HALT_MATCH 证据与覆盖缓存，复查单行差异、旧版本可读、前收、停牌无成交与复牌状态。不得直接回灌原指纹。
- 回退时停新建和不兼容消费者，保留快照、检查点、订单与审计，恢复到可读取两种格式的程序。对照最后处理日、账户版本、过滤计数及同键订单，确认无重单后恢复。旧版防护通过格式断言模拟，未在生产切换二进制。
- 正式 Test 还需按最新主干试合、独立导出、核实整版。旧候选审批不继承。未部署、未推送，未执行线上订正。

## Test 退回修订 · 2026-12-31

AC-06、07、09，任务 1.2、4.1。5c150f4e 在 QL_TEST_PG 运行 TestSharedBatchFaults，第三槽无可用指数版本时实际 REFERENCE_UNVERIFIED 且 backtest_issues 为空。保留原断言，新增无预览、含指数和请求日期的断言，见 evidence/test/batch-red.log。新口径将未发布原因放入结构化明细，预检主码保持 DEPENDENCY_UNVERIFIED。旧快照不变。batch-green.log 与 batch-regression.log 的 server 通过。后者 svc 中两个独立库用例读到了上一阶段已停止的端口，不计通过。清除旧环境后在 55484 实例用独立新库分别运行 TestVerifiedHistorySQL、TestSupplement 和其余 svc 回归，见 batch-svc.log。提交 3ceb5b20 交回 Test。

## 补充数据库回归 · 2026-12-31

AC-06、07，1.1、4.1。在独立 SECURITY_HISTORY_TEST_DSN 运行 TestPostgres_TDXSecurityHistoryAndST，已有上市历史的证券在当天目录已发布后仍无名称。原始失败和精确发布时间断言均复现。保留已上市及未退市区间、当日目录、可见时点、版本、事件及冲突限制，修复把上市日误当查询日的条件。见 names-red.log、names-green.log。重复运行同库发现同名证券前一版已经可见，改用各轮独立代码后 -count=2 通过。旧端口 55483 的连接失败不计回归，实际 55484 分库结果见 names-repeat.log、names-recheck2.log 的 formula/tests、names-ingest.log 和 names-svc.log。

## MCP 跨服务补充回归 · 2026-12-31

任务 1.3、2.3、4.1。TestResearchRun 第 504 行预期 FILTER(CLOSE > 1,3) 因无上市首日行情拒绝，实得 valid、can_submit 为 true，filter_start、warmup_start 均为 2024-04-01，符合本轮 PRD。保留原失败 it4.jsonl。新增明确起点、过滤模式、可提交、预热起点断言，保留对独立 EMA 无前史拒绝和补齐后从 1 月 1 日预热的断言。隔离库 go test -count=1 -tags integration ./app/backtest/tests -run '^TestResearchRun$' 通过，见 evidence/test/research-1.log。本次未调整程序。

## 订单计划对照夹具 · 2026-12-31

4.1、4.2 补充数据库专项。extra5.jsonl 中可选 TestEvidencePlans 旧对照只有 0001，读取 settlement 报 42703。两个对照均应用 0007，分页内容与索引断言不变。按 orders、trades 分项。orders-green.log 显示有无索引两侧均通过。计划探针另有与本轮改动无关的 trades 全量扫描，旧主干独立导出同样失败，见 plan-baseline.log 和 plan-green.log 后半段。未把成交性能计为通过，未扩大到历史成交周期收益的存储与算法变更。
