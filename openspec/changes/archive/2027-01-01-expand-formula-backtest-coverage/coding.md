# Coding · 一期日线函数

2026-12-28 · [TD v1](design.md) · [任务](tasks.md) · QuantLab 第 1 代 · 62e4835 → f83411e25aa73a7b4d3d8e7cf2b8c2296adf40ff

## 范围与开放条件

按 [PRD v2](prd.md) 中“现有”列逐名对照 `app/backtest/testdata/phase_one.txt`，两个集合均为 92，差集为空。基础表达式 47、有限窗口及时间 40、有界区间 2、固定池统计 3。原目录已有其中 17 项，新增 75 项。保留 FILTER、SECURITY、INDEX_CLOSE 原条件，因此本地标真 95/168。IF 仍是独立于目录的兼容判断，不增加目录总数。

- 默认使用 daily-dependencies-v3。若需限制新请求，在各服务启动前统一设置 `QL_FORMULA_PHASE_ONE=off`，切到 daily-dependencies-v3-baseline 的原 20 项。两种能力版本都要求重新分页和预检。开关不改写冻结任务或报告。
- 单公式与策略预览只能得到静态分析结论。data_status 为 pending 时还要核对区间和股票池。回测预检验证数据后返回 ready 或 restricted。字符串仅作中间值。动态或超限窗口、无界历史、未知输入、未来引用不得按默认窗口执行。
- REFDATE 缺结束日期时返回 DATE_RANGE_REQUIRED，给定日期后按日历天数估计上界，可能多申请预热数据。TFILT 只支持日线时间参数。样本限定有证据的证券池，缺行情不补零。二期和三期未实施。

## 任务证据

以下失败均为新增断言在相应改动之前的结果。先纠正 CROSS 夹具，再计入 75 条失败。数据库表冲突未计入失败驱动证据。

|任务与规格|初始失败|最小实现与重构后回归|
|---|---|---|
|1.1 AC-01|TestPhaseOneCatalogue 实得 168、20、v2|共享显式函数清单和窗口规则。TestPhaseOnePages 使用真实注册名称及模拟 RPC，100+68 项无重漏，核对 95，拒绝旧能力游标。|
|1.2 AC-02、09|TestPhaseOneRules 漏报 AMO 成交额，常量假分支隐藏负引用|在优化之前保留源码树，逐规则跟踪变量、路径和字段，摘要绑定原树及执行树。TestDailyRules、TestPhaseOneFoldedPeriods 等通过。|
|1.3 AC-03|TestPhaseOneReplay 的 IFN、文本等无法通过分析|接入原日线求值器，不复制求值逻辑。限制文本输出，验证 GBK 字节长度、两股 TESTSKIP 和 IFC 分支隔离。|
|1.4 AC-04|TestPhaseOneWindows 中 MA(IFN(...),5) 无法取得 5 根，常量算式被拒|按参数和子树组合上界，复用常量折叠。TestPhaseOneBoundaries 第 19、20 根无信号，第 21 根得到 10.5。验证动态偏移、区间、日期和一万根限制。|
|1.5 AC-06|TestPhaseOneSection 拒绝可用输入，嵌套排名却被放行|接通既有同日截面，传递嵌套和交易上下文限制。验证并列、停牌、空集。TestVerifiedHistorySQL 验证固定池缺一股时覆盖检查失败。|
|1.6 AC-02、10|TestPhaseOnePendingData 缺状态。TestPhaseOneStalePreview 先返回服务不可用|统一预览摘要，冻结预检在入队前复验依赖版本。MCP 检查与策略预览摘要一致。隔离库重复提交旧预检得到 PREVIEW_CHANGED，一条拒绝回执、零任务。|
|1.7 AC-10、12|TestPhaseOneFrozenRules 修改买入规则后证明未变。归档仍可请求 5m|新清单绑定规则、计划与公式，缺标志走旧证明。归档关闭实时回源。TestFrozenMarket 检查行情修订、规则篡改和损坏分片，TestOriginalVersionRetry 检查原版本重试。|
|1.8 AC-11、12|TestPhaseOneReplay 初始 75/92 失败，TestPhaseOneRollback 关闭后仍显示 95|同一份逐项夹具分别走归档执行器和内存撮合。每项把未来收盘从 6 改为 900，第五日仍选中原证券。撮合用日期条件限定第五日收盘信号，第六日开盘成交一次。关闭后仅余 20 项。|

## 复现

在 isolation.json 的绑定工作树执行。初始红测与定向复测入口如下。

```sh
go test -count=1 -run PhaseOne ./app/formula/research ./app/backtest/infrastructure/frozen
go test -count=1 -run TestPhaseOneReplay ./app/backtest/internal/svc
go test -count=1 -run PhaseOne ./app/backtest/tests ./app/backtest/infrastructure/strategy ./app/mcp/interfaces/transport ./app/backtest/internal/server
go test -p 1 -count=1 -json ./app/formula/... ./app/backtest/... ./app/mcp/... ./app/strategy/...
go vet ./app/formula/... ./app/backtest/... ./app/mcp/... ./app/strategy/...
go test -run '^$' -bench '^BenchmarkPhaseOneReplay$' -benchtime=1x -benchmem ./app/backtest/internal/svc
```

PostgreSQL 16 临时容器使用内存盘。初次跨套件共享库导致 market 列、market_ingest 模式和 field_version 类型冲突。重跑前为下列变量各创建独立空库，均仅连接本机临时容器。

```text
FORMULA_TEST_DSN ACCOUNT_FORMULA_TEST_DSN BLOCK_HISTORY_TEST_DSN
COMPANY_HISTORY_TEST_DSN CROSS_SECTION_TEST_DSN SECURITY_HISTORY_TEST_DSN
STRATEGY_TEST_DSN FORMULA_PUBLICATION_TEST_DSN MCP_TEST_DSN
QL_RESEARCH_TEST_DSN QL_TEST_PG REPLAY_TEST_DSN FORWARD_TEST_DSN BACKTEST_TEST_DSN
```

最终四模块回归按顶层测试统计，560 通过，0 失败，10 跳过。TestPhaseOneReplay 和 TestPhaseOneJobs 分别有 92 个子用例通过，无跳过。go vet 与 git diff --check 通过。临时容器已停止。

跳过项为 TestPostgres_FormulaE2EFixture、TestDeletionPostgres、TestFrozenSeries、TestReadOnlyVerifiedMarket、TestHistoricalRange、TestPrepareYears、TestPackedHistory、TestMarketData_EndToEndRun、TestFullMarketMorningStarMemory、TestFullMarketPool。未运行这些专用夹具、历史库或规模探针。未单独实测生产网关、生产额度、完整历史覆盖及旧格式存量任务迁移。以上不计入通过。

### 执行器性能样本

Apple M5、darwin/arm64，单次合成行情回放，ROUND2(WMA(C,20),2)>0。下表为整个循环耗时。5,851 股两次累计分配约 13.87 和 27.75 GB，需在发布前复核峰值内存、并发和 SQL 耗时，不能据此推算生产吞吐。

|证券数|250 日|500 日|
|---:|---:|---:|
|1|2.17 ms|3.63 ms|
|100|128 ms|242 ms|
|5,851|7.17 s|13.60 s|

当前仅完成一期 Coding。真实行情逐项验收与上线放量仍待后续阶段。无生产数据变更。

## 二期 Coding · 2026-12-28

用户决定「继续实施第二期 41 个函数，重点把已有线上数据打通，补齐历史数据，逐个验证回测结果。」沿用 TD v1。隔离候选 8d7bdba，见[逐项结果与数据边界](phase-two-verification.md)。下表记录开发中断言失败、实现与回归。首次 TestPhaseTwo 合成基线 40 项失败，仅 INDEX_CLOSE 通过。

