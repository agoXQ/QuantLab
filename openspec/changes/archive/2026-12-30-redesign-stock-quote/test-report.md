# 个股行情第四代候选验证

## 环境与版本

2026-12-29，本机 macOS arm64，Go 1.25.0、PostgreSQL 16 临时容器、Node 26.9.0、npm 11.19.1、Vite 7.3.5、Playwright 1.61.0 和无头 Chromium 149.0.7827.55。浏览器按 CSS 像素和 100% 缩放测量，使用游客与模拟登录外壳、实际前端组件和合成数据。跨仓联调经本机 HTTP 与 gRPC，不调用外部供应商。

| 仓库 | 基线 | 本地候选 | Git 树 |
| --- | --- | --- | --- |
| QuantLab | f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1 | 41287977803a758fad1d9b28837e0d93ef4be2c6 | 66bc3231418785e43e1495d3adf54478065d40da |
| QuantLab-FE | 558b8443d1810e6655c8e32cad8d31e96229b074 | bef2999a20b5646ee35e5cf50785052e6db23e89 | 7b7834dd858975b0d6253d895f46e0b3a86d1e87 |

两仓均第 4 代。OpenSpec 严格校验及两仓 test 检查通过。对应提交、树、来源摘要和导出路径按 isolation.json 校验，测试与构建互不复用。

| 仓库 | 测试运行 | 构建运行 | 锁文件的 SHA-256 |
| --- | --- | --- | --- |
| QuantLab | 7 | 8 | go.mod 为 a89e380ce25c63ab5051539c6039df1a0403e2b985849c52aee62924f77e8110，go.sum 为 a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44 |
| QuantLab-FE | 11 | 12 | package-lock.json 为 5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c |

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

同时按日期修正 AC-2.1 与 AC-2.2 核对新基线。默认资金页显示实际资金日，URL 和首次请求不绑定日期。全景日与资金日不串，双榜第二页、深链、旧站刷新均保留。训练页须保留 840/841 的交互差异、跨图拖动缩放、选中和副图滚动恢复。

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

[标注视口](evidence/r4/quote-true-656-665.png) · [桌面 12 行](evidence/r4/quote-true-1366-900.png) · [手机](evidence/r4/quote-true-390-844.png) · [参数](evidence/r4/main-editor.png) · [五日分时](evidence/r4/five-day-390.png) · [手机菜单](evidence/r4/actions-390.png)。均使用合成数据。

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

