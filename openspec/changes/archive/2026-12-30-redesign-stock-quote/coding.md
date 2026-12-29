# 个股行情开发记录

## 实现版本与范围

2026-12-29，依据 PRD v2、TD v1 和任务 v1。只在 isolation.json 所列两个第 1 代工作树开发，审批与证据放在规格主仓。共 21 项，需求关联见 tasks.md 各项及 design.md 末表。未改生产配置、依赖清单、数据库结构或用户原工作目录的应用代码。

| 仓库 | 基线 | 本地候选 | Git 树 |
| --- | --- | --- | --- |
| QuantLab | 6fc66de95d705173606399f49cf39a1001117cee | 22eb83b48411aaec0063a0fb164ec4375630e595 | 391effaa1150cf9101c20dcc5507ed0ca81d7931 |
| QuantLab-FE | 7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a | 4888121bdc5f539d472102101728e7c23f80a133 | d84c719e457968ec3c7c54fce3215520f559744e |

两份完整 candidate inspect 差异分别与从对应基线执行的 `git diff --full-index --binary` 一致。逐仓核对变更清单、业务入口、生成绑定、测试来源及提交。后端一个提交，前端实现、回归测试、视窗和提示修复四个提交，工作树干净，无合并提交，均未推送。构建缓存未纳入候选。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

### 1.1–1.5 名单定位与相邻切股 · AC-3.2
两个第 1 代隔离工作树按变更 inspect、workspace status、check --action coding 通过，scope 为 c0f81635c3675a7cda8e1f90372c2c314e947469df4dce95384094d1d0221bef。主仓 openspec validate redesign-stock-quote --strict 通过。下列为 Coding 阶段工作树测试，数据库由 SIDEBAR_TEST_DSN 指向本机专用 PostgreSQL，临时表随连接释放。日志未写凭据。
- **1.1** 在 QuantLab 运行 `go test ./app/market/infrastructure/postgres -run '^TestSidebarLocate$' -count=1 -v`。以乱序代码 24 行和 24 行干扰项、关键词 aB%_、锚点 000076 及 step=1 断言第 13 只。旧实现返回 total 0、24 行、首只 000098，预期 total 24、12 行、首只 000074。新增独立 Locate、Location 和 LocatedPage，复用原筛选、行读取和只读可重复读事务，按 id 排名，原命令通过。将位置计算收至 Locate.Resolve，测试由原 JSON 输入调整为类型化表驱动，增加移除、反向、首尾、单只、空、取消、并发插入。运行 `go test ./app/market/infrastructure/postgres -run '^TestSidebar' -count=1 -v` 4 项通过无跳过。并发用第二个会话创建临时表，其目录条目插入测试视图首位。第一个查询读到 2 只且目标第 2 位，下一次查询才读到 3 只且目标第 3 位。
- **1.2** `go test ./app/gateway/interfaces/handler -run ^TestSidebarLocateGateway$ -count=1 -v` 初次旧服务无定位返回 400，预期 503。market.proto 追加 locate=5、location=4，使用官方 protoc 33.2（本机安装缺 abseil，临时目录独立同版本）、protoc-gen-go 1.36.11 和 protoc-gen-go-grpc 1.6.2 重新生成，market_grpc.pb.go 内容不变。接通 mapper、应用服务及网关，抽出请求和响应校验，原命令通过。运行 `go test ./app/market/internal/server ./app/gateway/interfaces/handler -run '^TestSidebar' -count=1`、`go test ./app/market/tests -count=1`、`go vet ./app/market/{domain/security,application/market,infrastructure/postgres,interfaces/grpc,internal/logic,internal/server,tests} ./app/gateway/interfaces/handler` 均通过，覆盖第 13 位、无锚点时显式零和空数组、边界、非法方向、重复、混用、错页及旧页码、游标、行业、交易所请求。已 gofmt。
- **1.3** 在 QuantLab-FE 运行 `node --test scripts/stock-navigation.browser.mjs`，20/9 与 24/12 两组在未开抽屉时均找不到「下一只」，实际 0 期望 1。`node --test scripts/stock-location.test.mjs` 定位客户端结果为空。实现页、位置和请求分离，未测量只取 1 行，首次测量和移动中重排以目标代码步长 0 再定位。客户端拒绝旧响应、位置不一致和重复行。原两组通过，另测首尾、单只、筛掉、跳页、改高、旧服务、反向落前页末行及首次容量变化不多走一步。
- **1.4** 同一浏览器脚本的目录后退测试初次实测 q 为 null，预期「样例」。进入前用 replace 更新目录项，切股时保留日期、返回来源及批次并替换当前项。自选和公式按身份、批次及原顺序本地定位，订阅批次失效。复测通过。游客自选、实名自选和公式全测 B、A、C 顺序，原日期不变，零自动公共名单请求、零公式执行。另测移除、换号、过期、板块、资金及成交额入口。`node --test scripts/screen-return.browser.mjs` 原公式返回场景 9/9 通过。
- **1.5** 同一浏览器脚本初次 PageDown 后方向请求 0，预期 1。客户端测试先见详情请求 signal 为 undefined。为详情及旧行情查询传递取消信号，点击与按键共用操作，排除编辑、合成、修饰、重复、已处理及浮层事件，定位锁与行情加载独立。复测通过。重试前保留旧股，重复按键不重复定位。测试另使行情传输忽略 abort，等待 B 的真实迟到响应，确认 C 在加载、成功、空、失败时标题与行情均不被覆盖，4/4 通过。
**性能和联调**　`TestSidebarLocateDeepPages` 同一个有 id 索引的 5266 行临时表，每组 20 次，毫秒，取有序样本第 10、19 项。首、317、586 页和字面 aB%_ 第 2 页分别返回 9、9、1、9 条。旧页码中位数/P95 与新定位依次为 9.11/159.69 与 9.96/57.87，11.70/42.72 与 16.12/101.20，23.41/133.18 与 27.03/131.01，18.21/92.64 与 13.27/77.52。并行编译、容器和浏览器运行时延波动大，不能推断生产时延。深页 P95 偏高，另用同结构临时表 `EXPLAIN (ANALYZE, BUFFERS)` 复核 SQL，原全表计数 Seq Scan 5266 行 0.685 ms，定位按 id 索引扫描 5266 行再 WindowAgg 及聚合 3.269 ms，共用取页索引扫描 2853 行返回 9 条 0.432 ms，关键词过滤两者都剔除 5246 行。原始日志 /private/tmp/qlq-dbreg.log、/private/tmp/qlq-nav-plan.log。
在后端以 `python3 openspec/changes/archive/2026-12-15-paginate-stock-sidebar/integration/run.py "$PWD" "$PWD/../QuantLab-FE"` 同等绝对路径复用历史测试 overlay，真实浏览器访问本机网关、Market gRPC 和临时库，其他行情固定夹具。原第 317 页、586 页、9/9/2 搜索及旧游标通过，新增关键词「银行」下 600019→600018→600017→600018，每次仅 1 个 HTTP、1 个 RPC、2 条 SQL。未修改历史脚本。见 /private/tmp/qlq-nav-live.log。

