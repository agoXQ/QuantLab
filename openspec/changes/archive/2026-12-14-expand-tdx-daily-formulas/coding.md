# Coding 实施记录

已依据 2026-12-13 对 TD v1 和任务清单的确认进入 Coding。QuantLab 和 QuantLab-FE 的 inspect 结果均指向默认 devflow-coding。1.1–3.6 在 QuantLab 实施。4.1–4.2 的前端实现与浏览器用例在 QuantLab-FE，网关及公式诊断验证在 QuantLab。

## 1.1 公式口径与缓存

- Red — `go test ./app/formula/tests -run TestFormulaProfileLongCrossAndCacheIsolation -count=1`。同一日线夹具中兼容口径应在上穿当天选中，实际选股结果为空。
- Green — 同一命令通过。显式口径触发相应的上穿规则。请求缺省选择旧口径，旧哈希保持一致，未知口径返回 400。两种口径的编译和运行时缓存使用各自的标识。
- Regression — 参与本批包级回归。两条跨日期、跨口径的调用序列及 PostgreSQL 回放夹具均通过。

## 1.2 公式库、策略版本与回测

- Red — `go test ./app/formula/tests -run TestSavedFormulaProfileSurvivesAnUpdateFromAnOlderClient -count=1`。保存响应缺少口径。`go test ./app/backtest/tests -run TestFormulaProfileWireContract -count=1`。策略版本和回测消息无法解码口径字段。新增 PostgreSQL 公式库夹具在重读时发现 SQL Scan 缺一列。新增网关夹具在策略版本响应中发现缺少口径。
- Green — 公式库省略字段的更新沿用该条目保存的口径。策略版本及其创建请求、回测任务、网关读模型都携带口径。真实 PostgreSQL 16 验证公式库保存、更新、发布、列表、策略版本读写、回测任务状态变更与重试。
- Regression — `TestPostgres_QueuedReplayKeepsFormulaProfile` 从失败后入队的任务重新加载，核对首次持仓交易日。兼容任务在第 5 根日线持仓，模拟存量空口径的任务在第 7 根日线持仓。`go test ./app/gateway/interfaces/handler -run TestStrategyVersionPayloadIncludesCalculationProfile -count=1` 通过。

## 1.3 公式 API

- Red — `go test ./app/formula/tests -run TestFormulaProfilePublicContract -count=1`。兼容目录的 LONGCROSS 返回旧描述并遗漏口径。
- Green — HTTP 与现有 Formula RPC 传送显式口径并回显实际口径。目录返回相应函数说明及已知数据依赖。现有 HTTP 代理路径承载试算、解释、选股和公式库。
- Regression — 目录、校验、编译、AST、解释、试算和选股夹具通过。先编译再调用解释，缓存命中时保留正确的函数说明。DYNAINFO 实时编号、REFX 和分时 TF 在能力校验时被拒绝。

## 2.1 基础日线项与数学

- Red — `go test ./app/formula/tests -run TestTDXDailyMath -count=1`。交易日及金额别名原本无法识别，数学和区间函数在编译阶段报告未知函数。
- Green — 通达信日线目录增加 26 项。固定输入覆盖交易日编码、成交额单位、区间开闭、标量与序列混合、无效值、十进制舍入。理论涨跌停与现有官方涨跌停字段使用同一日线夹具比对。理论计算按输入价格和比例保留两位小数。对照依据为[通达信公式系统函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)和可复算的固定夹具。
- Regression — `TestTDXDailyMath` 和 `TestConcurrentDailyProfileCompilation` 通过。旧策略可以继续使用 DATE 或 AMO 作为自定义变量名。尚未使用通达信客户端导出结果交叉核对。

## 2.2 日期、位置与窗口

- Red — `go test ./app/formula/tests -run 'TestTDXRefDateAsOfAndHistory|TestTDXDailyWindows' -count=1`。原先缺少 REFDATE 和其余窗口函数，旧正周期实现也拒绝零窗口。新增 `TestTDXWindowCompileBoundaries` 首次运行发现 TFILT 接受分时参数和非法日期、REFV 接受负字面量、BARSSINCEN 接受动态周期。
- Green — AC-1.2 的 19 项函数均接入通达信日线目录。兼容口径下，SUM、HHV、LLV、HHVBARS、LLVBARS 的零窗口从确认覆盖的首个有效样本计算。正周期的既有入口保留。截断导致结果不可确认时返回未知，试算和选股带 `history_insufficient`。回放数据适配器使用同一历史起点核对方式。TFILT 的纯日期区间包含起止日，结束日在求值日期之后时返回未知，非零分时参数在编译阶段拒绝。
- Regression — QuantLab 的 Formula、Backtest、Strategy、Gateway 包级测试通过。日期夹具验证了无行情日期及未来记录不回填，窗口夹具验证了动态参数、零值、并列处理及 SUMBARS 与 SUMBARSX 的差异。覆盖验证包含直接执行、试算 HTTP 和盘后选股。嵌套公式热缓存测试先复现诊断丢失，再验证缓存重用时仍回显覆盖不足。指标单测 `TestTDXWindowFirstValidAndMostRecentTie` 核对首个有效值和最近并列极值。函数按[通达信日线函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)和可复算固定夹具核对。并列顺序、REFV 边界尚无通达信客户端导出对照。性能基准留在 4.4。
- 覆盖边界 — 生产仓库适配器用证券上市日确认历史起点。上市日数据缺失、证券目录未覆盖或请求只含最近一段历史时，依赖历史起点的结果保留未知。

