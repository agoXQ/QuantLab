# 个股行情候选验证

## 环境与版本

2026-12-29，本机 macOS arm64，Go 1.25.0、PostgreSQL 16 临时容器、Node 26.9.0、npm 11.19.1、Vite 7.3.5、Playwright 1.61.0 和无头 Chromium 149.0.7827.55。浏览器按 CSS 像素和 100% 缩放测量，使用游客与模拟登录外壳、实际前端组件和合成数据。跨仓联调经本机 HTTP 与 gRPC，不调用外部供应商。

| 仓库 | 基线 | 本地候选 | Git 树 |
| --- | --- | --- | --- |
| QuantLab | 6fc66de95d705173606399f49cf39a1001117cee | 22eb83b48411aaec0063a0fb164ec4375630e595 | 391effaa1150cf9101c20dcc5507ed0ca81d7931 |
| QuantLab-FE | 7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a | 4888121bdc5f539d472102101728e7c23f80a133 | d84c719e457968ec3c7c54fce3215520f559744e |

两仓均第 1 代。OpenSpec 严格校验及两仓 test 检查通过。对应提交、树、来源摘要和导出路径按 isolation.json 校验，测试与构建互不复用。

| 仓库 | 测试运行 | 构建运行 | 锁文件的 SHA-256 |
| --- | --- | --- | --- |
| QuantLab | 1 | 2 | go.mod 为 a89e380ce25c63ab5051539c6039df1a0403e2b985849c52aee62924f77e8110，go.sum 为 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44 |
| QuantLab-FE | 5 | 6 | package-lock.json 为 5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c |

## AC、场景、命令、预期、实测、结论与证据

### 执行前据规格定义的断言

| 要求 | 独立预期及反例 |
| --- | --- |
| AC-3.1 | 600693 登录和游客，656×665 不滚动见主图≥230、成交量≥88，360×740、390×844、1366×768 ≥220、80，轴完整。历史柱八项和图例同日，缺值不取最新。 |
| AC-3.2 | 抽屉未开按 9→10→9、12→13→12，手动翻页不换股。私有 B/A/C 不重跑或扩到全市场。边界、过期、切号、输入、弹层及乱序响应不误跳。 |
| AC-3.3 | MA 5/13/34、EMA 8/21、BOLL 可应用与撤销，越界及重复不写入。MA13 在第 13 根开始出数。存储损坏可恢复，写拒绝保留本页。 |
| AC-3.4 | 按日、周、月合成自然周期，不同于缩放。跨月短周仅一根、月两根，缺量额不置零。整期续页不重复，末期明确，周月保留日频槽但不请求。 |
| AC-3.5 | 除权样本原/前/后 MA2 等于 8/5.5/11，先复权再合成周高 7。缺失因子与异版拒绝，迟到切换不能回写。 |
| AC-3.6 | 五个开市日连续，停牌占位。午休、断档无连线，次日首笔均价 12。仅看 K 线零分钟请求，遇 403 和两类 429 停止，返回恢复原图。 |
| AC-3.7 | 宽屏四入口直接可用，手机菜单关闭归焦，随高度增大图和名单都变高。前复权周 K 与 MA13 在旋转和收栏后保持，触屏分轴手势有效，切股后三个业务入口取新目标。 |

### 首屏量测

前两列读数为主图与成交量净高，扣除图例、边距、轴和分隔。轴底与可见下界是视口内纵坐标。默认一张副图，八项齐全，页面无水平溢出，两栏边界偏差不超过 1 px。行数按触控模拟环境实测，可随字号和指针类型变化。

| 视口 | 登录净高 | 轴底 / 下界 | 名单 | 游客净高 | 轴底 / 下界 | 名单 |
| --- | --- | --- | --- | --- | --- | --- |
| 656×665 | 232.75 / 92.00 | 611 / 616 | 抽屉 | 258.40 / 101.00 | 652 / 665 | 抽屉 |
| 360×740 | 233.70 / 87.22 | 682 / 691 | 抽屉 | 262.20 / 97.20 | 727 / 740 | 抽屉 |
| 390×844 | 307.80 / 113.18 | 786 / 795 | 抽屉 | 336.30 / 123.17 | 831 / 844 | 抽屉 |
| 1366×768 | 281.20 / 109.06 | 755 / 768 | 10 | 297.35 / 114.16 | 755 / 768 | 9 |
| 1366×900 | 375.25 / 142.05 | 887 / 900 | 12 | 391.40 / 147.13 | 887 / 900 | 12 |
| 1366×1080 | 503.50 / 187.04 | 1067 / 1080 | 16 | 519.65 / 192.11 | 1067 / 1080 | 16 |
| 1440×900 | 400.90 / 151.00 | 887 / 900 | 12 | 391.40 / 147.13 | 887 / 900 | 12 |
| 1920×1080 | 529.15 / 196.00 | 1067 / 1080 | 16 | 519.65 / 192.11 | 1067 / 1080 | 16 |