**重构回归补记**　公共筛选变更清除已失效位置，手动页总数变化时重验成员但保留浏览页，本地名单按原页首重排。补测游客在详情手动选自选再登录，原先界面显示「全部股票」，期望「自选」。将临时视图与进入来源分开写入历史项，重新登录保留范围、禁用失效位置并提示重选。`node --test --test-name-pattern 'manual watchlist' scripts/stock-navigation.browser.mjs` 通过。原侧栏测试按新契约改用定位夹具，将原 8、9 行场景显式定高，底部核对 8 px，检查浏览器后退恢复目录，慢响应夹具保留服务端实际送达。公式返回脚本增加真实批次从 A 上、下、下再后退，核对原三行顺序和一次初始执行，零额外执行及零公共名单定位。原首轮 Vite 冷启动超出 4.5 s，调整页面首次加载等待至 20 s。合并运行时旧用例在地址变化后提前读取上一帧，改为等待标题中的目标代码后检查当帧高亮，`node --test scripts/screen-return.browser.mjs` 独立复测 10/10 通过。前端改动文件 ESLint、`node_modules/.bin/tsc --noEmit --pretty false`、`node --test scripts/stock-{location,sidebar}.test.mjs` 6/6 通过。见 /private/tmp/qlq-nav-screen3.log 与 /private/tmp/qlq-nav-check2.log。

**最终名单回归**　`node --test scripts/stock-navigation.browser.mjs` 16 项、`node --test scripts/stock-sidebar.browser.mjs` 12 项通过。第二行出现和四图排版均为异步，原断言会读到上一帧。改为分别等对应行、图面行高和标题位置对齐，再验证原功能和底部可达。下文命令和数值均来自编码工作树，导出目录复测另见测试报告。

### 后端行情序列及分时 · AC-3.4、3.5、3.6

2026-12-29 于 QuantLab 第 1 代隔离工作树执行。以下 QUOTE_TEST_DB 和 QUOTE_PERF_DB 分别代指 127.0.0.1 的临时 PostgreSQL 数据库 quote_test 和 quote_perf，省略本机连接凭据。前期最小夹具已换成项目 postgres.EnsureSchema，最终回归使用新的 quote_perf 库。测试行情均为合成数据，未使用真实供应商密钥或请求。对应 D4、D6、I2、I3。

#### 2.1 · 访问同一发布快照