## 2.3 条件窗口、递推、抛物转向与信号过滤

- Red — `GIN_MODE=test go test ./app/formula/tests -run '^TestTDXDailyState$' -count=1`。UPDOWN、条件窗口、递推和信号函数无法编译，旧 EMA 在首个样本返回未知，旧口径的公开目录拒绝 FILTER。新增回测 `TestService_TDXStatefulSignalsReplay` 首次运行无任何持仓，定位到信号过滤器将连涨判定的前导预热样本当作中途缺数。
- Green — 19 个新函数和 FILTER 进入显式兼容目录。兼容 EMA 和 EXPMA 以首个有效值初始化，EXPMEMA 以首段满足周期的连续样本均值初始化。SAR 和 SARTURN 使用既有日线高低值；开平使用同一状态轨迹，预热结束后启动，遇到中途缺失时保留未知。TFILTER/TTFILTER 的非零模式返回对应事件；已有仓位时同日优先平仓，无仓位且多空同时开仓时不发单。依赖递推初值和开平历史的函数在数据截断时返回未知。
- Regression — `TestTDXDailyState`、`TestTDXStateWarmCacheAndTruncatedHistory`、`TestTDXStateAfterMissingSamples` 与 `TestService_TDXStatefulSignalsReplay` 通过。夹具覆盖旧版 EMA 种子、新版冷热求值、历史截断、缺数后重新初始化、同日冲突及次日开盘的开平仓回放。公式、回测、策略和网关 Go 包级回归与 `git diff --check` 通过。
- 对照边界 — 递推和信号根据[通达信公式系统函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)及固定的可复算轨迹验证。SAR 初始化、转向价格、EXPMEMA 种子及同日冲突明细待通达信客户端导出对照。

## 2.4 IFC 与 TESTSKIP

- Red — `GIN_MODE=test go test ./app/formula/tests -run '^TestTDXControl(Flow|Compile)$' -count=1`。兼容入口无法识别 IFC 和 TESTSKIP，分支与中止夹具在编译阶段失败。
- Green — 编译计划保留 IFC 和 TESTSKIP 调用及参数边界。IFC 读取条件序列最后一个样本，仅求值所选分支。条件未知时输出未知。TESTSKIP 在最后一个条件值非零时退出该证券在当前求值日的执行。QuantLab 的单一最终结果在退出时为未知，选股和回测均无该次信号。`TESTSKIP(FALSE)` 继续运行后面的语句。既有口径保持原有能力目录。
- Regression — `TestTDXControlFlow` 验证未选分支的运行错误不会触发、分支条件取序列末端、历史较早的信号不会终止当前求值以及嵌套表达式的退出传播。`TestTDXControlCompile` 验证参数数量、两条分支的能力校验及缓存后的计划类型。`TestTDXControlBatchesOnlyReachedDailyField` 验证按需批量读取实际执行路径中的 DaoShare 字段。普通计划保留原批量预读方式。`TestService_TDXControlSkipsOnlyCurrentStockAndDay` 验证同批其他证券和之后的求值日期继续运行。相关 Go 包回归及 `git diff --check` 通过。
- 对照边界 — 末端条件和提前退出行为依据[通达信公式系统函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)及固定日线夹具验证。QuantLab 按单一最终结果应用退出语义。

## 2.5 字符串类型与函数

- Red — `GIN_MODE=test go test ./app/formula/tests -run '^TestTDXString' -count=1`。原先字符串公式无法编译，STRLEN 等函数未注册。新增边界测试进一步复现 IFC 缺失值在字符串操作里被误判为类型错误，以及标量转换结果在 REF 中没有按交易日广播。
- Green — 通达信口径新增字符串标量和以交易日对齐的字符串序列，支持 CON2STR、VAR2STR、STR2CON、STRLEN、STRCAT、STRCAT6、STRSPACE、SUBSTR、VARCAT、VARCAT6、STRCMP、FINDSTR。常量与序列按各自的函数约定取末值或广播。REF 和 REFV 可回引字符串。试算通过 `string_values` 区分有效空串与未知，数值转换失败时试算及选股返回 `string_conversion_failed` 对应证券。旧口径的数值输出和函数目录沿用原行为。
- Regression — `TestStringSeriesKeepsAxisAndMissingDistinction` 验证时间轴与字符串值不可变。`TestTDXStringFunctions` 验证中文、切片边界、精度、比较、广播、错误参数和历史引用。`TestTDXStringHTTPEmptyUnknownAndConversionWarning` 与 `TestTDXStringConversionDiagnosticsSurviveCache` 验证 HTTP 和缓存语义。`TestService_TDXStringSignalReplaysPreviousTradingBar` 验证前一交易日字符串信号及次日开盘成交。相关 Go 包回归和 `git diff --check` 通过。
- 对照边界 — 采用[通达信公式系统函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)所示的中文长度与从 1 开始的下标，统一以 GBK 字节计算长度和切片。跨中文字符边界切片、GBK 不支持的字符返回未知。这两项边界待通达信客户端导出对照。账户板块及标识来源和权限快照安排在 3.6。

## 3.1 日线批次发布、可见时间、固定快照和覆盖查询