|任务|先失败的行为|实现及通过的回归|
|---|---|---|
|2.1|TestPhaseTwoRepair 三个数据集不支持|补 daily_basic、stk_limit、adj_factor 字段审计和修复。复用会话级互斥、请求预算、按日检查点和写前版本校验。空字段、缺代码、过期修复与锁冲突回归通过。未引入额外逐页租约|
|2.2|缺证券主档导致 FILTER、SECURITY 等无法确定有效历史|按交易所合并主档与可见修订，冻结上市区间，冲突和未知起点受限。TestPhaseTwo 与真实证券样本通过|
|2.3|已核验前史仍报 DEPENDENCY_UNVERIFIED|按年检查点、完整页及交易日历校验、交界比对、摘要固定，拼接去重。TestHistorySliceEvidence、交界冲突、601226 正例和 000001 拒绝用例通过|
|2.4|EMA 等报 STATE_HISTORY_REQUIRED，续跑缺 EMA 检查点，截断种子被接纳|平滑族缓存状态，其余依赖完整前史重算。TestPhaseTwoContinuation 对 270 根序列检查跨 128、256 边界、回退、修订和截断，八组通过。超过一万根保持限制|
|2.5|BARSLAST、SUMBARS 等前史未验证|冻结事件起点及零周期窗口，FILTER 保留游标，TFILTER、TTFILTER、VALUEWHEN、极值和 SUM(C,0) 回归通过|
|2.6|FINANCE 找不到可用日字段，DYNAINFO 未验证|按编号拆分依赖，股本万股转股，成交额分支独立于涨跌停价。TestPhaseTwo 缺价、股本及金额通过|
|2.7|DIVFACTOR 返回 NaN|按时点读取正因子，验证模式 0、1、2 与撤回。样本模式 2 为 1.9568|
|2.8|参考价、行业、限价缺失，TOTALHQINFO(5) 错误接受前日缺口|按有效日绑定历史成员及前日截面，缺证据拒绝。单池统计、前日缺口、市场金额验证通过|
|2.9|SECURITY 报 REFERENCE_GAP，CALCSTOCKINDEX 报 INDICATOR_VERSION_REQUIRED|固定引用行情、指标定义和输出，校验迟到及重建配对。越界拒绝，BOLL 第一输出和指数双模式通过。嵌套引用限有明确版本、可确定窗口的未复权分支|
|2.10|逐项用例初始失败 40 项，冻结撮合预热未生效导致零成交|尊重冻结预热日，夹具包含成交日。两组各 41 项点值与次日撮合通过，复核脚本检查 41 个独立预期。一期执行与撮合各 92 项通过|

### 回归记录

在绑定工作树使用独立临时 PostgreSQL 16。合成库与只读样本库分离，市场模块的 REPLAY_TEST_DSN 单独按 scripts/market-data/test_years.sql 初始化。首次混用导致 TestDurablePreview 失败，分库后通过，此环境问题未计作行为红灯。

- go test -p 1 -count=1 -json ./app/formula/... ./app/backtest/... ./app/mcp/... ./app/strategy/... ./cmd/market-sync ./cmd/market-backfill ./pkg/replaydata 共 599 个顶层通过、13 跳过。
- go test -p 1 -count=1 -json ./app/market/... 共 103 个顶层通过、67 跳过。合计 702 通过、80 跳过、0 失败。跳过的专用数据库、全市场、容量和外部数据等用例未计为通过。
- 同范围 go vet、gofmt 和 git diff --check 通过。仅本地提交，未推送。QL_FORMULA_PHASE_TWO=off 可切回一期能力。开启时目录按条件支持 133/168，仍按参数、时点、前史与版本判定。未做全市场放量、生产回填或三期实施。

## 三期 Coding · 2026-12-28

执行用户决定「继续实施第三期 35 个函数，重点把缺失的数据采集起来，补齐历史数据，建立日常增量更新机制，逐个验证回测结果。」沿用 TD v1。候选 aac1fd4，见[实采与逐项结果](phase-three-verification.md)和[168 项对账](reconciliation-168.md)。

### 失败、实现和回归

先运行 go test ./app/formula/research ./cmd/market-backfill -run 'TestThirdEvidence|TestFormulaQueue' -count=1。35 个预检证据断言全部失败，调度入口报 unknown dataset。接入能力后 TestPhaseThree 的冻结用例报 UNKNOWN_FIELD。下表记录各任务后续处理。

|任务|失败或缺失|最小实现与回归|
|---|---|---|
|3.1|formula_daily 无法识别，TestScheduledFormula 缺三组定时配置，TestFormulaIsolation 日历失败阻断公告|分开历史、月度、日更和主营队列，保留现有分页、429 退避与预算。权限故障隔离、合法空集、预算中断及断点恢复通过。定时器仅做静态检查|
|3.2|DYBLOCK 等缺冻结输入。实采首次把目录外成分判作整批失效，TestFormulaDurability 新反例失败|按目录验去重数量，目录外记录单列。首日及近 10 日全部目录内计数相符。缺成分和序号越界拒绝。含双行业的个股不任选一个|
|3.3|INDEXA、ZSBLOCK 等无法取得证据。扩展指数后原五指数屏幕测试错误返回 NaN|按日检查缺代码、金额、同日权重和成员价格。旧筛选兼容原五指数，三期 ZSBLOCK 要求七个齐全。原 TestPostgres_TDXBlockHistoryAndMarketNumbers 和撤回、缺金额断言通过|
|3.4|HORCALC、INSUM、INSORT 无法冻结|按名称及范围锁定成员，批量冻结行情、横向字段与指标输出。缺成员拒绝。11 个成员的实采汇总、排名及均线之和通过|
|3.5|名称匹配和权息未接入，未来实施公告仍可参与 SPLIT|接入历史名称、公司事件与日历，拒绝晚于除权日的冲突公告。更名、周末、税前金额、首根计数和 JSON 往返通过。实际权息全量对账仍待验收|
|3.6|MAINBUSINESS 无输入，历史分项出现重复业务键|按上市区间枚举，按报告期复用完整批次，实际披露和可见时间同时检查。测试预告不入选，错误分项不发布，独立队列能恢复到下一证券|
|3.7|TOKENWORD 等在归档回放无账户端口|固定所有者和授权版本，运行时向现有账户存储重新鉴权，不缓存标记和成员快照。首次授权前、账户错配、撤权、重授权和 MY. 组测试通过|
|3.8 进行中|缺 35 项贯通证据。首次布尔表达式用数值包装无法编译，事件映射不能 JSON 序列化|布尔信号直接作条件，事件使用可序列化字段。35 个样本均两轮一致，33 个合成撮合、30 个实采数值和三期开关回退通过。全参数边界、全市场多年性能与现场并发尚未验证，不计完成|

### 实际回归

- go test -p 2 -count=1 -json ./app/formula/... ./app/backtest/... ./app/mcp/... ./app/strategy/... ./cmd/market-sync ./cmd/market-backfill ./pkg/replaydata 共 606 个顶层测试通过、14 跳过。隔离实例配置 QL41_PG、QL35_SAMPLE 和各模块测试库。
- go test -p 1 -count=1 -json ./app/market/... 使用独立 REPLAY_TEST_DSN，103 通过、67 跳过。合计 709 通过、81 跳过、0 失败。跳过包括二期原始样本、外部库、宽市场及容量等专用测试。未将跳过计入通过。
- 同范围 go vet 通过，gofmt、git diff --check 通过。新鲜恢复库另跑 TestObservedThird，30 个子用例通过。QL_FORMULA_PHASE_THREE=off 退回二期 v4。三期开启使用 v5。未合并、未推送、未改生产。

## 2026-12-28 · 3.8 继续实施，未关闭