- Red　`QUOTE_SERIES_TEST_DSN="$QUOTE_TEST_DB" go test ./app/market/infrastructure/postgres/market_ingest -count=1 -v -run '^TestStockPublication$'`。在 full 日行、因子后发布另一股的 partial 撤销，旧 DailyObservations 返回 close=10、factor=0，期望 10 和 2。只将读取入口换成个股快照，对旧公用读取不作改动。
- Green　`QUOTE_SERIES_TEST_DSN="$QUOTE_TEST_DB" go test ./app/market/infrastructure/postgres/market_ingest -count=1 -v -run '^TestStockPublication'` 通过。REPEATABLE READ 中取完整证券码、版本和可见上限，按原有索引批量取该证券的 full 或命中 partial，撤销和空 full 不穿透，量额换算一次。
- 回归　下方联合命令通过。验证同股局部修订、其他股撤销、旧 daily_price 残留、成批覆盖中断、非正、冲突及缺失因子、未来日和修订、上海 19 点及显式截止。

#### 2.2 · 先调价再聚合

- Red　`go test ./app/market/infrastructure/adjustment -count=1 -run '^TestFixedAnchor$'`。原 FactorAdjuster.Apply 按历史页末条取基准，旧页返回开高低收 9/12/8/10，期望以首屏基准 2 得到 4.5/6/4/5。
- Green　`go test ./app/market/infrastructure/adjustment ./app/market/infrastructure/postgres/market_ingest ./app/market/tests -count=1 -run 'FixedAnchor|StockBars|Adjust|RawBars|RejectNonFinite' -v`。提取 ApplyWithAnchor，旧调用仍按最后一条取基准。新增日周月纯计算和同口径前收。定向计算断言均通过，此轮另匹配的 TestResearchCalendarAndAdjustedReturns 未配库跳过，已在联合回归中指定独立库重跑通过。
- 回归　10/6 和因子 1/2 的三种 MA2 为 8、5.5、11。前复权周高 7。跨月短周 OHLC 10/14/9/13、量额 5 和 56，两根月柱。缺失量额、前收、未完成或未知期末、原价涨跌和旧调用均验证。

#### 2.3 · 整期续页及版本检查

- Red　`go test ./app/gateway/interfaces/handler -count=1 -run '^TestStockSeriesHTTP$'`，旧入口返回 `series status=404, method=, body=404 page not found`，要求 200 并调用 StockSeries。
- Green　`QUOTE_SERIES_TEST_DSN="$QUOTE_TEST_DB" GIN_MODE=release go test ./app/market/infrastructure/postgres/market_ingest ./app/gateway/interfaces/handler ./app/market/internal/server -count=1 -run '^TestStockSeries' -v` 通过。新增完整期窗口，补页重验基准、版本、上限，前收取上一有效周期末日。RPC 校验枚举、日期、页尺寸和成组参数。网关只映射本接口的白名单错误。
- 回归　联合命令通过。含 19 点前后补页、旧版本 409、缺前收因子和数据缺口 422、无可用柱空值、错误交易所和旧版缺 RPC。History、ETF、ChartContext 网关请求及原查询版本回归。长历史逐柱检查 60 根×两页实际交易日数和成交量。修正仅余少数根周线时仍扫描一整年批次的问题，首屏周线发布行读取从 1046 降到 614，补页从 1064 降到 640。

#### 3.1 · 五个市场交易日

- Red　`GIN_MODE=release go test ./app/gateway/interfaces/handler -count=1 -run '^TestIntradaySessionsHTTP$'`，旧入口返回 `sessions status=404 method= body=404 page not found`。
- Green　`QUOTE_SERIES_TEST_DSN="$QUOTE_TEST_DB" GIN_MODE=release go test ./app/market/infrastructure/postgres/market_ingest ./app/gateway/interfaces/handler ./app/market/internal/server -count=1 -run '^Test(Intraday|ParseMinutes|StockSeries)' -v` 通过。按上海时钟与完整市场日历回溯，09:30 起纳入开市当日。以可见 suspend_d、复牌、成交和撤销证据识别整日停牌。结束只读事务后才在日历不足时通过同源客户端补查一次最近 31 个自然日。
- 回归　联合命令通过。周三休市返回 21、22、24、25、28，提前一秒回溯至 18 日。缺凭据、缺日、非法状态、重复、缓存冲突均不猜日期。第一次冲突不缓存，同键并发三次和再取一次共新增一笔有效日历请求，零分钟预取。

#### 3.2 · 区分限流与额度

- Red　`GIN_MODE=release go test ./app/gateway/interfaces/handler -count=1 -run '^TestIntradayFailuresHTTP$'`。两类 429 均仅返回业务码 20004 和 message，断言所需 CHART_RATE_LIMITED 与 CHART_BUDGET_EXHAUSTED 均缺失。
- Green　`QUOTE_SERIES_TEST_DSN="$QUOTE_TEST_DB" GIN_MODE=release go test ./app/market/infrastructure/postgres/market_ingest ./app/gateway/interfaces/handler ./app/market/internal/server -count=1 -run '^Test(Intraday|ParseMinutes|StockSeries|StockPublication|StockBars)' -v` 通过。市场域 ErrorInfo 经对应入口和状态白名单转换。最小保留 Tushare 客户端网络超时的 context.DeadlineExceeded，同时保留 ErrProviderUnavailable 且隐藏请求 URL。
- 回归　原 40301、403、504、503、旧 429、外域及未知原因、公式调用身份和单日空数组均检查。临时库 reserveBudget 从 199 开始，同股裸码和全码两次调用仅发出一次模拟请求，下一日额度耗尽未发请求。

