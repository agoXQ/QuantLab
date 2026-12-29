# 个股行情第二代候选验证

## 环境与版本

2026-12-29，本机 macOS arm64，Go 1.25.0、PostgreSQL 16 临时容器、Node 26.9.0、npm 11.19.1、Vite 7.3.5、Playwright 1.61.0 和无头 Chromium 149.0.7827.55。浏览器按 CSS 像素和 100% 缩放测量，使用游客与模拟登录外壳、实际前端组件和合成数据。跨仓联调经本机 HTTP 与 gRPC，不调用外部供应商。

| 仓库 | 基线 | 本地候选 | Git 树 |
| --- | --- | --- | --- |
| QuantLab | aa036e76fca6d45c96132a775e932aebd0a2df6d | 9d50e16c079cb68c9740c16cfba04108dd706d8f | eccfe2566180cd97b2f71312783803d4bae3b7f2 |
| QuantLab-FE | 887c01c172367b43256f29e4f1cdbd106b032ba6 | f7c4a245d678dac4980af7924fdfae338febda6d | 02866ea753115d9b21258795ce5eaf1fd75c4dbf |

两仓均第 2 代。OpenSpec 严格校验及两仓 test 检查通过。对应提交、树、来源摘要和导出路径按 isolation.json 校验，测试与构建互不复用。

| 仓库 | 测试运行 | 构建运行 | 锁文件的 SHA-256 |
| --- | --- | --- | --- |
| QuantLab | 3 | 4 | go.mod 为 a89e380ce25c63ab5051539c6039df1a0403e2b985849c52aee62924f77e8110，go.sum 为 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44 |
| QuantLab-FE | 7 | 8 | package-lock.json 为 5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c |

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

另核对并行交付。两个方向榜单各自翻到第二页，第 13 名可见，市场宽度和全景日期能正常读取。新旧网页切换时旧标签可载入原分包，刷新进入新包，回退后重新载入旧入口。后端包只能含两个静态 Linux amd64 程序。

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

[标注视口](evidence/r2/quote-true-656-665.png) · [桌面 12 行](evidence/r2/quote-true-1366-900.png) · [手机](evidence/r2/quote-true-390-844.png) · [参数](evidence/r2/main-editor.png) · [五日分时](evidence/r2/five-day-390.png) · [手机菜单](evidence/r2/actions-390.png)。均使用合成数据。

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

- BE　[后端](evidence/r2/server.txt)。数据库、行情服务与网关定向检查、广域回归及后续指定测试按顶层名称去重有 124 项通过，go vet 通过。后续补测计数不再叠加。可选测试明细见末节。
- UI　[个股](evidence/r2/ui.txt)。Node 37 项、工作区 9 项、图表状态、数据交互 7 项、键鼠与手机补充检查及 34 文件 ESLint 通过。[全仓 npm run lint](evidence/r2/lint.txt) 退出 0。
- NAV　[列表与图表](evidence/r2/nav.txt)。侧栏 12 项、相邻切股 16 项、选股返回 10 项、布局 6 档、图表 7 档通过。100 次副图切换与 300 帧游标 P95 为 38.4 和 17.5 ms。
- LIVE　[本机 HTTP、gRPC 和 PostgreSQL 联调](evidence/r2/joint.txt)。复用实际前端请求与错误解析，32 次本地 HTTP，覆盖新接口 8 种组合及 409、422 等，供应商替身 8 次调用。名单和资金榜第二页均通过真实网关与临时库。首次联调[被本地端口保护拒绝](evidence/r2/live.txt)，校验本次容器 ID 和端口后仅改测试覆盖文件的回环地址，纠正一次启动脚本引号错误后完整复跑。未修改业务程序或放宽断言。
- DIST　[打包版检查](evidence/r2/dist.txt)。MA 5/13/34 生效，日线未请求分钟。五日分时 5×240 个点，每日两段，手机可返回 MA13 并打开三项业务菜单。[模拟预览](evidence/r2/preview.txt) 经第 12 只→第 13 只→第 12 只、刷新保留均线、两种复权周线及手机五日分时操作。
- [并行功能回归](evidence/r2/fund.txt) 的资金榜 11、市场全景日期 10、宽度 7 项均通过。保留 VITE_MARKET_BREADTH=true。[切换演练](evidence/r2/switch.txt) 中 656 与 1280 宽的双榜第 13 名链接指向正确交易日。模拟旧标签按旧哈希取分包、新开页与刷新取本次分包、切回后重读取旧包。演练基于前版 887c01c 和新构建两份本地 dist，未更改线上链接。
- [后端构建](evidence/r2/services.txt) 与 [前端构建](evidence/r2/web.txt) 通过。网页 TypeScript、Vite、4 个既有打包用例成功。离线 npm ci 报告三个依赖的安装脚本提示，保留项目默认配置。两包解包内容和模式与构建输出相符。[独立校验](evidence/r2/packages/results.json) 核对 ELF、入口 5 处引用、77 个 JS 和 15 个 CSS、12 个 ZIP、同源 API、市场宽度及资金榜。仅 index.html 同路径变化，保留旧静态文件后预计共 1197 项。实际切换需按当时线上清单重算。