- BE　[服务端](evidence/r4/server.txt)。本地数据库、网关、行情服务及供应商解析等测试按顶层名称去重 124 项通过，go vet 通过。专用环境补测见下文。
- UI　[个股](evidence/r4/ui.txt)。Node 37 项、工作区 9 项、图表状态、数据交互 7 项、键鼠与手机补充检查及指定文件 ESLint 均通过。[全仓 ESLint](evidence/r4/lint.txt) 退出 0。
- NAV　[列表与图表](evidence/r4/nav.txt)。侧栏 12、相邻切股 16、选股返回 10 项通过，布局 6 档、图表 7 档通过。100 次副图切换和 300 帧游标 P95 分别 22.9、17.6 ms。启动时有一次等待 UI 日志创建的提示，依赖就绪后所有断言正常执行。
- LIVE　[本机联调](evidence/r4/joint.txt)。使用实际请求与错误解析，本地 HTTP 共 32 次，覆盖 8 种序列组合、409 和 422 等，供应商替身 8 次。名单和榜单通过本机 HTTP、gRPC 与临时 PostgreSQL。
- DIST　[打包核验](evidence/r4/dist.txt)。均线 5/13/34 与五日 1200 点分段通过。[交互预览](evidence/r4/preview.txt) 从 600693 前进至 600694 再返回，刷新保留参数，前复权与后复权的周 MA13 分别为 9.68 和 11.42，手机可用五日分时和三个业务入口。均为合成数据。
- [资金榜、日期与宽度](evidence/r4/fund.txt) 分别通过 11、18、7 项。[默认开关日期回归](evidence/r4/datesfe.txt) 另 18 项及[后端日期场景](evidence/r4/datesgo.txt) 13 项均通过。
- [旧脚本首次失败](evidence/r4/switch.txt)要求资金页日期框留空，[已上线原包的对照](evidence/r4/baselinefixture.txt)同样返回实际日期 2026-12-28。核实最新[日期规格](../archive/2026-12-29-unify-market-dashboard-dates/prd.md)后，保留原档，用独立夹具验证非空资金日、默认查询无 date、与全景日互不覆盖。[重新演练](evidence/r4/switchdates.txt)通过。656 和 1280 宽度双榜第 13 名链接对应 28 日。以 558b844 为旧站，切换后旧标签、打开新页、刷新及回切旧站都能读取各自分包并显示夹具资金日 25 日。
- [Go 构建](evidence/r4/services.txt)、[Web 构建](evidence/r4/web.txt) 及 4 个既有打包用例通过。npm ci 有三个依赖安装脚本提示。[独立验包](evidence/r4/packages/results.json) 确认两份 Linux amd64 静态程序独立构建。Gateway 与第三代相同，Market 含新日期逻辑。Web 保留市场宽度，同源 API、入口引用、77 个 JS、16 个 CSS 和 12 个 ZIP 均核对，合并旧资产时仅 index.html 内容替换，共 1329 项。以实际生产清单为准。
- 训练版　[命令与状态](evidence/r4/training/commands.txt)、[30 项单测](evidence/r4/training/unit.txt)、[工作台](evidence/r4/training/workspace.txt)、[选中与触控](evidence/r4/training/quote.txt)、[副图与恢复](evidence/r4/training/panes.txt)通过。包含 840/841、360、390、656、1366 宽度的交互、跨图拖动缩放、滚动保持、超时恢复和 13 根前插。三套浏览器脚本均在本轮首次运行通过，使用[隔离启动器](evidence/r4/training/browser.sh)。

### 复核命令

两仓独立导出位置、提交与 Git 树见 isolation.json。第 7、8 次分别为后端测试和构建，第 11、12 次分别为前端测试和构建。下列 QLQ_PREFIX 为仅供临时 PostgreSQL 实例使用的本机连接前缀，不记录口令。测试桥接脚本分别在 integration 与 [第四代覆盖清单](evidence/r4/overlay.json.txt) 中，.txt 是存档时附加的后缀。完整 ESLint 文件名见 gates.json。训练与大库命令另附对应证据。