#### 联合回归和实测

```sh
/private/tmp/qlq-protoc-33/bin/protoc -I . -I /private/tmp/qlq-protoc-33/include --go_out=. --go_opt=module=github.com/agoXQ/QuantLab --go-grpc_out=. --go-grpc_opt=module=github.com/agoXQ/QuantLab api/market/v1/dashboard.proto
QUOTE_SERIES_TEST_DSN="$QUOTE_PERF_DB" MARKET_INGEST_TEST_DSN="$QUOTE_PERF_DB" GIN_MODE=release go test ./app/market/infrastructure/postgres/market_ingest ./app/gateway/interfaces/handler ./app/market/internal/server ./app/market/infrastructure/adjustment ./app/market/infrastructure/provider/tushare ./app/market/tests -count=1 -run '^Test(Intraday|ParseMinutes|StockSeries|StockPublication|StockBars|FixedAnchor|ForwardAdjustment|PostAdjustment|HTTP_GetBarsApplyAdjustment|Service_GetBarsAppliesAdjustment|ParseAdjustment|RawBars|RejectNonFinite|ResearchCalendarAndAdjustedReturns|ChartRevision|FormulaCaller|AccountFormulaRoutes|SaveSignalsChecks)' -v
go test ./app/market/infrastructure/provider/tushare -count=1 -v && go vet ./app/market/infrastructure/postgres/market_ingest ./app/gateway/interfaces/handler ./app/market/internal/server ./app/market/infrastructure/adjustment ./app/market/infrastructure/provider/tushare ./app/market/tests && git diff --check
```

生成工具 protoc 33.2，与原绑定版本一致。联合回归 31 项顶层用例通过。筛选条件未覆盖 provider/tushare 包，随后单独执行该包全部 8 项顶层测试通过。go vet 和 git diff --check 均退出 0。未作产品验收或生产操作。

长历史诊断使用 TestStockSeriesLongWindow，临时 PostgreSQL 库 2004-01-01 至 2014-12-17 单股合成行情，每类每页取 60 根，5 个样本，P95 为最大样本。记录仓储调用耗时毫秒，含查询、聚合与响应编码，不含页面首绘和网络。读取量为 pg_stat_user_tables 对 daily_revision_row 的 seq_tup_read 与 idx_tup_fetch 增量除以 5。首屏指没有分页参数的调用，未清空 PostgreSQL 缓存。

| 类型 | 首屏 P50 / P95 | 续页 P50 / P95 | 首屏 / 续页平均读取行 |
| --- | --- | --- | --- |
| 旧 History | 32.87 / 162.84 | 13.58 / 33.90 | 0 / 0 |
| 前复权日 | 29.37 / 41.62 | 42.15 / 74.98 | 130 / 150 |
| 前复权周 | 66.93 / 164.13 | 77.42 / 115.47 | 614 / 640 |
| 前复权月 | 163.95 / 196.02 | 180.59 / 256.95 | 2616 / 2636 |

真实供应商分钟标记、量额和历史可见率需另用授权样本核对。以上为编码阶段离线验证，不推断生产延迟或覆盖率。

### 行情数据、指标及分时
前端隔离工作树第 1 代，7e7b1b1，已核对 inspect、workspace status、check --action coding，allowed=true。计划以 AC-3.4、AC-3.5 检查 2.4 的整期翻页、日期定位和过期响应，AC-3.6 检查 3.3、3.4 的缺口分段和队列，AC-3.3 检查 4.1、4.2 的参数计算与保存。