- 隔离树 Gen1，提交 dbc713d。沿用 Coding 流程。前置检查及严格校验通过。范围及任务勾选不变。
- 失败证据为 TestObservedThird 中 SPLIT、SPLITBARS 报 DIVIDEND_GAP，MAINBUSINESS 报 DISCLOSURE_GAP。TestDisclosureReport 首次得到 null，缺少报告投影。环境配置与建表错误均未计入失败证据。
- 最小实现为显式研究模式按公告日、实际披露日、唯一原始版本、行数与指纹验证，直接模式不变。提取统一主营展示和报告区间逻辑，比较摘要纳入披露，原报告无披露时保留既有行为。误期、错码、缺字段、更正、撤回、旧快照、源关闭回退及报告隐私检查通过。实采 3 项可研究重建，23 项仍拒绝。
- 首轮全包回归与三期相同范围，606 + 103 个顶层测试通过，16 + 67 跳过，0 失败。独立选测补跑真实样本、披露、恢复库、性能及竞态，不把跳过项改记通过。后续报告及测试修改复跑 server、svc、tests 包和 go vet。TestHistoricalGaps 单独通过。gofmt、git diff --check 通过。
- [核验记录](3.8-acceptance.md)含范围、日更互斥、恢复、历史缺口、基线及性能限制。[逐项对账](acceptance-168.md)由 verify-acceptance.py 对照 PRD、真实及合成日志生成。未完成全部 3.8 口径，不能转正式 Test。

## 2026-12-28 · 3.8 第二轮

- Gen1 候选 004d90e。AC-11、12、14。TestPriceOnlyReplayAllocations 在 64 根无关日字段情形为 67 次分配，对照 3 次。TestSingleFrozenRuleDoesNotBuildSharedCache 首次报告 shared=true。TestObservedThird 的 23 项只返回 DEPENDENCY_UNVERIFIED，无法定位迟到日。
- 消除无字段日期查找与单规则共享缓存，保留多规则分支。失败点按冻结前沿查询迟到元数据，保持直接及研究预检拒绝。三项针对性回归均通过。独立复算中严格区分 REFDATE 日期前缺失和 RANGE 数值零。
- 与上轮同包集，另配 QL38_WIDE，单列全矩阵。615 + 103 顶层测试通过，14 + 67 跳过，无失败。go vet 和 diff --check 通过。-race 覆盖冻结复用、单规则、无字段分配、100 股 4 路回放、实采及新账户。更新独立原始字段复核与连续性后重跑六组隔离测试，Python 复算与撮合日期核对通过。
- [第二轮核验](3.8-followup.md)、[168 项新清单](daily-168.md)。未达全部验收条件，不勾选 3.8，不写通过门禁。

## 2026-12-28 · 3.8 第三轮

- TestPairedMarketQuotes 最初在两个子例中接受 15:00 后可见的行情。按数据集分开截止时间，仅研究模式在修订、字段、来源和单位匹配时补相应报价。TestDisclosureReport 最初缺重建区间，补首末日和命中数。TestIndexEvidenceBoundary 初次接受重复来源，增加日期与代码唯一性检查。回归覆盖边界、重复、撤回、非全量、原修订号和价格冲突。
- 真实样本复算发现 CALCSTOCKINDEX 用单日回看无法比较 20 日 BOLL，修正测试回看窗口后通过。指数长区间初跑因旧修订被拒，独立逐日检查后仅对有效连续段撮合，失配日逐个断言拒绝。另补沪深 300 早期双源预热。未放宽生产预检。
- 分包与专项、竞态、年度独立计算、全市场复跑和并发实测见[第三轮核验](3.8-production-audit.md)。本机临时明细已清理。3.8 不勾选，门禁不变。

## 2026-12-28 · 3.7 固定账户条件 · TD v1.1

- 旧 3.7 的授权与逐日账户验证证据保留。AC-08 固定账户条件、私有历史，AC-10 版本变化，AC-14 不可追溯历史。只变更编号 164–168 的新增回测，现有账户配置由账户公式服务保存。
- 预期失败。TestNewAccountReplay 用新账户对 2024 年逐日回测，五项均返回 ACCOUNT_UNAVAILABLE。只改预检后五项首日输出仍不匹配。TestDisclosureReport 缺模式和比较凭据。预检版本校验未实现时旧版可提交。混合用例改为合法布尔表达式后分别核对当前与历史路径。
- 实现。固定账户引用保留授权代次约束和精确 revision。按执行尝试构建一次私有索引，后续仍校验授权。提交时核对最新版本，重试按原版本，提交报告前再查权限。旧版无模式保持原行为。预检与报告提示选样偏差，比较摘要区分输入。
- 专项。隔离 PostgreSQL 内注册新测试用户并写入自定义板块、股票组合及标记。使用本机开发库 2026.06.18.135738 版本 300750 的 2024 年 242 根真实日线，与测试配置中唯一证券、两个名称及标记预期 GBK 长度 4、成员数 1 独立对照。五项共 1,210 个函数日一致，Service.Run 校验 242 份日报及次日开盘首笔成交。每函数逐日检查与服务回放各仅加载一次完整配置。仅一个证券、单组正样本，未验证所有组合。未读取真实账户或重新提取生产行情。
- 边界。删除标记后新版本返回 0，原版本仍可重试，旧预检不可提交。撤权后已热缓存和重试均拒绝。TestPhaseThree 同时验证旧模式、同名 MY. 历史缺口和固定空组与历史成员的混合求值。更正读已提交事务内新版本的可见性比较，按语句时钟判断。TestPhaseOneStalePreview 曾因客户端和数据库时钟偏差触发过期，夹具改用同一数据库时间后连跑三次通过，生产时限不变。
- go test -count=1 -p 3 -json ./app/backtest/... ./app/formula/... ./app/market/infrastructure/postgres/accountstore ./pkg/replaydata 顶层 509 通过，23 跳过，零失败。同范围 go vet 通过。另配 QL_FIXED_YEAR、QL35_SAMPLE、QL41_PG 隔离库，go test -race -count=1 -run '^Test(NewAccountReplay|PhaseThree|DisclosureReport)$' ./app/backtest/internal/svc ./app/backtest/internal/server 通过。年度测试使用隔离库 public.fixed_bars(d,o,h,l,c,v,a)，日期、开高低收、成交股数和金额。git diff --check 通过。
- 清理本轮临时容器、匿名卷和两份测试日志，保留已有本地来源。全市场公共时间规则仅做[分析](history-availability.md)，未改放行条件。3.8 保留开放。

## 2026-12-28 · TD v1.2 · 可见时间与 3.8 验收

QuantLab 第 1 代工作树，af5e7eb → ab2c3d2。见[验收数据与局限](visible-at-acceptance.md)、[逐项清单](visible-at-168.md)。3.9–3.11 的勾选范围为本轮代码和专项回归。3.8 的多年数据、全量回测、日更和性能验收仍待完成。

### 3.9 · AC-14 可信补采、补采与日更

- 预期失败。TestPublicationGuard 复现同刻冲突、旧版倒灌、撤回后重入及当前投影被覆盖。加测普通刷新得到过期指纹、重复内容传未来时间，均曾被接受。缺少辅助函数时的编译错误未作为业务失败证据。
- 实现。发布锁内检查范围、字段版本、撤回、同内容和历史指纹。相同完整内容无中途变化才可追加更早证据，拒绝冲突后事务回滚。保留原有 visible_at 和 observed_at，未新增表、列或索引。整批取最晚可证时刻，缺证明不提前。名称沿用既有公告时间规则，月权重和交易日历没有独立原版证据时保留观测时间。
- 采集。主营历史任务按证券、区间重核单一完整修订的行数和指纹，再核 actual_date、公告、报告期、原版标记及分项。首次原版走 SaveWithVisibility，后续无独立时间的更正走普通保存。拒绝重灌被撤回版本。不接受外部传入回溯日期。分红、指数、行业与板块未获得可复核版本时不回拨。
- 回归。TestPublicationGuard、TestEvidenceBatch 和原发布、日历、月权重、企业及回滚用例通过。两份隔离副本分别演练 TestRecheckArchive，首次各追加 3，重复 0。同一批样本不重复计数。

### 3.10 · AC-07 可见与生效、AC-15 迟到与重建