```sh
# 后端测试目录
cd /private/tmp/qlq-redesign-be-4128797780-test-01
export SIDEBAR_TEST_DSN="$QLQ_PREFIX/postgres?sslmode=disable"
export QUOTE_SERIES_TEST_DSN="$QLQ_PREFIX/quote_perf?sslmode=disable"
export MARKET_INGEST_TEST_DSN="$QLQ_PREFIX/quote_market_ingest?sslmode=disable"
export GIN_MODE=release GOPROXY=off GOMAXPROCS=4 DAOSHARE_API_KEY=''
go version
shasum -a 256 go.mod go.sum
go test -count=1 -v ./app/market/infrastructure/postgres ./app/market/infrastructure/postgres/market_ingest ./app/market/internal/server ./app/market/infrastructure/adjustment ./app/market/infrastructure/provider/tushare ./app/market/tests ./app/gateway/interfaces/handler -run '^Test(Sidebar|Intraday|ParseMinutes|StockSeries|StockPublication|StockBars|FixedAnchor|ForwardAdjustment|PostAdjustment|HTTP_GetBarsApplyAdjustment|Service_GetBarsAppliesAdjustment|ParseAdjustment|RawBars|RejectNonFinite|ResearchCalendarAndAdjustedReturns|ChartRevision|FormulaCaller|AccountFormulaRoutes|SaveSignalsChecks)'
go test -count=1 -v ./app/market/infrastructure/provider/tushare ./app/market/tests ./app/gateway/interfaces/handler
MARKET_DATES_TEST_DSN="$QLQ_PREFIX/ql_market_dates_test?sslmode=disable" go test -count=1 -v ./app/market/infrastructure/postgres/market_ingest -run '^TestDashboardTradingDates$'
go vet ./app/market/... ./app/gateway/...
FORWARD_TEST_DSN="$QLQ_PREFIX/quote_forward_http?sslmode=disable" go test ./app/gateway/interfaces/handler -count=1 -run '^TestForwardHTTP$' -v
MARKET_INGEST_TEST_DSN="$QLQ_PREFIX/ql_funds_test?sslmode=disable" go test ./app/market/internal/server -count=1 -run '^TestFundRankings(Validation|RPC)$' -v
export QLQ_ADMIN_DSN="$QLQ_PREFIX/postgres?sslmode=disable" VITE_MARKET_BREADTH=true
node /private/tmp/qlq-r4-live/build.cjs
QLQ_NODE_PROBE=/private/tmp/qlq-r4-live/probe.cjs GIN_MODE=release go test -overlay=/private/tmp/qlq-r4-live/overlay.json ./app/gateway/interfaces/handler -count=1 -v -run '^TestRealQuoteHTTP$'
export PLAYWRIGHT_MODULE=/private/tmp/qlq-redesign-fe-bef2999a20-test-01/node_modules/playwright/index.mjs
python3 openspec/changes/archive/2026-12-15-paginate-stock-sidebar/integration/run.py "/private/tmp/qlq-redesign-be-4128797780-test-01" "/private/tmp/qlq-redesign-fe-bef2999a20-test-01"
FUND_RANKINGS_FE=/private/tmp/qlq-redesign-fe-bef2999a20-test-01 MARKET_INGEST_TEST_DSN="$QLQ_PREFIX/ql_funds_test?sslmode=disable" go test ./app/market/internal/server -count=1 -run '^TestFundRankingsBrowserRPC$' -v
# 前端测试目录
cd /private/tmp/qlq-redesign-fe-bef2999a20-test-01
export VITE_MARKET_BREADTH=true COPYFILE_DISABLE=1
node -v
npm -v
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
mkdir -p /private/tmp/qlq-shots-bef2999
export SHOTS=/private/tmp/qlq-shots-bef2999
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
env -u VITE_MARKET_BREADTH node --test --test-reporter=spec scripts/market-overview-date.browser.mjs
node scripts/fund-rankings.browser.mjs
node scripts/market-overview-date.browser.mjs
node scripts/breadth.browser.mjs
export VITE_MARKET_BREADTH=true
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/qlq-browser-perf.mjs "$PWD" /private/tmp/qlq-r4-perf-default.json --legacy
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/qlq-browser-perf.mjs "$PWD" /private/tmp/qlq-r4-perf-perf.json
node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/quote-readouts.mjs "$PWD" /private/tmp/qlq-redesign-fe-bef2999a20-build-01 /private/tmp/qlq-shots-bef2999
# 独立构建目录
cd /private/tmp/qlq-redesign-be-4128797780-build-01
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOMAXPROCS=4 COPYFILE_DISABLE=1 GOPROXY=off
go version
shasum -a 256 go.mod go.sum
mkdir -p dist
go build -trimpath -buildvcs=false -ldflags='-s -w' -o dist/market ./app/market
go build -trimpath -buildvcs=false -ldflags='-s -w' -o dist/gateway ./app/gateway
file dist/market dist/gateway
tar --no-mac-metadata -czf dist/quote-services-linux-amd64.tar.gz -C dist market gateway
shasum -a 256 dist/market dist/gateway dist/quote-services-linux-amd64.tar.gz
cd /private/tmp/qlq-redesign-fe-bef2999a20-build-01
export VITE_MARKET_BREADTH=true COPYFILE_DISABLE=1
node -v
npm -v
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
npm run build
tar --no-mac-metadata -czf quote-web.tar.gz -C dist .
shasum -a 256 quote-web.tar.gz
export VITE_MARKET_BREADTH=true
WEB_DIST="$PWD/dist" node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/web-dates.mjs
OLD_WEB_DIST=/Users/agoxq/Documents/Codex/2026-12-29/new-chat-2/work/dates/runs/QuantLab-FE-unify-market-dashboard-dates-558b844-6-build/dist node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/integration/old-tab-dates.mjs
cd /Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote/evidence/r4/packages
python3 -B check-packages.py | cmp - results.json
```