### 复核命令

两仓独立导出位置、提交与 Git 树见 isolation.json。第 3、4 次分别为后端测试和构建，第 7、8 次分别为前端测试和构建。下列 QLQ_PREFIX 为仅供临时 PostgreSQL 实例使用的本机连接前缀，不记录口令。测试桥接脚本分别在 integration 与 [第二代覆盖清单](evidence/r2/overlay.json.txt) 中，.txt 是存档时附加的后缀。完整 ESLint 文件名见 gates.json。

```sh
# 后端测试目录
cd /private/tmp/qlq-redesign-be-9d50e16c07-test-01
export SIDEBAR_TEST_DSN="$QLQ_PREFIX/postgres?sslmode=disable"
export QUOTE_SERIES_TEST_DSN="$QLQ_PREFIX/quote_perf?sslmode=disable"
export MARKET_INGEST_TEST_DSN="$QLQ_PREFIX/quote_market_ingest?sslmode=disable"
export GIN_MODE=release GOPROXY=off GOMAXPROCS=4 DAOSHARE_API_KEY=''
go version
shasum -a 256 go.mod go.sum
go test -count=1 -v ./app/market/infrastructure/postgres ./app/market/infrastructure/postgres/market_ingest ./app/market/internal/server ./app/market/infrastructure/adjustment ./app/market/infrastructure/provider/tushare ./app/market/tests ./app/gateway/interfaces/handler -run '^Test(Sidebar|Intraday|ParseMinutes|StockSeries|StockPublication|StockBars|FixedAnchor|ForwardAdjustment|PostAdjustment|HTTP_GetBarsApplyAdjustment|Service_GetBarsAppliesAdjustment|ParseAdjustment|RawBars|RejectNonFinite|ResearchCalendarAndAdjustedReturns|ChartRevision|FormulaCaller|AccountFormulaRoutes|SaveSignalsChecks)'
go test -count=1 -v ./app/market/infrastructure/provider/tushare ./app/market/tests ./app/gateway/interfaces/handler
go vet ./app/market/... ./app/gateway/...
FORWARD_TEST_DSN="$QLQ_PREFIX/quote_forward_http?sslmode=disable" go test ./app/gateway/interfaces/handler -count=1 -run '^TestForwardHTTP$' -v
MARKET_INGEST_TEST_DSN="$QLQ_PREFIX/ql_funds_test?sslmode=disable" go test ./app/market/internal/server -count=1 -run '^TestFundRankings(Validation|RPC)$' -v
export QLQ_ADMIN_DSN="$QLQ_PREFIX/postgres?sslmode=disable" VITE_MARKET_BREADTH=true
node /private/tmp/qlq-r2-live/build.cjs
QLQ_NODE_PROBE=/private/tmp/qlq-r2-live/probe.cjs GIN_MODE=release go test -overlay=/private/tmp/qlq-r2-live/overlay.json ./app/gateway/interfaces/handler -count=1 -v -run '^TestRealQuoteHTTP$'
export PLAYWRIGHT_MODULE=/private/tmp/qlq-redesign-fe-f7c4a245d6-test-01/node_modules/playwright/index.mjs
python3 openspec/changes/archive/2026-12-15-paginate-stock-sidebar/integration/run.py "/private/tmp/qlq-redesign-be-9d50e16c07-test-01" "/private/tmp/qlq-redesign-fe-f7c4a245d6-test-01"
FUND_RANKINGS_FE=/private/tmp/qlq-redesign-fe-f7c4a245d6-test-01 MARKET_INGEST_TEST_DSN="$QLQ_PREFIX/ql_funds_test?sslmode=disable" go test ./app/market/internal/server -count=1 -run '^TestFundRankingsBrowserRPC$' -v
# 前端测试目录
cd /private/tmp/qlq-redesign-fe-f7c4a245d6-test-01
export VITE_MARKET_BREADTH=true COPYFILE_DISABLE=1
node -v
npm -v
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
mkdir -p /private/tmp/qlq-shots-f7c4a24
export SHOTS=/private/tmp/qlq-shots-f7c4a24
node --test scripts/stock-*.test.mjs scripts/chart.test.mjs scripts/screen-navigation.test.mjs scripts/pattern.test.mjs
node scripts/quote-workspace.browser.mjs
node scripts/chart-status.browser.mjs
node scripts/stock-data.browser.mjs
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/qlq-ac37.mjs "$PWD"
node scripts/stock-sidebar.browser.mjs
node scripts/stock-navigation.browser.mjs
node scripts/screen-return.browser.mjs
node scripts/quote-layout.browser.mjs
node scripts/chart.browser.mjs
npm run lint
export VITE_MARKET_BREADTH=true
node scripts/fund-rankings.browser.mjs
node scripts/market-overview-date.browser.mjs
node scripts/breadth.browser.mjs
export VITE_MARKET_BREADTH=true
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/qlq-browser-perf.mjs "$PWD" /private/tmp/qlq-r2-perf-default.json --legacy
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/qlq-browser-perf.mjs "$PWD" /private/tmp/qlq-r2-perf-perf.json
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/quote-readouts.mjs "$PWD" /private/tmp/qlq-redesign-fe-f7c4a245d6-build-01 /private/tmp/qlq-shots-f7c4a24
# 独立构建目录
cd /private/tmp/qlq-redesign-be-9d50e16c07-build-01
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOMAXPROCS=4 COPYFILE_DISABLE=1 GOPROXY=off
go version
shasum -a 256 go.mod go.sum
mkdir -p dist
go build -trimpath -buildvcs=false -ldflags='-s -w' -o dist/market ./app/market
go build -trimpath -buildvcs=false -ldflags='-s -w' -o dist/gateway ./app/gateway
file dist/market dist/gateway
tar --no-mac-metadata -czf dist/quote-services-linux-amd64.tar.gz -C dist market gateway
shasum -a 256 dist/market dist/gateway dist/quote-services-linux-amd64.tar.gz
cd /private/tmp/qlq-redesign-fe-f7c4a245d6-build-01
export VITE_MARKET_BREADTH=true COPYFILE_DISABLE=1
node -v
npm -v
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
npm run build
tar --no-mac-metadata -czf quote-web.tar.gz -C dist .
shasum -a 256 quote-web.tar.gz
export VITE_MARKET_BREADTH=true
WEB_DIST="$PWD/dist" node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/archive/2026-12-29-paginate-fund-rankings/evidence/web-release-check.mjs
OLD_WEB_DIST=/Users/agoxq/.codex/devflow-runs/paginate-fund-rankings/QuantLab-FE-887c01c-8-build/dist node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/old-tab.mjs
cd /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/evidence/r2/packages
python3 -B check-packages.py | cmp - results.json
```