- 预期失败。TestUnifiedTime 在 15:00 晚一微秒且存在双源匹配时，严格和研究请求都能接受含缺口的区间。修正中曾少取一根对齐用的日线，TestPhaseTwo 的 INDEX_CLOSE、SECURITY 报缺口，已恢复完整读取并单独判断窗口依赖。
- 实现。新请求清除 ResearchIndex，禁止通过旧研究配对绕过截止。精确时刻取较早者，显式午夜不扩展。先按可见时间、修订号和上界选版，再处理撤回和不支持的 partial。调整行情日历、图表、公司、名称、板块与身份读取。旧冻结续跑按原清单校验，保留旧研究路径的回归测试。
- 回归。截止等号、前后一微秒、撤回、partial、行业退出、固定账户与 MY. 通过。修正两处夹具，将历史日历公告放在查询前，给同日不同内容的更正按微秒排序。TestCombinedChartWindow 和独立空库中四项 TestMonth 测试通过。

### 3.11 · AC-15 连续可用区间、迟到与重建，AC-12 可重复回放

- 预期失败。TestUnifiedTime 原摘要缺 first_gap、first_usable。新增预热、板块中间缺一批影响次日和带证券日期的 FIELD_GAP 诊断。TestPhaseThree/member_window 断言 2 月 8 日缺成员时两日均线 8–9 日受阻，10 日恢复。
- 实现。默认能力版本 daily-dependencies-v6，关闭三期时隔离为 v6-phase-two。通过已有摘要返回 dependency_windows。单指数沿查询结果扫描，混合输入按固定视图分段验证，最多追加 64 次子区间检查，超出返回 UNCHECKED 与 diagnostics_incomplete。首个可用日仅表示已核依赖，仍需价格、证券、撮合覆盖通过。失败不缩池、不移动日期、不保存部分回放输入。
- 回归。TestOriginalVersionRetry、TestPhaseOneStalePreview、TestVerifiedHistorySQL、TestUnifiedTime、TestPhaseThree 和 TestObservedThird 通过。新旧报告依据各自冻结证据，旧验证不作为新任务放行依据。

### 3.8 · AC-11 逐项证明、AC-12 可重复回放、AC-14 补采与日更

- 性能。TestSimpleStockAllocations 初始每次 4 个对象。改为按需初始化局部变量、首个函数内联缓存，同请求复用运行环境，顺序逐股完整重置上下文，截面仍独立持有每股上下文。单函数测试至多 1 个对象。全市场单路和三路队列通过，量化结果及未测项见验收记录。
- 回归。go test -count=1 -p 3 -json 覆盖 ./app/backtest/...、./app/formula/...、./app/market/infrastructure/postgres/accountstore、./app/market/infrastructure/postgres/market_ingest、./cmd/market-backfill、./pkg/replaydata，顶层 565 通过、27 条件跳过、0 失败。同范围 go vet 及 git diff --check 通过。另以 -race 核对 TestVisibleFields、TestSimpleStockAllocations、TestUnifiedTime、TestNewAccountReplay、TestPhaseThree、TestPublicationGuard、TestRecheckArchive、TestEvidenceBatch、TestDisclosureReport。跳过项不计入通过，单独执行的专项按各自证据记录。
- 数据处理。生产只读提取首次查询超时，放弃不完整输出。改用证券索引、只读可重复读事务和独立临时表，确认结束标记、完整日行情和样本集合。未使用真实账户。已核对一次性容器、匿名卷、逐日复算明细和压测临时文件均已移除，保留原有本地归档。未推送、未部署、未修改生产数据。

### 3.8 · 2026-12-28 多年信号与缺口证据

- 失败。check_gaps.sql 只匹配当期同代码停牌时明确报 1,577 个未解释键。TestSectionPanel 首次在 2026-06-22 返回 NaN，独立排名期望 5,323。SQL 查到当日 2 条量额均为零，复算漏排非活跃证券。
- 实现。加入早期归档、切换前旧代码、非交易状态的互斥匹配，保持停牌价格为空。独立排名按活跃样本升序查上界，保留相同价格的并列名次，逐一检查非活跃输出为空。未修改引擎可见时间或交易规则。
- 回归。核查视图 7,491,839 行。事务注入成交冲突、移除旧代码映射两项均如期拒绝。TestPanelReplay、TestMorePanel、TestRollingPanel、TestSectionPanel 实跑通过，42 项共 314,001,660 个输出位置。TestObservedThird、TestRawBoards 实跑通过。go test -count=1 ./app/backtest/internal/svc、同包 go vet、git diff --cached --check 通过。未设环境的条件跳过不计通过。
- 已销毁此次临时库、匿名卷和八个日志，核对无残留。按[逐项记录](visible-at-168.md)与[证据说明](panel-evidence.md)保留 3.8 未完成，未改审批或生产。

### 3.8 · 2026-12-28 公告复核、交易回放与范围回退

- 红灯。TestPanelRejectedOnce 单笔拒单返回两笔。TestFirstSessionConsumesRebalancePeriod 周、月首日未推进周期，次日重复下单。TestWindowExtremes 2020-01-06 布林上轨得到 4.900000099022673 而期望 4.9。TestRollingStdFlatAndSmallSpread 复现平价标准差非零及大基数波动丢失。TestPanelNotice 原归档 DIVIDEND_GAP。
- 最小实现。拒单沿用原委托引用，首日推进周期，滚动样本方差使用 Welford 算法。仅在隔离回滚事务按核验的公告与交易日历新增修订，未放宽发布判断。新增全市场窗口、条件、账本测试与 SQL。RANK 复算差异及分组重跑范围详见[证据](chain-evidence.md)。
- 回归。上述测试实跑通过。go test -count=1 -p 3 -json 覆盖 ./app/backtest/...、./app/formula/...、./app/market/infrastructure/postgres/market_ingest，顶层 455 通过、106 条件跳过、0 失败。相同范围 go vet 通过。-race 抽测三项修复通过。另设环境跑 TestPanelConditions、TestMarketChain、TestRawBoards、TestObservedThird。风险统计追加后复跑 RANK、AMO 及 svc 包普通测试和 vet。已核对本轮临时库、匿名卷、公告与日志清理。
- 阻塞。组合账本出现负现金与超持仓，普通调仓缺少逐笔约束，用户选择先回 PRD 设计。未改成交预算规则。3.8、全分支复测、完整性能与增量均未完成，不写通过门禁。

## 2026-12-28 · TD v1.3 开盘结算

用户确认范围见 review.md 与 gates.json。详见[历史与组合诊断](cash-evidence.md)、[168 项清单](cash-168.md)。本轮不发布。

### 3.12 · 精确报价与最大整手数

- 失败断言。TestCashOpen 在原普通撮合路径按前收数量全买，跳空后产生负现金。TestImpossibleQuote 另复现滑点 100% 时仍接受买入。
- 实现。domain/portfolio/cash.go 的 openQuote 和 charge 为同一组只读报价和费用计算。在组合域内复用 matching 的开盘数据及当日配置，未改变旧 Match。首查整量，二分可买手数，再验证剩余资金和下一手。以十进制精确值逐笔记账，最后投影至既有快照。策略的计划预算同样使用精确算法。
- 回归。TestLotBoundaries 在 10,000 元时成交 900 股、剩 995 元，1,005 元和 1,004.99 元分别买一手和拒单。1,000 组随机整价与逐手穷举一致。TestDecisionFiveStocks 中非零的 10⁻²⁰ 佣金此前被舍去。按含费硬预算首单应从 8,000 调整为 7,900 股，新增数量断言，相应两天余额改为 547,000 和 468,000。旧任务仍使用原计划函数。

### 3.13 · 名额、可卖股与成交顺序

- 失败断言。旧分支卖不掉仍开新仓。TestReservedSlot 复现其他预留名额被占用。先建保护测试，再按占位并集、冻结资金和股份、预算、开盘可卖量计算。普通排队不预扣。计划阶段确定顺序，先卖后买，余量终结，重复 ID 或旧批次不可二次入账。
- 回归。TestOpeningSequence 用 150 股持仓与 0、50、150 股冻结量验证清仓、部分卖出与拒绝。净回款只买入一手，同顺位按代码。TestReservedSlot 验证原股两次买入不占第二名额，新增股份当日不可卖。TestOpeningRollback 验证缺证据或重复委托不污染批次。现有日调仓不跨日挂单，外部冻结默认为零。