- Red — 用隔离 PostgreSQL 16 运行 `TestDailyPublicationKeepsCommittedRevisions`。首轮在检查两次发布的历史修订时发现批次修订表缺失。
- Green — 每个来源、数据集和交易日的修订与既有日线投影在同一事务提交。翻页中断、预算耗尽和空刷新保留已有发布，重复提交相同数据复用修订。撤回追加新修订，已固定的快照仍可读到原数据。可见时间取已核实的来源时间，缺少证据时使用实际观测时间。
- Regression — `TestDailyPublicationVisibilityCoverageAndRollback`、`TestHistoricalDayReplacementIsAtomic`、`TestExpandedDailyFieldsReplaceOldCheckpoints` 和 `TestDailyPagesDoNotReturnPartialResultsWhenBudgetStops` 通过。覆盖 CLI 在临时 PostgreSQL 验证了指定截止日、按交易日分页及响应快照编号。`TestPublishedFormulaFieldsKeepSnapshotAndCutoff`、`TestTDXFormulaReturnsDailySnapshot`、`TestPostgres_PinnedDailySnapshotSurvivesRetry` 和 `TestPostgres_QueuedReplayKeepsFormulaProfile` 通过，覆盖兼容试算固定快照、晚到修订、指定时点和回测重试。旧任务沿用原数据读取路径。
- 验证边界 — 使用临时 PostgreSQL 与离线 DaoShare 响应夹具。历史回补缺少可信可见时间时，从实际观测时间开始可见。

## 3.2 证券目录、历史变更与 ST 快照