### 性能

下列毫秒读数按中位数 / P95 展示。名单 5266 行，单组 20 次，原分页与定位分别显示 9、9、1、9 行。

| 页码 | 原分页 | 新定位 |
| --- | --- | --- |
| 1 | 7.90 / 35.53 | 8.03 / 22.48 |
| 317 | 9.14 / 26.62 | 12.20 / 28.32 |
| 586 | 12.61 / 35.53 | 16.99 / 64.20 |
| aB%_ 第 2 页 | 18.11 / 52.30 | 15.73 / 55.58 |

仓储单次 60 根，每组 5 次。首次与追加的平均修订读取行由测试库表统计推算。

| 周期 | 首次 | 续页 | 平均读取行 |
| --- | --- | --- | --- |
| 原 history | 12.17 / 23.62 | 10.78 / 52.38 | 0 / 0 |
| 前复权日 | 33.46 / 85.23 | 115.37 / 178.26 | 130 / 150 |
| 前复权周 | 274.47 / 325.64 | 140.36 / 213.52 | 614 / 640 |
| 前复权月 | 81.73 / 126.03 | 134.33 / 151.24 | 2616 / 2636 |

浏览器从 XHR 开始到装入数据后两帧。MA250 计至均值正确显示。每组预热后取 5 次，P95 为最大值。记录见[默认参数](evidence/r2/qlq-r2-perf-default.json)和[长均线](evidence/r2/qlq-r2-perf-perf.json)。