### 3.14 · 回测编排

- 失败断言。旧 AMO、RANK 风险计数见证据页。改为每个任务一个 CashBook，决策账本只接受最终量。第一次精确开盘校验使 TestPlanReplay、TestDecisionFiveStocks 的浮点边界暴露，统一计划精度后恢复。新任务末日无后续交易日时取消，拒单保留原意图，未知版本拒绝。研究预检对缺少可靠开盘证据的请求返回 OPENING_EVIDENCE_MISSING。
- 回归。TestCashOpen、决策、分阶段交易、历史税率及日历测试。旧版无版本任务保留原路径。直接行情诊断绕过研究预检，不能推断预检放行。新策略的额外决策硬预算沿用原整笔限制。单独的 ForwardState 未切换历史回测版本。

### 3.15 · 冻结和输出事务

- 失败断言。TestFrozenCashInputs 复现版本、资金和持仓上限变化后仍能复用旧摘要。TestCashOrder 复现结算字段丢失及重复终结。TestCashFence 复现残留输出仍可领取、无派发记录的任务状态已写但账本没有提交。
- 实现。新冻结摘要包含结算版本、资金、名额、策略和费用。旧字段为空时保持原摘要。迁移 0006_cash.sql 增加可空 JSONB，旧值不补造。订单按任务、委托和预期前态更新。内存副本隔离，PostgreSQL 复用输出事务。残缺输出拒绝领取并保留现场。直接数据库运行也用同一事务，派发任务继续校验代次与租约。
- 回归。隔离 PostgreSQL 重复迁移、旧预检、权限、恢复、双连接重复领取、旧代次提交回滚、提交后重领与账本唯一性。TestResearchSummaries 曾因共用数据库时序号不从 1 开始失败，专库重跑通过。未在真实网络切断提交响应后验证通知去重。

### 3.16 · 订单、解释和分页

- 失败断言。TestCashOrder 初始没有 settlement 契约。TestOrderAuditPages 请求一条却返回两条。增加可选结算字段、订单关联、任务版本与上限。网关仅在传 cursor 时分页，旧 HTTP 客户端保持完整返回，新前端从 0 开始。分页仍在服务读取完整任务订单后切片。
- 回归。TestOrderAuditPages 检查空结果、越权、现金与费用、旧单缺省、下一页及非法游标。网关包回归通过。未在生产网关执行。

### 3.17 · 前端

- 失败断言。订单流水没有结算展示，追加分页用例找不到加载入口。创建页增加整手缩量提示，详情展示名额、股数、现金、可用、预算及费用，旧订单保留原值。分页失败可重试。
- 回归。node --test scripts/settlement.test.mjs、npm run build、scripts/settlement.browser.mjs 通过。浏览器用模拟响应在 1440 与 390 宽度验证部分成交、余量、费用、余额、历史订单及翻页后停牌。前端已确认基线无 BacktestDialog.tsx，未搬入其他开发中的未提交页面。该弹窗和真网关联调保留未验。

### 3.18 与 3.8 · 专项与全量边界

- 旧账本越界、缺失开盘、归档与补充输入的差异均保留。TestMarketChain、TestPanelNotice、TestRawBoards、TestObservedThird、TestNewAccountReplay 与信号复算按组运行。测试过程中扩展核验，详见证据页。不将多个版本的运行拼成单一发布验收。
- TestPanelDeviation 在同样的 H+L+C 但分项不同的窗口发现 CCI 返回约 200 而非未知，TestCCIFlatTypicalPrice 在构造数据复现。改为近似平坦时以十进制和确认，无真实偏差才返回未知。7,464,760 个窗口重测通过。此数值修正属于共享指标实现，历史已保存报告不改，重新求值可能改变旧异常窗口的信号。

- 后端常规回归 go test -p 3 -count=1 -json 覆盖 app/backtest/...、app/formula/...、app/gateway/interfaces/handler 和 app/market/infrastructure/postgres/market_ingest，顶层 505 通过、117 环境跳过、零失败。上述范围 go vet 通过。portfolio、backtest/tests、application/backtest 三包 -race 通过。另启隔离 PG 测试 33 项通过。忽略成功提交回执后从第二连接读回终态与唯一记录，重新领取被拒绝。追加断言后订单事务、逻辑、冻结、领域和服务包复跑通过。结果不重复相加。3.17、3.18 与 3.8 未全项验收，保留未勾选。

## 2026-12-28 · TD v1.3 续验

见[核验范围与开盘证据](replay-evidence.md)及[168 项明细](replay-168.md)。

- 3.17。先用 1,440 和 390 像素浏览器验证研究工作区，最初无回测操作，后续 403 返回未在弹窗内提示。复用 BacktestCreate，独立锁定弹窗策略版本，保留日期和模式，处理预检变化、开盘证据不足和拒绝访问。原创建和订单页、空成交、旧数据、分页、无版本及重试回归通过。构建、2 条单测、2 组模拟浏览器用例通过。TestCashReportHTTP 另用真实行情、隔离 SQL、内存队列重复投递、gRPC、网关和两种屏宽核对报告读侧，异主访问被拒。当前基线的真实研究预检签发和生产队列联调仍属于 3.8 未验范围。
- 3.18。先复现 AMO 和 RANK 旧版异常。完整报告首次回读验证暴露快照列按分存储，按 D11 的列精度比对，保留精确现金流水独立验证。单连接运行卡在输出事务内的 pollJobState → Jobs.Get。改用事务内只读状态查询，进度写入在池满时跳过，独立写入设时限，失败先回滚再记录状态。TestCashFence 补充单连接及另一会话取消后零提交断言。新版同池对照两项负现金和超仓均为零，截断、次日价格扰动、重复投递、事务隔离及权限复核通过。未完成全量独立目标单和混合版本回退演练，任务仍打开。
- 3.8。原始面板上 SUMBARS 和 SUMBARSX 首轮分别 1,918、1,920 个差异。TestSumBarsDecimalBoundary 复现十进制边界。只在舍入误差可能改变阈值时改为精确十进制比较，严格小于仍不得达标。28 项同面板再跑数值差异为零。RSI 独立公式先乘再除导致无损失时同分漂移 100 日，改为先除再乘，复跑首选股漂移清零。CALCSTOCKINDEX 首次只传 1 日窗口，改为跨股预热 20 日。跨股最后一日按零量非活跃规则核对两个排除项。ROC、WR 缺开盘证据先中止，查阅原件后只在事后诊断重跑。未调低生产准入标准。
- 回归范围为 app/backtest/...、app/formula/...、app/gateway/interfaces/handler、app/market/infrastructure/postgres/market_ingest。最新顶层 520 通过，108 跳过，无失败。go vet 覆盖回测、网关 handler 和 integration 标签下的回测 tests。-race 专项覆盖 PostgreSQL 结算、组合、取消和指标边界四包。最后整理测试开关后重跑回测 svc 及 PostgreSQL 仓储通过。各批次未按同一候选导出，不作发布验收。

## 2026-12-28 · 3.18 和 3.8 续验

沿用已确认的 PRD v2.3 与 TD v1.3，保留 Coding。详见[执行记录](orders-evidence.md)、[逐项核对](orders-168.md)。后端工作树本轮 48fe678、c84dd72、1b0dc9a。未切换生产服务或修改线上数据。

