## 冷读复验 · 2026-12-24

AC-20 失败，原制品不得发布。参见 [独立冷测和生产对照](cold-read.md)。以下为此前结果。

## 环境与版本

2026-12-24。后端 6785efc2859563f5e013a6027d1ccd2744ccaa36，前端 5df1e93801714afb33a43c0be276cdb0a2dd8432。两仓各用第 1 次导出测试、第 2 次导出构建，提交、树和差异摘要一致，路径见 isolation.json。Go 1.25.0、Node 24.11.1、PostgreSQL 16.16、Playwright Chromium。隔离数据库及上游 HTTP 模拟，无生产写入。

## AC、场景、命令、预期、实测、结论与证据

|验收项|预期|实测|结论|
|---|---|---|---|
|AC-20 长窗口查询|240 日单组、组合在 2 秒内，值正确|本地 5,000 个合成标的，日线 120 万行，修订明细 240 万行。沪深北样本各 5 组各 2 次。重启专用数据库后 30/30 成功，最慢 34.13ms。各组核验目标字段及隔离。见 [逐次记录](chart-timings.md)。|本地通过，生产等规模冷读待验证|
|AC-20 分页与版本|跨页不混版，不越权|240、249、250、251 日行数和游标、修订冲突、撤回、训练冻结与遮罩通过。250 日组合 50 次复查 P95 62.49ms。|通过|
|AC-21 非空残缺、来源待到与稀疏事件|不覆盖完整值，保留待补，事件豁免|仅沪市 2019 行时检测 BJ、SZ；筹码、内外盘、ETF 缺代码均 partial。检查未知参照、单市场、事件、空值和已有记录保护。|隔离通过|
|AC-22 历史修复、修复受阻|发现旧 complete 缺口，拒绝旧版本，预算可恢复|模拟 12 月 18 日两融和 24 日内外盘，复核错误修订、休市、预算、重跑、接口买量。构建出的本地程序在只读连接上重审两日，修订 7、9 的 Gap 均为空。|演练通过，线上清单与实补待发布|
|AC-23 超时重试、有效空结果、其他状态|超时可重试、零值有效、权限单列|504、客户端 100ms 超时、断网、409 历史重取、403、重试恢复、混合副图空值与零值均通过。原浏览器脚本 7 种视口、36 项通过。|本地通过|

### 复验入口

- go test -count=1 -v ./app/market/infrastructure/postgres/market_ingest ./cmd/market-backfill ./app/market/internal/server ./app/gateway/interfaces/handler ./app/training/internal/server。MARKET_INGEST_TEST_DSN、CHART_WINDOW_TEST_DSN、CHART_COVERAGE_TEST_DSN、TRAINING_CHART_TEST_DSN 分别指向独立新库。五包主运行 81 个顶层用例通过。另以 MARKET_DRILL_TEST_DSN 独立运行 TestPostgres_BackfillCheckpointRestart，预算中断后仅续取第二天。go vet 检查入库包及补数命令通过。
- 给专用空库 breadth_test 加载 market_ingest/schema.sql 和网关 handler/testdata/chart_window.sql，重启测试数据库，以 BREADTH_E2E=1、BREADTH_TEST_DSN 启动已有 TestBreadthFixtureRPC 作为本地行情服务，CHART_WINDOW_HTTP=1 运行 TestChartWindowHTTP。未开启宽度切换。未启用的账户公式、形态、远期跟踪、宽度浏览器测试不计通过。
- 前端 npm ci --offline --no-audit --no-fund 后，node --test scripts/chart.test.mjs 通过 12 项。ESLint 检查变更文件通过。设 PLAYWRIGHT_MODULE 指向本地 Playwright，依次运行 node scripts/chart-status.browser.mjs 和 node scripts/chart.browser.mjs。
- 后端 go build 编译 ./app/market 和 ./cmd/market-backfill 的本地版本，另用 GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath 交叉编译，验证 ELF 架构。前端 npm ci 后 npm run build 成功。制品与依赖摘要见 gates.json。Linux 构建未在生产启动。

## 遗留风险及复验

生产查询原始样本 504，不能将模拟库耗时折算成线上提升。测试库 1587 MB，合成会话和行业关系比生产简单。数据库重启一次，不等于逐组独立冷启动，也未清 OS 缓存。缺少与线上存储和历史规模相同的隔离副本，AC-20 尚未整体验收。需在同规模副本对照版本、逐组冷启动和复查。