- **2.4**　旧页面运行 `node scripts/stock-data.browser.mjs`，断言「2.4 切换周 K」失败，实际仅 20、60、120 日。拆分 `useStockQuote` 和 `stockSeries`，保留原价日首屏双来源，其他八种组合调用 I2，独立校对版本、归属、基准和日期，按整期键合并。以按钮可访问名定位正式布局，重跑同脚本检查初始不复权日 K、九种标签与收盘、未完结、422 留图及重试通过。`node --test scripts/stock-series.test.mjs` 2/2，覆盖跨年短周、上海 19 点、日期窗口、等值边界去重及异版等冲突。
- **3.3**　同一浏览器脚本在旧页面输入 09:30、09:32 两笔，断言缺 09:31 后均价不可用，实际仍报 10.09。改为按上海交易时段给五天分槽，报价、量和分日均价共用实际分钟，休市和缺口另起一段，按服务端时刻过滤未来点。`node --test scripts/stock-minutes.test.mjs` 2/2，覆盖 100/1000 后次日 10/120、午休不断累计、缺昨收、零量、空日、拒绝非法分钟、盘中截断。浏览器同脚本验证 360 px 首尾日期、断线和读数。
- **3.4**　旧版同一浏览器脚本断言「3.4 按需请求五日」失败，仅有查看分时。I3 先取交易日，再按倒序逐日读分钟，跳过确认停牌，按身份、代码、日期缓存，请求取消和迟到保护独立于 K 线。浏览器重跑检查只看 K 零分钟请求、前复权切单日再五日、共享缓存、超时后仅读失败日、返回原 K、日历缺失、403、两类和旧版 429、聚焦不自动重试均通过。
- **4.1**　`node --test scripts/stock-main.test.mjs` 两项断言失败，旧曲线固定为 MA 5/10/20/60、EMA 12/26，期望 MA 5/13/34、EMA 8/21。复用公式，单独创建行情参数定义，同一组结果供图线、名称和选点，原训练定义不动。改用新工厂后两项通过，核对顺序和颜色、12→13 周样本、MA2 8/5.5/11、EMA 初值、BOLL 样本标准差和无指标。`node --test scripts/stock-main.test.mjs scripts/chart.test.mjs` 14/14。
- **4.2**　旧页面同一浏览器脚本断言「4.2 可修改主图参数」失败。加入独立草稿、按字段校验、单次应用和 `ql.stock.main.v1` 存储。`node --test scripts/stock-preferences.test.mjs` 3/3，逐项校验设计表全部边界、坏选择和单项损坏。浏览器同脚本验证非法草稿留存不写、修改 MA/EMA/BOLL、刷新、取消、单项复原、存储拒绝仅本页和无指标。初轮 4 个浏览器用例均通过，模拟 HTTP 服务，非真实供应商数据。


#### 最终回归与补充断言

- 补充 2.4 缓存测试。回看已取的前复权周 K 时请求计数断言初次为 2，期望为 1。按身份、证券、显式日期、可发布上限、周期和价格口径区分首屏缓存，手动刷新绕过缓存。422 案例改为首次进入此前未成功缓存的前复权月 K，校验九种组合、八个不同 I2 查询和一次显式重试。延迟原价日线→后复权月 K、换股 403 清空原图、版本 123→124 拒绝追加、重试回传完全相同的 before、version、effective_to、anchor_date 与 to，均通过。
- 补充 3.3 午休边界。以 09:31 开始的样本漏 11:30，断言 13:01 均价不可用，曾误得 12。分开识别 09:30 和 09:31 起始的样本，修复后通过。360 px 浏览器实测选择前日 09:30、停牌日、末日 09:31 缺口、末日 09:30 的价格与均价，并用方向键和 Home 复核。3.4 另测前复权点选历史柱→单日→回日 K 锁定同一天→五日用页面上限→加载中换股，旧股后续队列为零，新股只取 4 个非停牌日。
- 工作树重跑 `node --test scripts/stock-{main,minutes,preferences,series}.test.mjs scripts/chart.test.mjs` 22/22，`node scripts/stock-data.browser.mjs` Chromium 7/7，均无跳过。后者以 Vite 加载实际组件，行情数据由路由夹具提供。只用于开发回归，尚未核验外部分钟样本的交易所时段标记、量额单位或生产数据覆盖。

- 最终 `node_modules/.bin/eslint src/hooks/{stockSeries,stockMinutes,useStockQuote,useStockIntraday}.ts src/indicators/{stockIndicators,stockMainPreferences}.ts src/components/{StockMainEditor,StockIntradayDialog}.tsx src/api/marketDashboard.ts scripts/stock-{data.browser,main.test,minutes.test,preferences.test,series.test}.mjs` 与 `node_modules/.bin/tsc --noEmit --pretty false` 连续运行退出 0，所改已跟踪文件 `git diff --check` 无输出。

#### 工作树性能脚本

`node /private/tmp/qlq-browser-perf.mjs /Users/agoxq/.codex/worktrees/ql-quote-1229/QuantLab-FE /private/tmp/qlq-browser-perf-worktree.json` 通过。初次脚本尝试 runner 加载项目配置时遇到 __dirname 与 ESM 不兼容，改为使用目标目录的 Vite、React 插件和源码别名，Vite 缓存另放临时目录。Chromium 149.0.7827.55、1366×768、Vite 7.3.5、Playwright 1.61.0，排除预热后 5 个独立浏览器上下文，每组原价日和前复权日周月各 300 根，校对最终 MA250 值与请求数。首图和首次补页均从 XHR 发出到图表数据就绪后的第二动画帧，MA250 从首请求到最新值通过校验的帧。结果 JSON 包含每组原始记录和最近秩 p50/p95。仅前端模拟服务开发回归，数据库修订扫描及供应商耗时另测。

- 旧版原价日 K 对照。绑定 FE 工作树只读执行 `git archive --format=tar 7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a -- src index.html package.json package-lock.json tsconfig.json public/QuantLab_logo.jpg`，提取到 /private/tmp/qlq-legacy-fe-0yQrWi，以 git ls-tree 与 git hash-object 逐件比对 174 个提交文件一致。锁文件 SHA-256 5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c。npm ci --offline --ignore-scripts --no-fund --no-audit 安装 290 个包，`node /private/tmp/qlq-browser-perf.mjs /private/tmp/qlq-legacy-fe-0yQrWi /private/tmp/qlq-browser-perf-legacy.json --legacy` 退出 0。n=5，毫秒 p50/p95 首图 113.7/117.3，追加 68.4/92.9，首屏 HTTP 15.1/24.5，追加 HTTP 22.2/39.8，导航至首图 784.1/834.8。旧版默认 MA，平移触发追加，不支持 MA250。