- 3.18 / AC-16–18。TestOrderOracleCoverage 首次报告独立表达式 0，预期 93。复用数值复算样本并独立生成每日目标。实测复现首次窗口、停牌、缺日、相同分值的下单差异。TestStaleSignal 首次报告 cash=1 fresh signal selected=false，限定新版冻结执行的决策日输入，保留旧版，隔离缓存。TestMixedSettlement 初次错领 3 项，改为领取事务在更新任务状态时核对版本，不支持的版本不领取。三项测试及 TestCashFence 回归通过。
- 3.8 / AC-11、AC-12。原始归档下 TestHistoricalAdmissionPanel 40 项 × 两日全部被拦截，确认无可执行快照。TestPanelNotice 新增 6 个单行批次核验，旧上界、额外行、完整原件、撤回及隔日结算通过。遗漏的公告和停牌证据单列，不能作为生产准入依据。
- 3.8 / 并发。优化前内存剖析中行情结构转换占累计分配约 25.9%，冻结 LoadBars 含解压约 25.2%。TestReplayBatch 256 股分配 260 次超出 32，TestBoundedRangeCopy 区间分配 9 次超出 4。按请求合并分配并限定各股切片容量，区间二分并一次拷贝，冻结读取按日历预分配和清零复用 gob 缓冲。两项回归及 TestFrozenMarket 零值、不可变性验证通过。回放性能和未测项见执行记录。
- 3.18 / 持久化。RSI 写报告首次触发 22003，新建 TestLargeSettlementReport 复现。扩展报告两列存储容量，读回同时检查总收益和年化收益。保留旧字段、六位小数与业务口径，迁移仅在本机隔离测试执行。高换手年度冷跑曾因 000004 开盘状态缺失中止，改为使用同一套事后证据冻结停牌估值，再做双版本对照。
- 回归命令为 go test -p 2 -count=1 -json ./app/backtest/... ./app/formula/... ./app/gateway/interfaces/handler ./app/market/infrastructure/postgres/market_ingest。隔离 QL_TEST_PG，顶层 526 通过、111 跳过、零失败。go vet ./app/backtest/... ./app/gateway/interfaces/handler 及 go vet -tags integration ./app/backtest/tests 通过。扩容前另以 -race 覆盖 strategy、marketdata、frozen、postgres、application/backtest 五包的窗口、领取、缓存专项。跳过项未视为通过。
- 专项均从 ./app/backtest/internal/svc 运行。TestOrderPanel 设 -parallel 2，和 TestNewAccountReplay、TestRetrospectiveIndexPanel、TestPanelParity、TestStatePanel 共同开启 QL_CASH_PANEL、QL_PERSIST_PANEL、QL_HALT_DIAGNOSTIC、QL_ISSUER_DIAGNOSTIC、QL_BSE_DIAGNOSTIC、QL_EXTRA_DIAGNOSTIC、QL_FIXED_CHAIN、QL_STATE_CHAIN、QL_INDEX_EVIDENCE。QL38_PANEL、QL42_PANEL、QL35_SAMPLE 均指向一次性本地副本。TestWideAcceptance 用 QL38_WIDE，三路设置 QL42_THREE=1，旧新用 QL42_CASH=0/1，高换手另设 QL_TURNOVER_PANEL=1 及三项停牌诊断开关。不得把生产连接传入写测试库的测试入口。

首轮 TestStatePanel 的 RSI 报告落库失败。容量修复后重跑 28 项通过，和首轮另外 102 项分别核对，共 130 项事后交易诊断。见 orders-evidence.md 和 orders-168.md。仍未完成全部历史可见性、同一候选签发与执行、失败恢复和容量验证。3.18 与 3.8 均未勾选。

## 2026-12-28 · PRD v2.4 / TD v1.4 · 3.19–3.23

QuantLab 绑定工作树第 1 代，1b0dc9a → f81ea1f2f49d86d0be3f2a726851ccaa8612b876。新增[逐项实测、数据来源、价格冲突与性能](admission-evidence.md)。不含生产部署、采集任务开通或目录变更。

|任务|预期行为失败|最小实现与回归|
|---|---|---|
|3.19|TestAdmissionNeverPromotePartial 原目录批次停在采集时刻且重复状态被接收。TestAdmissionStoredSession 存量未更正行情未提前准入|SaveSession 在已分页开市日按来源、字段与代码校验。原始行情和完整通达信当日状态复用日末 visible_at，成分对目录人数。披露沿用 SaveDisclosure 和原始版本校验，其他未证输入按观测。TestEvidenceBatch、TestPublicationGuard、三类专项与幂等重跑通过|
|3.20|TestAdmission 无独立数据集且写入被拒绝|bao_index_close 只允许指定两码收盘，独立来源校验、拒绝金额、缺码与冲突。TestArchiveClosePanel 先验证原归档 1565 日和上证 243 日单源。新增来源后导入器独立拒绝 41 个冲突批次。拒绝行为符合规则，未判定这些日期可用|
|3.21|TestAdmissionEndOfDay 报 REFERENCE_MISSING_GAP、BLOCK_HISTORY_GAP，随后复现显式午夜和 15 点可读终值。TestAdmissionVersion 复现新旧摘要碰撞|新日末规则使用 v7，旧签发重验保留 v6 与旧截止。两条读链和诊断统一截止，测试同一上界前后冲突、显式时点、预热、日末正负一微秒与旧版均通过。TestUnifiedTime 的日期型边界随规则从 15 点移至日末，显式 15 点另测|
|3.22|实际更名冲突导致整段拉取中断。存量及补采后仍有逐股差集|仅针对冲突缩小到单个公告日，保留失败和断点，其余批次继续。495 批实采及 85 批存量复核，重跑新增 0。更名在窗口内 6 日有冲突，申万、指数调样、通达信、权益、主营及 920 代码旧身份仍阻塞|
|3.23|TestIndexUniverse 报 SNAPSHOT_LIMIT。TestIndexExecution 先报本机缺开盘证据，改用整段原始价格版后固定指数被无关个股交易所阻断|显式固定指数复用一份日报价，自动映射保持原检查。两项在共同无冲突窗口完成独立信号、目标、成交与账本核验，18 个板块调用三日预检中 13 项通过。全窗 40 和其余 128 未完成，3.18 与 3.8 均保持开放|

复核命令在绑定后端运行。一次性连接通过环境变量提供，禁止把测试目标指向生产。

- go test ./app/backtest/... ./app/formula/... ./app/market/infrastructure/postgres/market_ingest ./cmd/market-backfill -count=1 -json 返回 0，1257 个 pass 事件含包和子测试，213 个 skip 事件单列，0 个 fail。go vet 覆盖 svc、research、dataport、market_ingest 与 market-backfill，git diff --check 通过。
- 设置 QL41_PG 为空白隔离库，运行 go test ./app/backtest/internal/svc -count=1 -run 'TestAdmission|TestUnifiedTime|TestPhaseTwo'。MARKET_INGEST_TEST_DSN 另库运行 TestAdmission、TestEvidenceBatch、TestPublicationGuard。先行环境错误为同库 schema 已存在，切至独立库后才采信断言结果。
- QL44_DISPOSABLE 使用生产公共日期差集 missing(day,dataset)。运行 TestMissingSessions、TestRecheckMissingSessions。独立采集命令使用 cmd/market-backfill 的 backfill 模式，-datasets bao_index_close 须指定日期范围并具备原始档案、交易日历和指数修订。未给外部源提供任何生产账户。
- QL44_QUOTES 为隔离库。archive_q(day,code,price,digest,id,bao,sina,dao) 来自原始 Bao、hs300_pair 及交易日最新完整 index_daily，trading_calendar.n 为本机日样本数。raw44 独立 schema 提供整版原始市场日线、证券代码、市场和核账 bars(code,d,o,c)。TestArchiveClosePanel、TestBoardAdmissionPanel、TestIndexUniverse、TestIndexExecution 逐项运行。TestWideAcceptance 用 QL38_WIDE、QL42_THREE=1 和 QL42_CASH=0/1。性能组在最终规则版切换前执行，详见实测表。


### 2026-12-29 · 3.22、3.23、3.18、3.8 增量

绑定工作树 14d9dee、6ab24a7。详见[历史身份与验收证据](identity-evidence.md)、[168 项明细](identity-168.md)、[21 个权益阻断日原件](dividend-notices.md)。各任务保持开放。

