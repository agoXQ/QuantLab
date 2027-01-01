# 第三代联合回归 · 2026-12-30

待用户验收，范围沿用 PRD v2.7、TD v1.7 和[第一代 AC-01 至 AC-22 对照](generation1-test-report.md)。[第二代报告](generation2-test-report.md)与[决策快照](generation2-gates.json)保留。未扩大全市场多年复算、历史补采和并发吞吐范围，竞态检测不代替性能测试。

|仓库|已核对的 dev 基线|候选提交|测试 / 构建|
|---|---|---|---|
|QuantLab|b8af50d192fc98d56ace75e11f5aaf3951988ad0|c2bede8285bbd1ef538a7337f784c34a7bd524ba|11 / 12|
|QuantLab-FE|bef2999a20b5646ee35e5cf50785052e6db23e89|3a15b44d8a417d314b14a9dd8e56529032da5f4c|12 / 13|

新工作树在 /private/tmp/ql1230-g3，导出路径及树见 isolation.json。两仓按顺序迁入 30、10 笔已验收提交，git diff --binary 与第二代完整补丁完全一致。行情提交已进入两仓基线。前端另有两笔兼容修复，见 [coding.md](coding.md) 末节。各仓两次正式导出的提交、树及依赖锁相同，构建制品另行逐文件核对。

## 第三代复验 QuantLab

macOS arm64、Go 1.25、PostgreSQL 16 隔离库。原始日志位于上述隔离根目录。[Go 分包计数](release-evidence-g3/tests.json)含子项，重复轮次分别统计。所有下列最终轮次零失败。

- go.jsonl 常规 41 包，1604 通过、282 跳过。pg.jsonl 与 market.jsonl 增加数据库夹具，合计 37 包、1681 通过、217 跳过。常规及数据库轮另有 57 个无测试包。覆盖目录准入矩阵、固定配置、可见时间、预检版本、现金和卖出限制、退市、列表、网关、行情、同步命令及研究读取。168 项仍按 94 静态、28 状态、6 快照、40 暂缓执行准入。预检激活独立集成通过。
- race.jsonl 六包 279 通过、160 跳过。racepg.jsonl 与 racemarket.jsonl 六包合计 398 通过、124 跳过，无数据竞争报告。跳过项多为独立数据集、外部依赖和专项开关，均不计通过。
- rc-int 四项通过，86.387 秒。TestCashReportHTTP 只读两条 002508 原始日线（2024-01-10、11），验证重复投递、持久化及页面现金信息。TestDelistingHTTP 核实退市阻断及研究假设。TestResearchRun 和 TestResearchContracts 覆盖真实本机 SQL、网关、任务、报告、授权和审计，使用合成身份。早轮未配置真实日线的跳过及旧 MCP 用例失败均由本轮覆盖。临时容器已自动清除、凭据清空。无生产账户数据导出。
- [迁移演练](release-evidence-g3/migration)在空白专库应用至 0006，0007/8 事务回退后新增列数为零，再提交并执行两次全量启动 SQL。结算列 JSONB，两收益列 numeric(30,6)，无无效索引，独立库 pg_restore 成功。

```sh
go test -json -p 2 -count=1 -timeout 10m ./app/backtest/... ./app/formula/... ./app/gateway/interfaces/handler ./app/mcp/interfaces/transport ./app/market/infrastructure/postgres ./cmd/market-backfill ./cmd/market-sync ./app/market/infrastructure/postgres/market_ingest ./app/market/internal/server ./app/market/infrastructure/adjustment ./app/market/infrastructure/provider/tushare ./app/market/tests
go test -race -count=1 -p 2 -timeout 360s -json ./app/backtest/internal/svc ./app/backtest/internal/server ./app/backtest/infrastructure/frozen ./app/mcp/interfaces/transport ./pkg/replaymetrics ./app/market/infrastructure/postgres
go test -tags integration -json -count=1 ./app/mcp/interfaces/transport -run '^TestPreviewActivation$'
go test -tags integration -p 2 -count=1 -timeout 7m ./app/backtest/tests -run '^Test(DelistingHTTP|ResearchRun|ResearchContracts|CashReportHTTP)$' -v
```

数据库轮用 -p 1，QL_TEST_PG、QL41_PG、MCP_TEST_DSN、MARKET_DATES_TEST_DSN 使用专库，REPLAY_TEST_DSN 分新库及配有 years.sql 的旧表库。集成另设 QL38_PANEL、QL_REPORT_BROWSER、MCP_BROWSER_ROOT、QUANTLAB_BROWSER_URL 使用隔离行情、本轮 FE 测试导出和本机 Vite。生产包用 gates.json 对应构建命令。另编译两条行情命令仅供验证。

## 第三代复验 QuantLab-FE

Node 24、npm 11、Chromium，两个导出均 npm ci --offline --no-audit --no-fund，VITE_MARKET_BREADTH=true。npm run lint、npm run test:formula 5 项、vite build 后 node --test scripts/*.test.mjs 100 项通过，5 项为子集。npm run build 含 4 项浏览器检查，114 个文件与测试导出逐字节相同。首轮缺少显式宽度开关的包和所有中间修复包均停用。

node scripts/<名称>.browser.mjs 验证 settlement 3、stock-sidebar 12、stock-navigation 16、screen-return 10、breadth 7、market-overview-date 18，以及 quote-layout、chart-status 和 chart。mcp.browser.mjs 以 node --test --test-name-pattern='settings isolates|MCP task link|historical report gaps' 验证额度、派发、缺失报告。首次 settlement 缺少本机预览，启动本机 Vite 后通过。四副图缺值提示导致底栏偏移、MCP 页面测试旧断言及任务列表夹具、审计页未映射 consumed 等均有首次失败和修复后复测。合成身份真实网关联验另覆盖 mcp.save.mjs 和 settlement.live.mjs。生产切换后验证尚未执行。