### 个股看盘布局及适配

在隔离前端工作树使用 `node scripts/quote-workspace.browser.mjs`。补充脚本迭代前先在基线运行六项，均到达业务断言并失败。浏览器经 Vite 加载实际页面和 Lightweight Charts，路由层模拟 600693 的行情，测试注入只暴露图表 API，配合 DOM 获取净高、时间轴和选点。修复后合并复测 8 个场景。另用 `node scripts/chart.browser.mjs` 验证训练图、日频上下文与旧布局的七档宽度。

| 任务及 AC | Red 行为 | Green 最小实现 | 重构与回归 |
| --- | --- | --- | --- |
| 2.5 · AC-3.4 | 选三图后周 K 按钮为 0，期望 1。追加版本冲突测试，在一次 409 后短时间内共有 4 次 History，期望 1 次 | ChartWorkspace 让 VOL 和 MACD 共用当前柱，保留日频槽但不请求，日频外部值校对日期、版本和原始收盘。useChartContext 在冲突时仅提供手动刷新 | 三图由日转周转月，量柱合计、MACD 从可计算变为不足、市场温度标「仅日 K」，外部查询零增加，前收缺失不回填，切日恢复。409 改由用户触发，只有点击后才多一次 History |
| 5.1 · AC-3.1、3.7 | 登录 656×665 主图约 153.72、量柱 62.70，轴底 779.67 越过导航顶 616 | 个股容器单独量外壳与可用区，quotePlot 按轴、分隔线、图例和价格边距分配图高，名单按完整行计 | 修正四副图回一张时旧画布撑高，最小高度移到父层。等待真实重排及异步分页后量测，两种外壳八档均通过，1→0→4→1 保证末图可达，轴完整，双栏上下边差≤1 px。1366 宽下 768、900、1080 高时游客分别 9、12、16 行，登录分别 10、12、16 行 |
| 5.2 · AC-3.1 | 紧凑看板高度小于 84 的断言失败 | 选点、图例与短标签八项共用当前柱。按面板宽度分列显示，展开保留原日频明细 | 历史轻点锁定，展开为 24 项再收起，日期和读数未丢失。周月明细有适用提示，缺前收显示「—」 |
| 5.3 · AC-3.1、3.7 | 收窄后「更多」和预测同显断言失败 | StockQuoteHeader 分开测名单容器和业务区域，按实测余量优先保留预测。触发器经 portal 移至底部菜单，窄屏在指标库保留副图数量控制 | 656 宽现在可直达三项，改在可触发部分收纳的 520 宽验证同一要求。宽屏收栏变宽，360、390 底部菜单保留三项，取消后焦点回「更多」。无需先展开名单切股 |
| 5.4 · AC-3.7 | 「放大」按钮为 0。后续从分隔处上滑，滚动量仍是 0，主图从 236 被压至 30 | 个股独立缩放控制，保留可视跨度及选中日，禁用个股分隔线拖拽调高，允许纵向滚动 | 触控前复权周 K、MA13、VOL 锁定后横竖屏及桌面收放，范围偏移小于一柱，口径、参数、标的日期和读数未变。CDP 触摸横移只改时间，纵滑移动 235 px 到第四副图，主图仍为 236。回到最新不越界 |
| 5.5 · AC-3.7 | 找不到「下一只」，期望 1 | 统一提交后的股票与三个原入口参数，弹层宿主稳定，保留原自选、预测与选股处理 | 游客 390 与 1366 从 600693 切 600694，公式链接带新代码与最近交易日，形态请求带新代码与指定日，预测标题显示新名称与代码。开菜单零业务调用。另回归公式返回和自选 |


前端工作树 `node_modules/.bin/tsc --noEmit --pretty false`、改动文件 ESLint、`node --test scripts/stock-*.test.mjs scripts/chart.test.mjs scripts/screen-navigation.test.mjs scripts/pattern.test.mjs` 37 项通过，`node scripts/quote-layout.browser.mjs` 的 320、360、390、656、768、1280 宽度与八项断言通过。两仓 `git diff --check` 通过。服务冷启超时、未配库、尚未整合时的导入错误和样式文件末尾额外空行均单独处理，不计入预期失败。测试按实际执行的最终分组报告，重复运行不累计。

### I2、I3 跨仓接口联调 · 2026-12-29