- 3.22。TestDatedName 首次拒绝未知数据集，后补源仍拒绝，TestFormulaQueue 缺 bak_basic。加入同日名称投影、补采通道和日更，按原 visible_at、冻结序号、撤回及同日冲突裁决。TestSZSENameProjection 对 11 份有效日报先报未知数据集，再验过 9,003 条。TestCompanyProviderContracts 加入 201872.SZ 后因 B 股登记日规则失败，修复后通过并重采 6 日。21 日仍未强行入库。采集未发布。
- 3.23。TestNameUniverse 对固定名称先报 SNAPSHOT_LIMIT，按固定代码数限制并保留逐股限制后通过。TestNameExecution 初始 1,554/1,565，补 11 日后核对 7,663,017 个评分、冻结、成交和独立账本。其余三个逐股名称函数仍有缺口。
- 3.18。TestWideAcceptance 对不同股票池先报 5746、5745 数量不符，拆分明确的输入规格后复跑冷热、三路、四路。100 股多年 P95 及全市场多年冻结仍有回退。未完成容量、恢复和新旧逐笔归因。
- 3.8。TestOrderPanel 原始输入先报 incomplete panel 7698397。分离各面板，依次查实挂牌、换码、停牌和公告影响。DYNAINFO(94) 补完公告后仍在 2021-08-11 出现委托偏差。复算排除无效价格时误排了已知零成交额，修正独立计算，增加 TestTurnoverPlanAfterSuspension。专项通过，最终 93 项重跑 85 项通过，8 项持仓退市阻断。未改退市结算。其他调用单独记录，未将跳过的外部库测试计入。
- 回归。隔离 PostgreSQL 16 设置 QL41_PG，go test -p 2 ./app/backtest/... ./app/formula/... ./app/market/infrastructure/postgres/market_ingest ./cmd/market-backfill -count=1 -timeout 25m，33 个包通过。另库 MARKET_INGEST_TEST_DSN 执行 TestAdmission、TestAdmissionNeverPromotePartial、TestAdmissionStoredSession、TestDatedName、TestPublicationGuard、TestEvidenceBatch 全通过。go vet 检查 backtest/internal/svc、market_ingest 与 market-backfill 通过。上述回归不覆盖已单列的真实面板失败。工作树无未提交改动。
- 仅只读提取公共行情与停复牌。本次临时容器、匿名卷及临时目录均已删除并核查，未读取真实账户、未回写生产、未部署。

## 2026-12-29 · PRD v2.5 / TD v1.5 编码与数据专项

用户确认范围见 review.md 及 gates.json。两仓均用第 1 代绑定工作树。明细见 [本轮数据复核](acceptance-v15.md)。下列通过仅指对应断言，不代表已获生产放行。

|任务|先失败的行为|最小改动及回归|边界|
|---|---|---|---|
|3.24|TestRestrictedAdmission 中 IFC 的不可达 FINANCE(1) 仅报一般依赖，INDEX_CLOSE 可静态通过。区分实参后 MY. 和其他编号曾被一并拦截。TestNoUnfrozenSectionData 还检测到 reason 被改写。|在 AnalyzeThrough 的原始 AST 上做分支判断，目录、MCP 与网关共用 CapabilityFor。保留 DEPENDENCY_UNVERIFIED，内部标识控制静态拒绝，可选 detail 解释。TestAdmissionMatrix、TestRestrictedAdmission、TestNoUnfrozenSectionData 对照 168 个调用及七个规则位置通过。|不改变非回测的可用性。固定池五项与 MY. 历史语义分开，候选不自动开启。|
|3.25|TestDirectDeferred 发现卖出规则被拒前已插入一个任务。TestThreeDayWithdrawal 删除 2 月 6 日行情，3 根日线的依赖错误阻断至 9 日，且缺首缺对象。|新建入库前、未冻结入队、重试、执行时复验。TestDeferredBeforeFreeze 在无数据库时拒绝。v8 有限窗口仅查所需前序根数，独立保留策略预热。2 月 5 日可用、6 至 8 日阻断、9 日恢复，未产生冻结输入。旧版输入通过单独测试入口复验。|真实提交时点并发撤回、所有嵌套指标和多来源交集仍需联验。|
|3.26|TestCatalogueAdmission 起初缺目录提示。前端单测缺回测专用筛选。Chrome 中模拟提交 3.8 秒后拒绝原因消失。|网关和目录透传提示。回测编辑器排除明确关闭项，不替受限编号选默认值。旧响应仍可用。表单保留原因。Chrome 使用本地 Vite、模拟目录和提交响应，旧 FINANCE(1) 可编辑，GNB 不出现 GNBLOCK，AB 仍有 ABS，切换版本后旧错误消失。npm run test:formula 共 5 项及 npm run build 通过。|浏览器使用模拟响应，尚缺新候选对真实网关的端到端回执。|
|3.27|TestIndependentSector 未读到东财成分。TestSectorRename 更名后误得同名新板块的 2 个成员。TestSectorConflictingCategory 接受跨分类重复码。|按来源选目录和成员，单板块锁定首次代码，按代码跨更名查找。未知预期数、歧义、错分类和缺批保留未知。三项测试通过。|未证明全分类顺序和早期覆盖，未开放。|
|3.28|TestV15History/ambiguousName 同生效日冲突仍返回乙。|同日名与公告互核，排除冲突，限制最新名回填。TestDatedName、TestV15History 验证截止时间、跨日与冲突。|300750 名称补齐到隔离样本，其他身份未全补齐。|
|3.29|TestShareHistoryExact 发现总股本换算接受非整股。|用十进制有理数按万股转股，拒绝非正、非整数或超出精确表示范围的值。独立脚本按上市日重算 38 股。|缺股本变动的实施原件，不能跨期推断。|
|3.30|TestCompanyProviderContracts 初始未识别 dividend_v2。真实隔离测试暴露税前值缺失及报告期错误。TestEntitlementOrder 发现重排、重复会改变指纹输入。|沿用分页，按证券日保留原始候选，稳定排序和去重，未决对象阻断倒数。0.03、0.18、4.553 仅为重复行单测，4.553 与 2.24 并见时不擅自相加。TestIsolatedPublicFeed 复验 21 批。|未确证公告适用人群、合计范围、版本的仍待核，特殊权利没有自动裁决。|
|3.31|TestUnboundReport 未绑定原文的产品行被回推至披露日。|仅披露日期无法提前 visible_at，补充原件摘要和 I/P/D 全部分页的必要条件。TestUnboundReport、TestEvidenceBatch、TestPublicationGuard 与公司接口分页测试回归。|摘要形状检查不能证明报告内容匹配。现有接口不提供逐版绑定，不据此开放。|
|3.32|TestV15History/independentClose 单个指数有效收盘因缺另一指数被整批拒绝。|同一 daily_revision 按代码独立保存收盘与出处。独立证据数值冲突时拒绝，重复写入一版。TestConflictingArchive 和 TestV15History 回归。|尚缺发布方明确精度、金额映射与阈值两侧证据。|
|3.33|TestConcurrentDistributionBatch 八路同时写，首次出现 idle in transaction、bad connection。|同一 Store 的写事务互斥，既有数据库进程锁、指纹、撤回边界保留。专库复跑 8 次仅 1 个有效批、1 次撤回，再提交旧值被拒。formula_daily 复用原命令，未启动生产日更。|未形成所有来源受影响区间的自动报告。|
|3.34|真实回放触发旧 5,520 股行数断言。与独立 SQL 核对 5,745 个代码的日行数及三日有效数。|按明确的隔离版本绑定断言，保留旧版常量。金额、状态、横截面分组复跑，结果以逐项表为准。|样本断言不符或回归超时不计业务通过。未完成整套发布与回退演练。|

### 候选与回归记录