两融按交易市场及同日旧代码检查，首次来源若每个市场仅漏部分标的，需要独立来源清单交叉复核。ETF 依赖同日基金行情与 ETF 主档。生产回填前需重新确认实际发布日、适用范围、来源、缺口及旧修订，避免把尚未到点或已自动修复的数据当作缺失。未发布、未操作生产、未申请产品验收。

## 第二版环境与版本

2026-12-24，QuantLab 51a8b11b39d0208bc4ac679fa5e1d5abce2fbc75，QuantLab-FE 5df1e93801714afb33a43c0be276cdb0a2dd8432。两仓分别导出 3 测试、4 构建，提交及树逐仓相同，目录和摘要见 isolation.json 和 gates.json。下述结果取代第一版候选结论，保留历史。

## AC、场景、命令、预期、实测、结论与证据

- AC-20 在 PG16 4 核 1 GiB、128 MiB shared_buffers、约 39 GB 合成库上用 Gin、回环 RPC 和真实 PostgreSQL。每次清空专用实例文件缓存并检查 mincore 为零，禁止回退。按第 3 次导出编译 TestChartWindowHTTP，测试覆盖层仅选择单样本组及在 2 秒内额外占用 1650 ms。按 550 次读各 3 ms 留量，高于此前真实样本 6928/5601 ms 平均成本。模拟额外耗时不等于复刻生产盘。仅当 240 行、有效数值、首查复查时限及命中计划均通过才计成功。每行依次为样本、计划共享读页合计（日志秒级边界可能含上组）、冷查含留量 ms、复查 ms。原始记录 /private/tmp/ql-chart-scale-1224/v2/final*。

~~~text
final-688017-flow 142 1725.67 20.65
final-688017-chips 142 1707.01 17.41
final-688017-valuation 142 1721.18 20.91
final-688017-margin 284 1716.87 18.98
final-688017-chips,valuation,flow,margin 284 1738.3 29.1
final-000001-flow 283 1718.9 27.12
final-000001-chips 141 1720.48 21.02
final-000001-valuation 141 1722.93 20.47
final-000001-margin 141 1717.15 20.83
final-000001-chips,valuation,flow,margin 282 1730.41 32.27
final-920001-flow 283 1719.38 26.87
final-920001-chips 284 1721.83 21.97
final-920001-valuation 284 1715.21 22.38
final-920001-margin 284 1715.59 26.36
final-920001-chips,valuation,flow,margin 142 1728.81 36.64
~~~

- 三市场全组 chart-refresh -verify 新旧响应字节完全相同，月读 37–70 ms。五包 go test -count=1 -v、go vet、训练冻结、各组权限及分页回归通过，250 日混合 p95 120.53 ms。详见 /tmp/chart-testbe.out 和 /tmp/ql-chart-tests-v2c.log。无关跳过项不计通过，RPC 夹具及网关另行冷测。
- AC-21 和 AC-22 非空残缺、限额、单日修复、审核重跑、部分失败和旧版本保护隔离演练通过。实际生产补采在上线后另行记录。
- AC-23 npm ci --offline、node --test scripts/chart.test.mjs 12 项、chart-status.browser.mjs 与 chart.browser.mjs、npm run lint 通过，浏览器 37 条 PASS。两仓构建成功，制品 SHA-256 另行核实。

## 遗留风险及复验

通过同规模隔离冷测。影子对比、真实网关及生产来源完整性独立核验。初始化须 ANALYZE，否则可能选错索引。保留旧程序及网页以便回滚。

## 采集程序修正 · 2026-12-24

后端第 2 代以生产 51a8b11 为基线，候选 6e6054f，运行 7、8 树 4b034a3a5a58ce6fc1d5dba8fa16aaaa436039e2。当前只计划更新 market-backfill，查询服务、月表、刷新程序和网页不动。前次上线与本候选分开验收。

- AC-21 TestChartETFUniverse 对 LOF、场外别名与不足额批次，TestChartMarginOpening 对 2023-02-10 与 13 日边界通过。五包及 vet 通过，日志 /tmp/ql-chart-tests-etf5.log。250 日混合 p95 73.47 ms。原完整冷测对应正在运行的 51a8b11。7、8 未重发服务，未将不相关跳过项计作通过。
- AC-22 按日期和市场界定适用范围，生产只读比对历史份额投影。沪深代码规则参照当前来源实测，后续如有新代码段需核对名录。未通过命令写入 ETF、旧日首日值或缺少上游数据的批次。源头未到清单见 coverage-20261224.csv。
- Linux amd64 文件 market-backfill 摘要见 gates.json。前次制品及成功回执见 isolation.json 的 attempts。新增修正待单独验收授权。