在 QuantLab、QuantLab-FE 各自第 1 代隔离工作树核对 inspect、coding 准入后只读现有实现。使用独立的本地 PostgreSQL 测试库 quote_contract_1229，未接触列表测试库与生产环境。临时检验工具在 `/private/tmp/qlq-i23-contract`。Go overlay 引入专用测试和注册桥接，源文件未改。前端 esbuild 内存构建仅为原有私有函数增加测试出口，使用实际 apiClient 拦截器、marketDashboardApi、readSeries、parseSeries、failure、validateCalendar、mapMinutes 和 useStockIntraday 中的 reason。Node 经本机 TCP HTTP 访问 Gin 公开行情路由，再经 TCP gRPC 到真实 DashboardServer 和测试库。供应商 transport 使用内存替身，测试账户预算走真实 reserveBudget。未渲染整页或请求真实供应商。

```sh
node /private/tmp/qlq-i23-contract/build.cjs
QLQ_ADMIN_DSN="$LOCAL_CONTRACT_ADMIN" QLQ_NODE_PROBE=/private/tmp/qlq-i23-contract/probe.cjs GIN_MODE=release go test -overlay=/private/tmp/qlq-i23-contract/overlay.json ./app/gateway/interfaces/handler -count=1 -v -run '^TestRealQuoteHTTP$'
```

LOCAL_CONTRACT_ADMIN 指本机临时数据库实例的 postgres 连接，省略凭据。TestRealQuoteHTTP 两轮分别 22.91 秒和 9.55 秒通过。复跑日志 `/private/tmp/qlq-i23-contract/run.log` 共 32 个实际 HTTP 请求，脚本输出 FE QUOTE CONTRACT PASS。首次搭建临时覆盖包时路径无对应物理目录，Go vet 无法进入，已在现有 interfaces 目录下使用虚拟文件路径修正，未计为产品失败。

- 前端发送 32 次实际 HTTP 请求。I2 新增八种周期与口径各发首屏与续页，首屏 60 根，日、周合并后各 120 根，月合并后 75 根。均为版本字符串 "3231"，截至日和基准日同为 2024-03-11。原价、前后复权、空量额、未完成周月、跨除权周高 7、停牌和休市不补柱、前收与无重复柱断言通过。另验证周末空序列及空基准。
- 旧版本 409 + SERIES_CHANGED 被原前端翻译为重载提示。422 + FACTOR_UNAVAILABLE 和 SERIES_GAP 都按响应中的 2024-03-11 展示故障日期。503 + CALENDAR_UNAVAILABLE 识别为交易日历不可用并允许重试。错误均有请求标识，未泄露替身上游正文。
- 五日校验通过，返回 3 月 4、5、7、8、11 日，5 日确认全日停牌，6 日休市。完整代码 600693.SH，服务端时钟带 +08:00。单日分钟原始数据映射验证 8 日量额 100/1000、11 日首笔 10/120，均价分别为 10 和 12。缺昨收时无涨跌，午后缺口分段，重复请求同股同日命中缓存。
- 403、两种 429、504、503、404 和空数组依次核对权限不足、临时限流、额度耗尽、请求超时、加载失败、无资料与无数据，包含是否停止和是否允许重试。供应商替身累计收到 8 次调用，其中 1 次日历与 7 次分钟，预算耗尽后未发出额外请求。

上述为编码阶段接口联调，未代替产品测试、真实分钟单位和覆盖度验证。

### 2.5 复验 · D5

前端初版 0a673dd 导出运行 1 的 `node scripts/chart-status.browser.mjs` 在第 81 行等待自动请求 History 超时。对照 D5 和不连续请求的红灯证据，修订该旧测试，给合法零值夹具补原收盘。新断言在 409 后要求提示与零次自动重载，点击一次恰好增加一次 History，请求返回后确认零值、无数据及权限状态互异。开发工作树 ESLint、上述脚本和 `node --test --test-name-pattern=conflict scripts/quote-workspace.browser.mjs` 通过，无产品改动。前端新候选 2311336 单独复验。

### 2.4、5.4 复验 · 初始视窗

独立键盘及鼠标联调暴露首屏受每根默认 7 px 间距影响。在工作树 `node --test --test-name-pattern='initial and reset' scripts/quote-workspace.browser.mjs` 首次实测宽 1366 的逻辑范围 115.57 至 238，预期跨度约 59（含首尾约 60 根）。副图安装时不再把上一帧范围写回个股图，保留蜡烛图已设定的初始、恢复或补页范围。训练与复盘行为不改。改用 `--test-name-pattern='initial and reset|5.4'` 3 项通过，覆盖两端首屏、放大和复位、触摸纵滚、横拖及旋转。两份变更文件 ESLint、git diff --check、`node scripts/stock-data.browser.mjs` 7 项通过。

### 5.1、5.2 复验 · 历史不足提示

e47a011 运行 3 的 `node scripts/stock-sidebar.browser.mjs` 在四图滚动到底断言失败。另记录滚动位置 284、内容高度 965 和 985，2026-12-14 变为 11-20，MA60 缺值新增的行高 20 使底部移出视野 15 px。在原用例明确定位历史柱并等两帧，`node --test --test-name-pattern='equal desktop' scripts/stock-sidebar.browser.mjs` 复现后，仅把不足提示和按需加载移入主图图例。原底部断言及新增 MA60 — 条件复测通过。改动文件 ESLint、git diff --check，以及 quote-workspace 的 2.5、5.4 和初始复位五项均通过。