- 6ab24a7 → 50490d5 → ffc7b2a，前端 d5c940e → e2a36e9 → 14e1b7b。首轮长回放与编码并行，未用最终候选的结果单列。生产数据只读。工作区管理程序曾在本轮移除后端工作树及其绑定注册。按原分支、原路径和相同基线恢复并临时锁定工作树，重放本轮代码再验证。业务主仓的未提交代码没有混入。
- 后端运行 go test -p 1 ./app/backtest/... ./app/formula/... ./app/gateway/interfaces/handler ./app/mcp/interfaces/transport ./cmd/market-backfill -count=1 -timeout 15m。隔离 QL41_PG 有效。最后一次 GOMAXPROCS=1 下 33 包有测试通过，app/backtest 的 TestForwardWire 超时。该测试使用并行子用例共享 14 秒期限，单槽下 10 秒与两个 3 秒请求不能在同一期限串行完成。保持原期限不改测试，GOMAXPROCS=4 重跑整个 ./app/backtest 通过，TestForwardWire 10.03 秒。上述包级结果不覆盖依赖额外环境变量的所有外部数据测试。
- 独立新库 go test ./app/market/infrastructure/postgres/market_ingest -run 'TestConcurrentDistributionBatch|TestDatedName|TestAdmission|TestV15History|TestUnboundReport|TestEvidenceBatch|TestPublicationGuard|TestConflictingArchive|TestCloseProjection' -count=1 通过。QL_V15_PUBLIC 下 go test ./cmd/market-backfill -run TestIsolatedPublicFeed -count=1 通过。go vet ./app/backtest/internal/svc ./app/backtest/application/backtest ./app/formula/research ./app/market/infrastructure/postgres/market_ingest ./cmd/market-backfill 无报错。

### 2026-12-29 · 3.25、3.34 与 3.8 补验

- 3.25 冻结预检在提交时原只复核静态摘要。TestWithdrawnPreview 先对同一窗口验证未变化时可通过，再删除 WMA 所需预热日，使用同一签名命令提交两次。旧路径落入后续未配置服务返回 Unavailable，未给 PREVIEW_CHANGED 拒绝回执。用 Go overlay 保持旧提交入口再现。abb3be7 在新建预检提交时按原股票池、当前发布上界、原始规则与同一可重复读视图重查，比较投影、日历、覆盖、预热和选样。复验失败的两次请求均返回 PREVIEW_CHANGED，仅一条回执、零任务。测试没接队列，未声称真实投递通过。已接受任务及原版本重试仍读冻结版本。
- QL_TEST_PG 与 QL41_PG 指向独立本地测试库。GOMAXPROCS=4，go test -p 1 依次复跑 app/backtest 下 internal/server、internal/svc、internal/logic、infrastructure/frozen、infrastructure/repository/postgres、migrations，六包通过。go vet ./app/backtest/internal/server 和 ./app/backtest/internal/svc 通过。
- 3.34 原 TestStatePanel 交易分支只接旧样本，5,745 码被旧行数拦截。复用同版 rawPanel 和 panelVersion，核对信号和执行行情同源。隔离库按 security 的证券身份与交易所提供 sec 视图。f3fdb1d 只改三份测试，另加经核的暂停上市版本。逐日指标在连续段内重启，按指标库结果选目标，再与独立计算的目标比较。该路径不验证状态函数的完整 DSL 提交及上市前缀。
- [数据与并发](acceptance-v15.md)及[168 项明细](acceptance-v15-168.md)保留诊断与阻断。3.24 已勾选。其余任务继续保留缺口，不以局部成功替代端到端通过。

### 2026-12-29 · TD v1.6 交付切片

不改代码。3.35 的失败、最小实现、回归见上方 3.25 TestWithdrawnPreview、TestThreeDayWithdrawal 和 TestDirectDeferred。3.36 见 3.26 TestCatalogueAdmission、浏览器复验及 5 项前端测试。两项仅覆盖所列行为，完整链路与退市提示另验。

### 2026-12-29 · D15 退市反馈

- 3.37 Red。TestRetirementFeedback 复现两种错误均为 EXECUTION_FAILED。TestDelistingModes 复现普通无挂单误完成，研究无挂单仍有 99970.306 资产而现金 990.306，两种挂卖单都缺开盘失败。TestFrozenDelistingDate 覆盖统计已计未上市日但快照缺退市日。测试初稿编译失败与卖出条件首日即触发均已纠正，不计入行为证据。
- 3.37 Green。预检与直接创建批取区间内退市日。撮合前按已签名 Sample 区分模式。停止走安全枚举，研究移除持仓且不增加现金。取消委托单独记录，保留其余委托优先级。退市后无仓、挂单和前后日期均有回归。QL_TEST_PG 和 QL41_PG 仅指向临时库。go test -p 1 -count=1 在 backtest 的 internal/server、internal/logic、application/backtest、internal/svc、tests 及 market/infrastructure/postgres 六包通过，相关 go vet 通过。TestDelistingHTTP 走临时 PostgreSQL、队列、gRPC、真实读取网关与 Chrome。未下载生产数据。
- 3.38 Red。Chrome 等待退市和股票池提示 6 秒超时。Green。按 error_code 或旧字段同码显示提示，隐藏详情页两处原样重试。普通失败保留重试。Chrome 桌面及手机视口专项、五项前端单测、构建通过。构建生成的 tsconfig.tsbuildinfo 恢复至原提交，未带入候选。

### 3.37 关联回归 · 策略提交

旧 TestResearchRun 的 price-test 不满足开盘证据要求，首次在 441 行被正确拒绝。首轮夹具更换后缺 revision_scope 的环境错误另计。只更新集成夹具为原价、无复权、明确交易所、完整限价修订。分开缺绑定和行情变动，提交前撤回由 TestWithdrawnPreview 验证。交易服务接受后、更正回执协调前改价，核验冻结输入不漂移。使用独立空库重跑 TestResearchContracts、TestResearchRun 均通过，后者 67.76 秒。保留原限流和授权校验。无运行时代码变化。

### 2026-12-30 第二代整合回归

- TestOrderedMigrationFiles 首次缺 0007_cash.sql。保留 dev 的 0006，扩列和报告精度改为 0007、0008，校验嵌入顺序通过。
- TestSharedBatchData 首报 OPENING_EVIDENCE_MISSING，按现金撮合要求使用未复权模拟行情及逐日限价。TestSharedBatchFaults 验证暂缓指数的 DEPENDENCY_UNVERIFIED，保留独立槽位错误校验。TestBatchedPreviewLifecycle 覆盖数据库时间、已确认预检和重试后回收。TestCompactComparison 复现投影丢失指数区间，保留摘要区间及旧版校验。TestFastCloseRequiresSession 复现快速路径读取昨日价格，补齐当日条件和缓存键。第二代修复后定向三个包通过。
- TS 重复 error_code 已消除。diagnostics.test.mjs 复现直读错误、配额合并冲突和退市文案缺失，统一通过共享函数提供安全提示。模拟浏览器原断言依赖裸错误码，改验中文失败、错误码不可见及仍能重试普通错误。详见第二代测试记录。

追加竞态回归。TestWindowBoundToVerifiedUniverse 原夹具生成含规则的 proof 却未标记，触发 INPUT_SNAPSHOT_CHANGED。修正夹具后原断言通过。TestDurablePreview 需要 years.sql 的旧表专库，与 TestVerifiedHistorySQL 的临时库隔离。

### 2026-12-30 第三代整合回归修复
2987877 对原有回归要求做兼容修复，未改业务接口。1366×768 四副图 stock-sidebar.browser.mjs 2.1 两次失败，诊断底栏越界 19.97px，缺值说明增加 25px。行情有副图时保留提示位置，未缺值时隐藏，训练图保留原条件。MCP 任务链接测试等待旧派发提示超时，改用排队位置、已预占和失败后释放三项精确状态。两条定向浏览器复测通过。MCP 网关联验先后复现旧额度文案、旧年化标题和比较组件收到空对象，修正夹具将列表请求也转给隔离网关。正式导出结果见第三代测试报告。

3a15b44 修复现有结算状态显示。TestResearchRun 合成 914 联验在 audit 失败，数据库有 consumed 扣减记录，移动端 mock 独立复现等待已扣额超时。补全 consumed、refunded、released，兼容 charged，负变动改为返还绝对值。settings isolates 复验通过。