- Red — `go test ./app/formula/tests -run '^TestTDXSecurityIdentity$' -count=1`。兼容口径的 CODE 和 STKNAME 裸写报未知变量，函数形式及其余四个函数报未知函数。回测集成首次运行时，单独的 NAMELIKE 被规划为数值结果，缺少名称仍生成 HOLD 记录。
- Green — 兼容口径开放 CODE、STKNAME、CODELIKE、NAMELIKE、NAMEINCLUDE、GETNAMEOFCODE。三种名称和代码匹配表达式规划为筛选。带市场的代码精确匹配。未知市场使用唯一匹配，同号多市场时返回未知。名称按证券、公告可见时间和生效区间读取固定快照。历史序列的每个交易日使用当日可见的数据。目录名称从实际观测起可见，日期过滤以公告日为准的回补跳过缺公告日的记录。
- Green — `stock_basic` 在写既有目录的事务内发布可查询快照。`namechange` 按公告自然日分页，每段最多 31 日，整段完成才发布并记检查点。变更已发布历史批次后，修订从实际观测起可见。覆盖查询分别按目录采集日、改名公告日和 ST 交易日显示结果。兼容口径下，ST 名单命中返回 1，完整名单未命中返回 0，未发布、晚到或缺失名单返回未知。
- Regression — `TestNameHistoryFetchesOnlyValidatedAnnouncementPages` 验证公告参数、同代码跨市场、空范围、越界响应和预算中断。PostgreSQL 16 的 `TestPostgres_TDXSecurityHistoryAndST` 验证改名前后、公告未生效、生效未公告、同日盘前截止、历史引用、公告更正、目录从观测起生效、覆盖缺口、三态 ST，以及同一表达式在新旧固定快照上的回测信号。覆盖 CLI 和 3.1 的批次、固定快照回归通过。
- 验证边界 — 本轮使用临时 PostgreSQL 和离线响应夹具，DaoShare 线上实际历史起点与字段覆盖待取样。`namechange` 已接入维护命令，通过显式数据集选项运行。接口口径与 [Tushare 股票曾用名](https://tushare.pro/document/2?doc_id=100) 和 [通达信公式系统函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html) 对照。

## 3.3 板块、行业与指数日线

- Red — `go test ./app/formula/tests -run '^TestTDXDailyBlockCatalog$' -count=1`。新口径下板块标识报未知变量，板块查询、市场宽度、估值及两个盘后编号函数报未知函数。
- Green — `market-backfill` 接入 `tdx_index`、`tdx_member`、`tdx_daily`、`sw_daily`、`index_member_all`、`index_weight` 和补充指数行情 `index_daily_major`。批次通过既有请求预算、快照发布和覆盖查询路径。申万目录合并当前与历史记录，按生效区间过滤，目录从采集时可见。指数权重按月分页并保留源报告日。只在完整成分及对应日期均有证据时计算相应指标。维护范围与参数见 deploy/MARKET_BACKFILL.md。[通达信板块目录](https://tushare.pro/document/2?doc_id=376) · [通达信板块成分](https://tushare.pro/document/2?doc_id=377) · [通达信板块行情](https://tushare.pro/document/2?doc_id=378) · [申万行业成分](https://tushare.pro/document/2?doc_id=335) · [申万行业行情](https://tushare.pro/document/2?doc_id=327) · [指数权重](https://tushare.pro/document/2?doc_id=96)
- Green — 23 个公式入口进入显式通达信日线目录。概念、风格、地域、普通行业以通达信目录识别，`LEVEL1HYBLOCK` 与 `MOREHYBLOCK` 分别取申万一级与三级观察，字段说明标明该来源。板块代码限定目录，序号按板块代码排序。板块估值取同日源 PE/PB，指数成分不足或行情不全时保留未知。板块和指数行情自身可以提供 REF 的日线日期轴。筛选和回放使用同一历史快照。
- Regression — `TestBlockSourceResolvesDatedCatalogueAndWeights` 验证分页、完整市场标识、两个申万状态及月度报告日期。`TestPostgres_TDXBlockHistoryAndMarketNumbers` 核对成分增删、并存板块排序、地区和行业归属、空板块、缺页、同一证券行业切换、PE/PB、板块上涨/下跌与沪深京宽度差异、指数完整与部分成分、B 股排除、缺限价、定版回测和月度检查点。临时库覆盖命令输出七个数据集。3.1、3.2 的发布、固定快照、公式和回测通过回归。

### 盘后编号核对

编号定义来自 [通达信公式系统](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)。指数价格和来源单位依据 [指数日线接口](https://tushare.pro/document/2?doc_id=95)。验证使用可复算的 PostgreSQL 夹具，实际 DaoShare 覆盖和通达信客户端数值样本待验收取样。

| 函数 | 编号 | 盘后处理或待验收证据 |
|---|---:|---|
| MAINZSHQ | 0 | 收盘价，逐一验证 M=0–5 |
| MAINZSHQ | 1 | 昨收，逐一验证 M=0–5 |
| MAINZSHQ | 2 | 开盘，逐一验证 M=0–5 |
| MAINZSHQ | 3 | 最高，逐一验证 M=0–5 |
| MAINZSHQ | 4 | 最低，逐一验证 M=0–5 |
| MAINZSHQ | 5 | 成交额待核对单位及各指数统计范围。深证成指和创业板指的成分成交额可能与行情软件展示的板块总额有差异 |
| MAINZSHQ | 6 | 上涨家数待核对各指数采用成分范围还是市场范围 |
| MAINZSHQ | 7 | 下跌家数待核对各指数采用成分范围还是市场范围 |
| MAINZSHQ | 8 | 日涨幅待核对通达信返回比例或百分数 |
| MAINZSHQ | 9 | 三日涨幅待核对返回单位及三日的基准收盘 |
| TOTALHQINFO | 1 | 沪深京 A 股上涨家数，按有交易的日线涨幅统计 |
| TOTALHQINFO | 2 | 沪深京 A 股下跌家数，按有交易的日线涨幅统计 |
| TOTALHQINFO | 3 | 以收盘价等于官方涨停价计算，限价覆盖不足时未知 |
| TOTALHQINFO | 4 | 以收盘价等于官方跌停价计算，限价覆盖不足时未知 |
| TOTALHQINFO | 5 | 上一交易日上涨家数，日历或上一交易日数据不足时未知 |
| TOTALHQINFO | 6 | 沪深京 A 股日线成交额汇总，按亿元输出 |

`MAINZSHQ` 的 N=5–9 与 `TOTALHQINFO` 的未核验新编号会在编译阶段被拒绝。[通达信 V7.73 更新说明](https://www.tdx.com.cn/article/category/softupdate.html)

## 3.4 跨证券指标引用与横截面计算

- Red — `go test ./app/formula/tests -run '^TestTDXCrossSectionCatalog$' -count=1`。四个入口均报未知函数。`go test ./app/backtest/tests -run '^TestAsync_CancelInterruptsInFlightFormula$' -count=1`。旧取消路径已写入任务状态，阻塞中的公式仍在等待。
- Green — 通达信日线口径接入 `CALCSTOCKINDEX`、`HORCALC`、`INSORT`、`INSUM`。跨标的用完整市场代码和北京时间交易日对齐。命名指标按冒号输出顺序取线，无命名输出的既有表达式按单一最终输出处理。引用优先使用调用者自己的指标，其次使用有权访问的公开指标。内置默认指标包括 MACD、KDJ 和 BOLL。编译依赖图按指标名称检测环与无效输出序号，读取行情前报告错误。
- Green — 横截面使用求值日的已发布完整成分。缺价量、指标值或所需权重时剔除该样本并输出缺数诊断。无有效样本时返回未知。`HORCALC` 支持总股本、流通股本、等权、流通市值和总市值。排名和极值位置同值按完整证券代码定序，最终输出保留请求顺序。每次求值复用已读取的行情和成分、已解析的指标版本、已计算的指标序列与横截面。深度、证券数和样本数设有限制。
- Green — PostgreSQL 公式库保留可见版本，待执行回测固定市场快照和指标库修订编号。指标被撤下公开后，原调用者仍需通过当前权限检查。回测服务的运行上下文接收同一进程的取消请求，正在等待的成分查询可直接中断，保留用户提交的取消原因。
- Regression — `TestTDXCrossSectionAlignmentAndDeduplication` 验证北京时间日期边界、停牌缺行、按期成员、各统计方式、等值次序、请求排序与依赖读取次数。`TestTDXCrossSectionCyclesAndCancellation` 验证间接环、非法输出、公开指标无法透传作者私有权限、取消后的及时退出。`TestPostgres_TDXCrossSectionSnapshotAndCancellation` 验证数据库版本提交边界、真实成分与权重查询、回测读取池外证券、权限撤回及 PostgreSQL 查询在锁释放前取消。`TestPostgres_PinnedDailySnapshotSurvivesRetry`、`TestAsync_CancelInterruptsInFlightFormula` 和 `TestFormulaCallerUsesAuthenticatedIdentity` 验证固定版本重试、运行中任务取消和网关调用者传递。
- 对照边界 — 参数和统计方式按通达信文档核对，具体并列顺序、默认内置指标数值和生产级性能待后续验收。横截面只使用已接入的系统板块和可查询历史成分，账户自定义板块由 3.6 接入。[通达信函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html) · [通达信横向统计示例](https://help.tdx.com.cn/gspt/docs/markdown/tdxgs-1d1k7biu16p6s/tdxgs-1d1p8b1jsdnhk.html)

## 3.5 主营分项、公告关联、分红送转与复权

- Red — `go test ./app/formula/tests -run '^TestTDXCorporateActionsCatalog$' -count=1`。兼容入口中的主营标识报未知变量，主营函数写法和三个权息函数报未知函数。
- Green — `market-backfill` 支持 `fina_mainbz/<市场限定代码>`、`dividend`、`adj_factor`。主营按证券和报告期读取行业、产品、地区分项，关联 `disclosure_date.actual_date`，同时检查实际披露日和快照可见时间。缺实际披露的报告仍显示季度缺口。权息仅采已实施记录，保留每股送转、税前现金和实施公告日。复权因子按交易日和版本保存。按原有预算、分页和检查点运行。
- Green — `MAINBUSINESS` 返回最近可见报告的主营分项。显示优先取行业，再选产品、地区。 `SPLIT` 按除权日倒数，支持送转比例与每股税前现金。`SPLITBARS` 以除权后首根实际日 K 为起点，支持送转、现金或任一。`DIVFACTOR` 支持自适应、不复权基线、等比前复权和等比后复权。前复权以求值窗口末根可用 K 线日期为锚，缺该日因子时返回未知。函数缓存区分复权模式。
- Regression — `TestCompanyProviderContracts` 核对实际披露和计划、分页分项、实施状态、税前金额、空批次及复权字段。 `TestPostgres_TDXCorporateActionsVisibilityAndAnchors` 核对公告前后及同日截止、旧快照、观测时修订、两次权息、停牌 K 线计数、未知缺口、三种行情复权模式和固定快照回测。覆盖 CLI 在临时 PostgreSQL 输出三类数据集，3.1–3.4 有关集成用例通过回归。
- 对照边界 — 本轮采用离线供应商响应和临时 PostgreSQL。DaoShare 历史覆盖、通达信原生主营文本格式、现金分红取值及客户端复权数值待取样。新版配股扩展留待核对。[通达信函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html) · [主营构成](https://tushare.pro/document/2?doc_id=81) · [财报披露](https://tushare.pro/document/2?doc_id=162) · [分红送股](https://tushare.pro/document/2?doc_id=103) · [复权因子](https://tushare.pro/document/2?doc_id=28)

## 3.6 账户组合、自定义板块与证券标识

- Red — `go test ./app/formula/tests -run '^TestTDXAccountFunctionsCatalog$' -count=1`。五个入口的无括号形式报未知变量，调用形式报未知函数。
- Green — `tdx_daily_v1` 支持 `ZHBLOCK`、`ZHBLOCKNUM`、`ZDBLOCK`、`ZDBLOCKNUM` 和 `TOKENWORD`。名称按字典序返回，以逗号分隔。`INBLOCK`、`BLOCKSETNUM` 和横截面函数支持 `MY.板块名`。兼容口径目录按既有日线能力契约暴露这些入口。[通达信公式函数列表](https://help.tdx.com.cn/gspt/docs/markdown/redword/functionlist.html)
- Green — Market 增加登录后专用的 `GET/PUT/DELETE /api/v1/watchlist/formula-data`。PUT 替换账户配置。请求的 `portfolios` 和 `blocks` 使用带 `name`、`stock_codes` 的列表。`markers` 使用证券代码到文字的映射。写入使用带市场后缀的完整代码。GET 读取当前配置及 `account_snapshot_id`，账号由登录身份确定。账户股票组合、自定义板块与原有策略组合和自选列表分别维护，首次历史记录从实际写入时开始。
- Green — PostgreSQL 按账户、版本、授权代数和可见时间保留快照。试算与选股支持传回固定版本，新兼容回测在创建时保存该版本，执行和重试从任务读取。历史缺快照返回未知及缺数诊断，完整快照内未设置返回空字符串或零。权限撤销后固定旧快照也无法访问，重新启用只打开新授权代数。公开指标在调用账号内读取依赖。动态板块和条件分支按需授权并复用本次求值的数据，跨次函数缓存用账户、快照和既有估值参数分区，并在命中前重新检查权限。
- Regression — `TestPostgres_TDXAccountSnapshotAndAccess` 覆盖未设置和历史缺数、按交易日和显式时点读取、同代码跨市场、历史字符串引用、公开指标按调用人取值、公开可见性撤回、账户权限撤回及重新授权、固定版本选股和回放、共享缓存隔离和刷新。Market 管理、网关身份转发、回测创建时固定版本和 PostgreSQL 回测任务列表回读均由专项用例覆盖。新用例在临时 PostgreSQL 16 下通过竞态检查。3.1–3.5 的快照、历史证券、板块、跨证券和权息集成用例通过回归。
- 对照边界 — 账户数据由 QuantLab 维护，通过登录后的 API 配置。通达信客户端的账户数据导入和原生结果对照未纳入本轮验证。

## 4.1 策略版本的公式口径

- Red — QuantLab-FE 的 `node --test scripts/formula-profile.browser.mjs` 在 Chrome 中进入旧策略编辑页，预期存在口径选择器，实际匹配到 0 个。QuantLab 的 `go test ./app/gateway/interfaces/handler -run '^TestSaveSignalsChecksTheStoredFormulaProfile$' -count=1` 发现网关拒绝通达信口径的正常选股哈希，同时接受了同表达式的旧口径哈希。
- Green — 首次创建默认使用 QuantLab 原口径。编辑从最新已保存版本读取口径，保存时创建一个版本并携带明确的 `formula_profile`，保存发布引用该次创建的确切版本。公式库条目显示并保存口径。复用不同口径的条目时先确认整版切换，取消保留原草稿，再次选择可重新确认。校验、解释和编辑器目录查询使用当前口径。
- Green — 策略版本可进入已带口径的试算页面，策略版本选股继承同一口径。试算展示服务端回显，试算和选股均检查执行回显。回测创建使用选定的版本 ID 由服务端固定口径，详情从任务记录展示口径及可用快照编号。网关按已保存口径核对选股信号的公式哈希。
- Regression — Chrome 与 API 夹具覆盖旧版本默认值、不同口径公式复用的取消与确认、保存重新打开、显式新建策略、公式库存储、校验和解释请求、策略版本试算及选股、固定版本创建回测以及详情的旧任务和快照展示。真实 PostgreSQL 16 覆盖公式库回读、策略版本只追加、回测重试继续使用固定口径。网关测试确认两种口径的正确哈希均可保存，并拒绝错误口径的值。生产环境未参与本轮验证。

## 4.2 DSL 参考、补全和诊断

- Red — QuantLab-FE 的 `node --test scripts/formula-dsl.browser.mjs` 在策略编辑器断言函数名搜索入口时实际匹配到 0 个。QuantLab 的 `TestNumberedFunctionsEvaluateAsOfDate` 中，缺失的财务字段返回未知，但缺数据诊断为空。`TestFormulaProfileRejectsFutureCallsWithDiagnostic` 中，公式在校验、编译和试算已被挡下，实际返回了未知函数及通用能力错误，缺少专用前视诊断。
- Green — DSL 参考默认展示函数，按名称搜索、每页展示 10 个函数。字段和示例使用独立视图。参考与编辑器补全共用后端函数目录，按口径查询和缓存，校验口径回显，显示参数类型、数据依赖和支持编号。编号和日线字段随现有后端能力开放。函数目录加载失败支持重试。
- Green — 编辑器诊断由同口径的后端校验给出，切换口径、修改表达式或离开编辑器会取消旧请求。前视与回画调用通过原入口返回专用拒绝理由。缺失的日线输入保留未知并用既有缺数摘要返回；有效的零不标成缺失。试算与选股显示受影响的股票，转换失败有单独反馈。
- Regression — Chrome 使用本地 API 夹具验证分页、大小写无关搜索、跳页后搜索回第一页、目录依赖和字段能力、CodeMirror 插入、迟到校验、错误口径回显拦截及重试、切回已缓存口径、缺失字段与前视拒绝。4.1 的 Chrome 策略版本流程一并复跑。QuantLab 的实际 Formula HTTP/应用用例覆盖两种口径的前视拒绝、缺数和有效零。生产环境未参与本轮验证。

## 4.3 两仓端到端回归

- Red — 本机 Chrome 通过 Vite、Gateway、Strategy、Formula 和 Backtest 核对 2025-06-05 的信号与次日成交。回测的成交时间错误地返回任务运行日 2026-12-13，而持仓已按历史交易日更新。Red 用例记录于 QuantLab-FE 的 `scripts/formula-e2e.browser.mjs`。
- Green — 历史回放用信号日北京时间 15:00 记委托，并用次一交易日北京时间 09:30 记成交及订单的成交时间。交易日历、选股条件、成交价格和数量计算沿用原有规则。历史已完成任务的存量记录无需迁移。PostgreSQL 回放单测分别验证新、旧口径。
- Regression — `TestTDXApprovedPRDCatalogue` 从 PRD 逐项查询 9 组共 139 个条目，补验已有价量函数、`SUMBARSX` 的成功阈值和 `FGBLOCK` 的完整成分结果。每个条目的夹具值、测试入口、盘后编号和边界见 [4.3 两仓对照记录](./regression-4.3.md)。
- Regression — 六个本地服务与 PostgreSQL 16 跑过真实 Browser → Vite → Gateway → RPC／HTTP。兼容口径的试算、选股均在 2025-06-05 命中，次日开盘成交。省略口径的旧版本于 2025-06-09 命中，次日开盘成交。尾部追加 2025-06-12 极端 K 线后历史结果不变。用例制造首次行情读失败，发布修订后旧任务重试保持快照 16 并逐笔复现，选择修订快照 19 的新任务没有该信号。
- 对照边界 — 所有上述结果使用可复算夹具和隔离数据库。未核验编号、客户端逐标的导出和真实 DaoShare 历史覆盖仍按 3.3、3.5 的既定开放边界处理。无生产执行。

## 4.4 固定样本性能基准

- Red 走查 — 已有 `BenchmarkBacktestFormulaDay` 在进程内使用模拟内存行情，无法验证正式 SQL 批次、任务常驻内存和被锁住的数据库查询取消期限。
- Green — 增加 Linux 环境基准入口。在独立 PostgreSQL 16 中加载 500 只股票、120 个模拟交易日及 3 个交叠板块。使用 4 vCPU、4 GiB 的后端容器分别预热并记录 10 次基础价量与横截面请求及完整回放。以 `pg_stat_statements` 记录 SQL 调用，并在实查询等待锁时取消真实回放任务。
- Regression — 单日横截面 p95、120 日跨板块回放 p95、进程 RSS 增量以及取消耗时全部满足 AC-3.3。每次样本、读取分类和复跑入口见 [4.4 性能基准](./performance-4.4.md)。Formula、Backtest、Market 历史维护和 market-backfill 的本地 Go 回归通过。4.4 的执行场景使用固定样本和隔离容器。

## 4.5 双仓隔离环境演练

- Red。QuantLab-FE 的 `scripts/formula-mixed-profile.browser.mjs` 使用旧版目录响应，原实现未显示能力不可用且允许选择兼容口径。回归因缺少预期提示失败。
- Green。口径选择器复用原口径目录的显式能力确认。旧服务仍能提供原口径目录。客户端在提交兼容策略前实时核对兼容目录回包。服务切回旧版时，校验在策略和策略版本写请求之前失败。
- Regression。三个 Chrome 回归和两个公式可用性测试通过。两份实际前端构建对两套 Go 后端的四种组合通过。PostgreSQL 中旧记录和新增列均保留，旧版 worker 保留排队任务，候选 worker 按原快照重入队完成。维护预算耗尽后重开连接池与 loader 锁，只回补未完整发布的交易日。详情见 [4.5 演练证据](./rehearsal-4.5.md)。

## 本批验证命令

- `GIN_MODE=test go test ./app/formula/... ./app/strategy/... ./app/backtest/... ./app/gateway/... ./pkg/formulaprofile` 通过。
- `GIN_MODE=test go test ./app/formula/tests ./app/strategy/tests ./app/backtest/tests -run 'TestPostgres_|TestTDXDailyMath|TestFormulaProfile|TestSavedFormulaProfile' -count=1 -v` 通过。三个测试包分别连接临时 PostgreSQL 16 的隔离数据库，通过 `FORMULA_TEST_DSN`、`STRATEGY_TEST_DSN`、`BACKTEST_TEST_DSN` 配置。执行结果中公式库、策略和回测 PostgreSQL 用例均为 PASS。
- `GIN_MODE=test go test ./cmd/market-backfill ./app/market/... ./app/formula/... ./app/backtest/... ./app/strategy/... ./app/gateway/...` 通过。
- `go test ./cmd/market-backfill ./app/backtest/tests ./app/market/infrastructure/postgres/market_ingest ./app/formula/infrastructure/dataport ./app/formula/tests -run 'TestDailyPages|TestPostgres_|TestDailyPublication|TestHistoricalDay|TestExpanded|TestPublishedFormula|TestTDXFormulaReturnsDailySnapshot' -v -count=1` 通过。数据库用例连接临时 PostgreSQL 16，通过 `MARKET_INGEST_TEST_DSN`、`FORMULA_PUBLICATION_TEST_DSN`、`FORMULA_TEST_DSN` 和 `BACKTEST_TEST_DSN` 配置。
- `go test ./cmd/market-backfill ./app/market/infrastructure/postgres/market_ingest ./app/formula/infrastructure/dataport ./app/formula/tests ./app/backtest/tests -run 'TestNameHistory|TestDailyPages|TestTDXSecurity|TestPostgres_TDXSecurity|TestDailyPublication|TestPublishedFormula|TestPostgres_PinnedDailySnapshot' -v -count=1` 通过。3.2 的历史公式用例通过 `SECURITY_HISTORY_TEST_DSN` 连接独立临时库。
- `go test ./cmd/market-backfill ./app/market/infrastructure/postgres/market_ingest ./app/formula/infrastructure/dataport ./app/formula/tests ./app/backtest/tests -run 'TestBlockSource|TestTDXDailyBlockCatalog|TestPostgres_TDXBlock|TestPostgres_TDXSecurity|TestDailyPublication|TestPublishedFormula|TestPostgres_PinnedDailySnapshot' -v -count=1` 通过。板块测试通过 `BLOCK_HISTORY_TEST_DSN` 连接独立 PostgreSQL 16。
- `go test ./app/formula/tests ./app/formula/infrastructure/dataport ./app/backtest/tests ./app/gateway/interfaces/handler ./app/market/infrastructure/postgres/market_ingest -run 'TestTDXCrossSection|TestPostgres_TDX|TestPostgres_PinnedDaily|TestPostgres_SavedFormula|TestAsync_Cancel|TestFormulaCaller|TestDailyPublication|TestPublishedFormula' -count=1 -v` 通过。新版跨证券集成测试通过 `CROSS_SECTION_TEST_DSN` 连接独立 PostgreSQL 16。
- `go test -race ./app/formula/tests ./app/backtest/tests ./app/gateway/interfaces/handler -run 'TestTDXCrossSection|TestAsync_Cancel|TestFormulaCaller' -count=1` 通过。
- `go test ./cmd/market-backfill ./app/formula/tests ./app/backtest/tests ./app/formula/infrastructure/dataport ./app/market/infrastructure/postgres/market_ingest -run 'TestCompanyProvider|TestTDXCorporate|TestPostgres_TDX|TestPostgres_PinnedDaily|TestPublishedFormula|TestDailyPublication' -v -count=1` 通过。公司数据用例通过 `COMPANY_HISTORY_TEST_DSN` 连接独立 PostgreSQL 16。
- `go test -race ./app/formula/tests ./app/backtest/tests ./app/gateway/interfaces/handler ./app/market/internal/server -run 'TestPostgres_TDXAccount|TestPostgres_AccountFormula|TestPostgres_JobCRUD|TestTDXAccount|TestBacktestPinsAccount|TestAccountFormulaRoutes|TestFormulaCaller' -count=1 -v` 通过。新集成用例通过 `ACCOUNT_FORMULA_TEST_DSN` 和 `BACKTEST_TEST_DSN` 连接临时 PostgreSQL 16。
- `go test ./app/formula/tests ./app/formula/infrastructure/dataport -run 'TestPostgres_TDX(CrossSection|Block|Security|CorporateActions)|TestDailyPublication|TestPublishedFormula' -count=1 -v` 通过。历史数据套件使用各自的独立临时数据库。
- QuantLab-FE 的 `node --test scripts/formula-profile.browser.mjs`、`npm run test:formula`、应用与 Vite 配置 TypeScript 检查及 Vite 生产构建通过。浏览器通过 `QUANTLAB_BROWSER_URL` 访问本地 Vite，使用本机 Chrome 和临时 Playwright 安装。
- `go test ./app/formula/tests ./app/strategy/tests ./app/backtest/tests ./app/gateway/interfaces/handler -run 'TestPostgres_(SavedFormulaProfile|StrategyCRUDAndIncrement|VersionAppendOnly|QueuedReplayKeepsFormulaProfile)|TestFormulaProfile|TestSaveSignalsChecksTheStoredFormulaProfile|TestStrategyVersionPayloadIncludesCalculationProfile' -v -count=1` 通过，数据库用例连接本机临时 PostgreSQL 16。Gateway、Formula、Strategy 和 Backtest 包级回归通过。
- 4.2 的 `node --test scripts/formula-dsl.browser.mjs scripts/formula-profile.browser.mjs` 两个浏览器场景通过。使用本机 Chrome、临时 Playwright 与本地 Vite。前端 `npm run test:formula`、应用 TypeScript 检查和 Vite 生产构建通过。
- `go test -race ./app/formula/tests -run 'TestNumberedFunction|TestFormulaProfile|TestSavedFormulaProfile|TestTDXAccountFunctionsCatalog' -count=1 -v` 所涵盖的公式用例通过。Formula、Gateway、Strategy 和 Backtest 包级回归通过。
- 4.3 的 `node --test scripts/formula-e2e.browser.mjs scripts/formula-profile.browser.mjs scripts/formula-dsl.browser.mjs` 共三个场景通过。第一项使用六个实际服务和隔离 PostgreSQL 16，另外两项使用 API 夹具。
- Formula、Strategy、Backtest、Gateway、Market 账户服务及 market-backfill Go 回归通过。Market 日线入库及信号历法套件在新的 `MARKET_INGEST_TEST_DSN` 临时库中通过，复用已填充夹具的第一次合并复跑曾因应为空的信号日已有记录而失败。
- `go test -race ./app/backtest/tests ./app/formula/tests -run 'TestPostgres_(QueuedReplayKeepsFormulaProfile|PinnedDailySnapshotSurvivesRetry)|TestTDX(ApprovedPRDCatalogue|PriceVolumeCompatibilityFixture)|TestFormulaProfileRejectsFutureCallsWithDiagnostic' -count=1` 通过。QuantLab-FE 的公式单测、应用 TypeScript 检查和 Vite 构建通过。
- 4.4 使用 Linux arm64 的独立测试二进制运行 `TestPostgres_TDXFixedSamplePerformance`。后端 cgroup 显示 `cpu.max=400000 100000`、`memory.max=4294967296`。完整采样、资源值和数据库取消证据见 performance-4.4.md。
- 两仓 `git diff --check` 通过。

## 后续

Coding 任务 1.1–4.5 已完成。下一阶段按双仓准入进入 Test，并记录真实供应商覆盖、通达信客户端对照及产品验收结果。


## Test 缺陷回退与复验

2026-12-14。回 Coding 修复三个真实输入缺陷，原 PRD 与 TD 的批准范围保持。

- `TestCompanyProviderContracts` 先复现 DaoShare 拒绝分红进度参数，随后复现请求范围外的异常披露记录阻挡同步。改用支持的除权日参数，本地筛选已实施 A 股记录，保留等价事件的最早已知实施公告日期。主营仅验证请求区间内的公告字段。真实分红重复入库和两只证券主营同步通过。
- `TestNameHistoryFetchesOnlyValidatedAnnouncementPages` 先复现相同证券、公告和生效日期的重复记录导致整页失败。合并同名且不冲突的事件。真实 34 行归并并发布 18 个事件。
- `TestFormulaProfileLongCrossAndCacheIsolation` 先复现通达信可执行的常量阈值在兼容 API 被拒绝。兼容目录、验证器和执行器同步支持数值广播。单测、包级回归、真实通达信与 DaoShare 同标的日线对照、两仓浏览器复验通过。

复验记录见 [两仓 Test 报告](./test-report.md)。