## 2026-12-29 第二代基线整合

| 仓库 | 新基线 | 本地候选 | Git 树 |
| --- | --- | --- | --- |
| QuantLab | aa036e76fca6d45c96132a775e932aebd0a2df6d | 9d50e16c079cb68c9740c16cfba04108dd706d8f | eccfe2566180cd97b2f71312783803d4bae3b7f2 |
| QuantLab-FE | 887c01c172367b43256f29e4f1cdbd106b032ba6 | f7c4a245d678dac4980af7924fdfae338febda6d | 02866ea753115d9b21258795ce5eaf1fd75c4dbf |

两仓在新绑定目录通过 coding 检查。原 21 项预期和失败断言仍适用，范围未增减。按 git cherry 确认未合入后在各自新分支执行 git cherry-pick -x，仅迁入上表第一代后端一个和前端四个任务提交。后端 dashboard.proto 两组新增请求在同一文件末尾冲突，保留 DashboardFundRankingsRequest、StockSeriesRequest、IntradaySessionsRequest 和各自 RPC。使用本文件第 3 节原命令从合并后的协议再生成两个 Go 文件，解决生成文件冲突。网关和前端 API 自动合并，各自核对资金榜与个股逻辑。git range-diff、逐文件补丁比对、完整 candidate inspect 和 git diff --check 均已复核。两棵树无未提交改动。独立回归结果另见测试报告。

### 第三代迁移复查

2026-12-29，需求、技术方案、契约及 21 个任务未变，原逐项 TDD 证据保留。先用 git cherry 核实没有已等价提交。新树按顺序 git cherry-pick -x。后端 9d50e16c079cb68c9740c16cfba04108dd706d8f → cc63a9fc446f4af03e186c57512642f207a8da0e。前端 0f2b88b、6d779e6、23840c5、f7c4a24 分别迁至 37bbba7d800eb20dd5e5e5a1e5bccadbfe92e5ce、753403f2189ca5ceb67f50b1ee2165db72bdf83b、cf45b9cbf4d42e4319214da12d5f48dd0d8d627f、178f07f96ea647edf7193d0dc87fe8195ea7504b。两仓 candidate inspect 全量差异与 git diff --binary --full-index 相同，git diff --check 通过。用 git range-diff 及逐文件补丁比较，后端全部相同，前端 35 个文件补丁相同。

共享 ChartWorkspace 在直接采用训练末尾控件时，组件渲染核对个股日 K 出现 2 组控件，预期 1 组。将单一控件交给个股看板，保留训练模式的折叠、快捷键与菜单署名，6 个模式渲染复查通过。TrainingKLineChart 合并 pane 配置，保留训练双图同步、查看和副图滚动。个股模式读取初始选中与日期、独立设置尺寸及最小间距，保留 23840c5 的视窗保护。两仓后续回归详见测试报告。

### 第四代基线迁移

2026-12-29，第三代验收和生产授权后核对，行情中心日期修复已上线。新工作树 git cherry 核实无等价提交后，按原序 cherry-pick -x。后端 cc63a9fc446f4af03e186c57512642f207a8da0e → 41287977803a758fad1d9b28837e0d93ef4be2c6。前端 37bbba7、753403f、cf45b9c、178f07f 分别迁至 694317296122ebc131d94664ebb224327dfe3c68、d735817816d99b30031493cd0a5cb1cd67a08452、3095bd4f8d64bf07d88da84286418a2e27211398、bef2999a20b5646ee35e5cf50785052e6db23e89。两个 candidate inspect 均与从各自最新 dev 开始的 git diff --binary --full-index 一致，两边 37 文件的补丁分别与第三代相同，仅提交来源信息变化，git diff --check 通过。见 [后端逐笔核对](evidence/r4/be-range.txt)及[前端逐笔核对](evidence/r4/fe-range.txt)。无新增行为或契约，保留原任务 TDD 证据。补验日期逻辑，结果见测试报告。

### 第四代发布演练夹具复核

2026-12-29，原资金榜发布脚本第 66 行要求默认资金页日期框为空。候选和刚上线 558b844 的独立 dist 都返回该页实际日期 2026-12-28，与旧断言冲突。对照已归档的[行情日期需求](../archive/2026-12-29-unify-market-dashboard-dates/prd.md)及其独立测试，实际日期符合生效的 AC-2.1。返回 Coding 检查后保留原脚本，新增 integration/web-dates.mjs 和 old-tab-dates.mjs。分别精确断言两个夹具的资金日为 28 日和 25 日，同时校验全景日不串、默认请求及地址不绑定日期，保留双榜翻页、旧标签、刷新和回切断言。仅更新规格主仓的测试夹具，业务候选、构建包、需求及任务均未改变。原失败与对照结果保留。