| 组别 | 首图 | 补页 | MA250 |
| --- | --- | --- | --- |
| 默认日 K | 151.2 / 167.6 | 63.1 / 83.5 | — |
| MA250 原价日 K | 149 / 153.2 | 52.5 / 79.6 | 276.8 / 306.1 |
| MA250 前复权日 K | 38.5 / 130.1 | 40.7 / 157.4 | 314.5 / 519.7 |
| MA250 前复权周 K | 94.5 / 120.2 | 47.6 / 59 | 346.1 / 346.5 |
| MA250 前复权月 K | 42.6 / 57.4 | 34.2 / 65.9 | 241.3 / 346.4 |

[原版对照](evidence/legacy-daily.json)为 113.7 / 117.3 和 68.4 / 92.9。新版默认首图中位数增加 37.5 ms，补页减少 5.3 ms。并行运行有波动，这些是小样本本地模拟端点数据。原 PRD 没有毫秒阈值，保留深页、低配设备和长周期首图性能风险。

## 遗留风险及复验

- [第一代报告](test-report-v1.md) 留存首次失败、修正与第一代通过证据。第二代已重跑冲突手动刷新、约 60 根首屏及复位、四副图滚动和历史指标不足。第一代用户验收仅适用于当时两份提交。
- 网关广域测试的 5 项可选检查默认跳过。TestForwardHTTP 和 TestFundRankingsBrowser 已在专用环境补验通过。TestBreadthBrowser 依赖额外广度数据库场景，TestPatternHTTPFixture 需要完整形态服务，本次未执行。上文的前端宽度与路由测试不能覆盖这两个环境。
- 真机安全区、正式供应商分钟权限、日历与因子完整率、量额单位和真实交易数据未通过模拟测试确认。未在生产发起业务写入。线上原有行情任务和并行部署需在执行前复核。
- TestChartWindowHTTP 在独立空库加载完整 840 万行夹具后完成。首轮 4.21 秒，30 次均为 HTTP 200、240 行且数值断言通过，最大 730.4 ms，原 2 秒阈值未变。见[复测步骤](evidence/r2/chart/evidence.md)及[原始输出](evidence/r2/chart/window-1.log.txt)。未另行清空缓存，不推断冷读稳定性。
- 七项必要检查通过，未执行生产操作。第二代仅待用户验收，第一代原始报告与审批保留。