### 性能

下表为临时库与浏览器本轮毫秒中位数 / P95。名单共 5266 行，每组 20 次，原分页和定位均返回 9、9、1、9 行。

| 页码 | 原分页 | 新定位 |
| --- | --- | --- |
| 1 | 2.37 / 3.41 | 3.27 / 5.07 |
| 317 | 2.73 / 3.98 | 3.67 / 5.35 |
| 586 | 2.60 / 4.60 | 3.69 / 5.04 |
| aB%_ 第 2 页 | 4.97 / 6.24 | 5.19 / 6.39 |

仓储每组 5 次，每次 60 根。平均修订读取行按本机表统计推算。

| 周期 | 首次 | 续页 | 平均读取行 |
| --- | --- | --- | --- |
| 原 history | 3.01 / 3.80 | 2.59 / 3.32 | 0 / 0 |
| 前复权日 | 7.49 / 16.08 | 9.63 / 12.33 | 130 / 150 |
| 前复权周 | 9.70 / 11.15 | 11.23 / 12.10 | 614 / 640 |
| 前复权月 | 31.28 / 37.00 | 32.96 / 37.13 | 2616 / 2636 |

浏览器每组预热后 5 次，P95 为最大值。首图和补页从请求开始计至装入数据后两帧，长均线计至正确显示。见[默认参数](evidence/r4/qlq-r4-perf-default.json)与[长均线](evidence/r4/qlq-r4-perf-perf.json)。

| 组别 | 首图 | 补页 | MA250 |
| --- | --- | --- | --- |
| 默认日 K | 83.3 / 102.8 | 45.2 / 58 | — |
| MA250 原价日 K | 68.2 / 71.9 | 67 / 67.8 | 161.4 / 168.9 |
| MA250 前复权日 K | 28.5 / 35.4 | 31 / 43.2 | 179 / 202.1 |
| MA250 前复权周 K | 61.7 / 77 | 32.7 / 36.5 | 261.3 / 276.6 |
| MA250 前复权月 K | 39.6 / 40.8 | 38.5 / 38.6 | 237.9 / 240.2 |

[原始样本](evidence/legacy-daily.json)的首图中位数为 113.7 ms，第三代为 93.3 ms，本轮 83.3 ms。并行负载和缓存影响很大，不能用小样本模拟端点推断真实延迟改善。

## 遗留风险及复验

- [第一代](test-report-v1.md)、[第二代](test-report-v2.md)和[第三代](test-report-v3.md)保留原失败及复验记录。原验收与授权均不适用于本轮。
- 网关广域运行有 5 项按条件跳过。TestForwardHTTP、TestFundRankingsBrowser 另在专用夹具补验。TestChartWindowHTTP 在 8,400,960 行原始夹具导入后执行 2.40 秒，30 次均为 200、240 行且数值正确，最慢 457.85 ms，保留 2 秒断言。见[步骤](evidence/r4/chart/evidence.md)和[日志](evidence/r4/chart/window-1.log.txt)。未手动清缓存，冷读稳定性仍需观察。
- 可选 TestBreadthBrowser 和 TestPatternHTTPFixture 的完整服务环境未运行。宽度网页、策略返回和路由契约已另测。未验证真实供应商权限、交易数据、因子缺失率、量额单位、真机安全区与生产业务操作。
- 本轮七项必要检查结果仅针对以上新提交，待用户验收。生产执行须先复核并行任务和基线。