[标注窗口](evidence/quote-true-656-665.png) · [桌面 12 行](evidence/quote-true-1366-900.png) · [手机](evidence/quote-true-360-740.png) · [参数](evidence/main-editor.png) · [五日分时](evidence/five-day-390.png) · [手机菜单](evidence/actions-390.png)。截图行情均为测试数据，不代表真实价格。

### 逐项结果

场景名与任务的对应关系见 [设计的测试计划](design.md#测试计划及性能预算)。下表的通过仅指上述版本、本地夹具和浏览器环境。每个证据代号指向下节的命令与日志。

| 要求 | 场景实测 | 结论和证据 |
| --- | --- | --- |
| AC-3.1 | 标注尺寸及其余窄屏、桌面共 16 组见上表。登录 656 首屏的首轮开发测量为 153.72 / 62.70，现为 232.75 / 92.00。选历史柱后开高低收、昨收、振幅、量额和图例一起变化。缺值保留空态，展开读取详情，原入口可达。切换 1→0→4→1，四图能滚至最末一张。 | 通过，UI、NAV |
| AC-3.2 | 未开抽屉时 9↔10 与 12↔13 均能双向跨页，单独翻页保持原证券。自选和公式保持 B、A、C 顺序与原返回位置。首尾、单只、缺失、筛选、换账号、板块和排名入口、按键冲突、失败重试与迟到响应均有用例。银行筛选本地端到端验证 600019→600018→600017→600018，每次一步 1 HTTP、1 RPC、2 SQL，未扫描下载所有页面。 | 通过，BE、NAV、LIVE |
| AC-3.3 | MA 5/13/34、EMA 8/21、BOLL 参数更改、取消、复原及刷新正常。1–4 条非重复整数周期，BOLL 倍数精度及上下限的有效和无效输入均符合预期。坏配置按组降级，存储拒绝后本页可用。MA13 的 12 根周线无读数，第 13 根用周收盘计算。 | 通过，UI、DIST |
| AC-3.4 | 首图与复位约 60 根，缩放独立。跨月短周合成 10/14/9/13，量 5、额 56，月线两根。未结束周期、缺量额和边界去重通过。日、周首屏与续页合计各 120 根，月线共 75 根。VOL、MACD 随周期更新，日频专属副图保留位置且不取周月数据。 | 通过，BE、UI、LIVE |
| AC-3.5 | 原价和前后复权两日收盘分别为 10/6、5/6、10/12，MA2 为 8、5.5、11。先调日价再算周高得到 7。前后页基准一致。缺因子和异版拒绝合并。旧请求晚到不覆盖新选择，失败时同股留图，换股清旧图，可手动刷新。 | 通过，BE、UI、LIVE |
| AC-3.6 | 3 月 4、5、7、8、11 日中 5 日停牌占位，6 日休市跳过。均价隔日从 10 重新按首笔算得 12。完整五日样本 5×240 点、10 段，午休和隔夜均断开。缺口不补值，超时只重试失败日。403、临时限流、额度耗尽及空数据分开处理。仅看 K 线不请求分钟，切股中断、单日历史选点、五日截至日和返回原图均通过。 | 通过，BE、UI、LIVE、DIST |
| AC-3.7 | 宽屏四入口直接操作，左栏可收放。1366 登录下按高度显示 10、12、16 行。Enter 选股后 PageDown 仅前进一位。主副图同横坐标的日期与量一致，拖动、缩放再复位为 108–167。中宽逐步收纳，手机一触星标仅一次请求，选股收起抽屉。菜单取消归焦，三个入口沿用切换后的目标及适用日期。触屏锁定、横拖、纵滚、旋转与窗口重排后仍能查看所选柱及前复权周 K、MA13、VOL。 | 通过，UI、NAV、DIST |

### 执行与证据

- BE　[后端日志](evidence/qlq-candidate-server.log.txt)。先跑数据库和业务定向测试，再跑行情供应层、行情测试包和网关处理层。按顶层测试名去重有 117 个通过，go vet 通过。广域回归另有 4 个可选测试默认跳过，补验情况见末节。
- UI　[前端日志](evidence/qlq-candidate-v4ui.log.txt)。Node 37 项、个股工作区 9 项、图表状态脚本、数据交互 7 项、[补充键鼠与手机检查](integration/qlq-ac37-expected.md)通过。34 个变更文件 ESLint 退出为 0。
- NAV　[列表与图表日志](evidence/qlq-candidate-v4nav.log.txt)。侧栏 12 项、切股 16 项、选股返回 10 项、布局 6 档及图表 7 档均通过。100 次副图切换和 300 帧游标 P95 为 45.5 和 17.6 ms。
- LIVE　[接口和名单实测](evidence/qlq-candidate-v4live.log.txt)。通过测试用 Go overlay 及 esbuild 读取实际前端请求与错误映射，经过网关、行情 RPC 和临时 PostgreSQL。32 次本地 HTTP，覆盖新接口 8 种组合及 409、422 等，供应商替身共 8 次调用。另用浏览器走名单的 HTTP 和数据库链路。测试专用导出和桥接只在测试进程内使用。
- DIST　[打包版检查](evidence/qlq-candidate-readouts.log.txt)。读取本次构建 dist，浏览器仅允许本地模拟响应。先验证 K 线不取分钟及修改 MA，随后验证五日数量、顺序、断线、截至时间、窄屏横向溢出、返回 MA13 与三个菜单项。首次截图早于弹层动画结束，等动画完成再采集，复验通过。

测试与构建均取自 isolation.json 登记的不同目录。下列数据库变量由临时库提供，省略连接凭据。两份导出均无 .git，配置及依赖按各自锁文件使用。完整 ESLint 文件列表及构建命令见 gates.json。

```sh
# BE，运行 1
cd /private/tmp/qlq-redesign-be-22eb83b484-test-01
export SIDEBAR_TEST_DSN QUOTE_SERIES_TEST_DSN MARKET_INGEST_TEST_DSN GIN_MODE=release
go test -count=1 -v ./app/market/infrastructure/postgres ./app/market/infrastructure/postgres/market_ingest ./app/market/internal/server ./app/market/infrastructure/adjustment ./app/market/infrastructure/provider/tushare ./app/market/tests ./app/gateway/interfaces/handler -run '^Test(Sidebar|Intraday|ParseMinutes|StockSeries|StockPublication|StockBars|FixedAnchor|ForwardAdjustment|PostAdjustment|HTTP_GetBarsApplyAdjustment|Service_GetBarsAppliesAdjustment|ParseAdjustment|RawBars|RejectNonFinite|ResearchCalendarAndAdjustedReturns|ChartRevision|FormulaCaller|AccountFormulaRoutes|SaveSignalsChecks)'
go test -count=1 -v ./app/market/infrastructure/provider/tushare ./app/market/tests ./app/gateway/interfaces/handler
go vet ./app/market/... ./app/gateway/...

# UI 与 NAV，运行 5
cd /private/tmp/qlq-redesign-fe-4888121bdc-test-01
npm ci --offline --no-audit --no-fund
mkdir -p /private/tmp/qlq-shots-4888121
export SHOTS=/private/tmp/qlq-shots-4888121
node --test scripts/stock-*.test.mjs scripts/chart.test.mjs scripts/screen-navigation.test.mjs scripts/pattern.test.mjs
node scripts/quote-workspace.browser.mjs
node scripts/chart-status.browser.mjs
node scripts/stock-data.browser.mjs
node /private/tmp/qlq-ac37.mjs "$PWD"
node scripts/stock-sidebar.browser.mjs
node scripts/stock-navigation.browser.mjs
node scripts/screen-return.browser.mjs
node scripts/quote-layout.browser.mjs
node scripts/chart.browser.mjs

# LIVE，测试源文件留存于 integration，.txt 为原文件附加后缀
cd /private/tmp/qlq-redesign-be-22eb83b484-test-01
node /private/tmp/qlq-v4-live/build.cjs
export QLQ_ADMIN_DSN SIDEBAR_TEST_DSN
QLQ_NODE_PROBE=/private/tmp/qlq-v4-live/probe.cjs GIN_MODE=release go test -overlay=/private/tmp/qlq-v4-live/overlay.json ./app/gateway/interfaces/handler -count=1 -v -run '^TestRealQuoteHTTP$'
export PLAYWRIGHT_MODULE=/private/tmp/qlq-redesign-fe-4888121bdc-test-01/node_modules/playwright/index.mjs
python3 openspec/changes/archive/2026-12-15-paginate-stock-sidebar/integration/run.py "/private/tmp/qlq-redesign-be-22eb83b484-test-01" "/private/tmp/qlq-redesign-fe-4888121bdc-test-01"

# 浏览器性能与 DIST
cd /private/tmp/qlq-redesign-fe-4888121bdc-test-01
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/qlq-browser-perf.mjs "$PWD" /private/tmp/qlq-v4-idle-default.json --legacy
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/qlq-browser-perf.mjs "$PWD" /private/tmp/qlq-v4-idle-perf.json
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/quote-readouts.mjs "$PWD" /private/tmp/qlq-redesign-fe-4888121bdc-build-01 /private/tmp/qlq-shots-4888121
```

### 耗时复核

时间单位为毫秒，每格为中位数 / P95。长历史与浏览器各组均取 5 次，P95 为组内最大样本。未清空数据库缓存。分层时间不可相加推算线上体验。

**名单**　5266 行同一张表，每组 20 次。原分页与定位首、深、尾页及字面关键词分别返回 9、9、1、9 行。首页定位 P95 比同轮分页高，编码阶段复测未呈现相同方向。对照 [编码记录](coding.md) 的 SQL 计划，定位按 id 索引扫 5266 行并计数，仍有随名单长度增加的成本。浏览器每次仅收到目标页。

| 页码 | 原分页 | 定位 |
| --- | --- | --- |
| 1 | 59.77 / 217.31 | 48.26 / 451.27 |
| 317 | 31.67 / 123.13 | 28.89 / 88.60 |
| 586 | 16.13 / 40.16 | 16.05 / 59.14 |
| 2，字面 aB%_ | 14.94 / 171.12 | 17.82 / 110.62 |

**仓储**　同一合成历史，单次取 60 根。测试包含查询、周期聚合及编码。末列为每次从修订表所读的平均行数。长月线续页耗时及读取量最高。详见 BE 日志中的 TestStockSeriesLongWindow。

| 口径 | 首次 | 续页 | 首次 / 续页读取行 |
| --- | --- | --- | --- |
| 旧 history | 34.50 / 68.37 | 56.88 / 69.85 | 0 / 0 |
| 日 | 114.11 / 122.11 | 123.36 / 598.81 | 130 / 150 |
| 周 | 90.62 / 590.13 | 172.86 / 700.67 | 614 / 640 |
| 月 | 356.10 / 551.69 | 503.99 / 1068.97 | 2616 / 2636 |

**浏览器**　用 [同一测试脚本](integration/qlq-browser-perf.mjs) 测从数据请求到装入图表后两帧。HTTP 仅含浏览器本地路由和合成响应。MA250 一列计至最近位置显示正确均值，包含补页。原价日线从新页面开始，周月通过切换进入。

| 组别 | 首图 | 补页 | 首个 HTTP | MA250 |
| --- | --- | --- | --- | --- |
| 旧版默认日 K | 113.7 / 117.3 | 68.4 / 92.9 | 15.1 / 24.5 | — |
| 新版默认日 K，并行构建时 | 184.7 / 195.1 | 75.1 / 159.9 | 48.6 / 61.1 | — |
| 新版默认日 K，构建后 | 140.8 / 151 | 66 / 78.4 | 27 / 29.9 | — |
| MA250 原价日 K | 149.6 / 158.6 | 66 / 85.1 | 36.2 / 47.2 | 301.5 / 316.3 |
| MA250 前复权日 K | 66.2 / 74.6 | 51.6 / 56.1 | 8.2 / 11.5 | 349.9 / 385.6 |
| MA250 前复权周 K | 108.7 / 138.9 | 48.8 / 57.5 | 56 / 69.4 | 325.7 / 396.3 |
| MA250 前复权月 K | 42.5 / 44.6 | 34 / 48.5 | 13.8 / 15 | 259.4 / 310.1 |

[旧版](evidence/legacy-daily.json) · [并行时默认](evidence/qlq-v4-default.json) · [构建后默认](evidence/qlq-v4-idle-default.json) · [并行时长均线](evidence/qlq-v4-perf.json) · [构建后长均线](evidence/qlq-v4-idle-perf.json)。构建结束后默认首图中位耗时较旧版仍增加 27.1 ms，其中本地路由中位耗时增加 11.9 ms，补页中位耗时减少 2.4 ms。样本少且存在并行负载和缓存差异，不足以归因到某一代码路径。PRD 未设毫秒线，后续关注低端设备和长历史性能。

### 构建结果

- [服务构建](evidence/qlq-candidate-services.log.txt) 运行 2，目录 `/private/tmp/qlq-redesign-be-22eb83b484-build-01`。Go 本机编译成功，`dist/quote-services.tar.gz` 的 SHA-256 为 `c260120d6e51b496c87ada96d19f3a393a2a57abf126ca37c76e1d32ec090ca2`。
- [网页构建](evidence/qlq-candidate-v4web.log.txt) 运行 6，目录 `/private/tmp/qlq-redesign-fe-4888121bdc-build-01`。TypeScript、Vite、打包后的四项回归与归包成功，`quote-web.tar.gz` 的 SHA-256 为 `16295cd72cbcd31c128253b6f199d064452bab8ccc51fa0a556dce7a155b6ed1`。npm 报告三个依赖有未配置 allowScripts 的安装脚本，未改项目配置。
- 两个文件已重新校验摘要。均为本地验证制品，未推送或部署。后端二进制为 darwin/arm64。

```sh
# QuantLab 构建目录
go version
shasum -a 256 go.mod go.sum
mkdir -p dist
go build -o dist/market ./app/market
go build -o dist/gateway ./app/gateway
tar -czf dist/quote-services.tar.gz -C dist market gateway
shasum -a 256 dist/market dist/gateway dist/quote-services.tar.gz
# QuantLab-FE 构建目录
node -v
npm -v
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
npm run build
tar -czf quote-web.tar.gz -C dist .
shasum -a 256 quote-web.tar.gz
```

## 遗留风险及复验

1. 前端运行 1 的 [旧冲突断言](evidence/first-conflict.log.txt) 要求自动重载。按 D5 修订为遇到异版仅显式刷新，合法零值补齐原收盘，UI 通过。宽屏额外检查捕获约 123 根的初始视窗，[修复前](evidence/initial-range-red.log.txt) 与 [修复后](evidence/initial-range-green.log.txt) 均留存。运行 3 的 [四图末端](evidence/qlq-candidate-navigation.log.txt) 和 [指针复现](evidence/qlq-footer-red.log.txt) 定位到 MA60 缺值提示临时撑高 20 px。[滚动诊断](evidence/qlq-candidate-scroll.log.txt) 中可见 965→985 px 的高度变化。修正后原用例与本次完整 UI、NAV 均通过。此前运行不计为验收版本。
2. [额外 HTTP 检查](evidence/qlq-exported-http-evidence.md) 中 [TestForwardHTTP](evidence/forward-http.log.txt) 补验通过。旧资金流接口在 840 万行数据夹具的 [首轮](evidence/qlq-chart-http-22eb83.log.txt) 和 [再试](evidence/qlq-chart-http-22eb83-repeat.log.txt) 均于 688017 超过 2 秒，返回 504。[基线](evidence/qlq-chart-http-6fc66de.log.txt) 30 次通过。未改 SQL、索引、阈值或数据的候选 [复测一](evidence/qlq-chart-http-22eb83-postbase.log.txt)、[复测二](evidence/qlq-chart-http-22eb83-postbase2.log.txt) 各 30 次均为 HTTP 200、每次 240 行，最慢 1.158 秒和 0.716 秒。该路径本次未改动。[执行计划](evidence/qlq-chart-plan-22eb83.log.txt) 中既有行业成分索引扫描占用约 89% 时间。没有复原冷缓存，首次请求稳定性仍待确认。
3. TestPatternHTTPFixture、TestBreadthBrowser 需额外形态或广度服务及专用数据，在这次回归中未运行，未计为通过。三个业务入口的目标和传参已验证，未执行真实选股、预测或账户写入。没有接入正式供应商核实修订可见率、复权因子、日历、分钟覆盖和量额单位。移动端采用 Chromium 触控与尺寸模拟，真机安全区、系统字号、浏览器地址栏变化仍待实测。
4. 七项需求的本地必要检查通过。本轮临时数据库已停止。仅以上两份候选待产品验收，尚无生产授权。
